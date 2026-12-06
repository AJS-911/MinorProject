package worker

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/messaging"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/sites"
)

var retryDelays = []time.Duration{200 * time.Millisecond, 800 * time.Millisecond}

type Notifier func(ctx context.Context, siteID, event string, data any)

type persistenceWorker struct {
	db     *pgxpool.Pool
	notify Notifier
}

func Start(conn *nats.Conn, db *pgxpool.Pool, notify Notifier) error {
	w := &persistenceWorker{db: db, notify: notify}
	handlers := map[string]nats.MsgHandler{
		messaging.SubjectRawEvents:     w.handleRawEvents,
		messaging.SubjectSessions:      w.handleSessionSnapshot,
		messaging.SubjectPredictions:   w.handlePrediction,
		messaging.SubjectInterventions: w.handleIntervention,
	}

	var subscriptions []*nats.Subscription
	for subject, handler := range handlers {
		subscription, err := conn.QueueSubscribe(subject, messaging.PersistenceQueue, handler)
		if err != nil {
			return err
		}
		subscriptions = append(subscriptions, subscription)
	}

	metrics.SetPendingFunc(func() int {
		total := 0
		for _, subscription := range subscriptions {
			pending, _, _ := subscription.Pending()
			total += pending
		}
		return total
	})
	return nil
}

func (w *persistenceWorker) handleRawEvents(msg *nats.Msg) {
	var message messaging.RawEvents
	if !decode(msg, &message) {
		return
	}
	w.saveWithRetry("save events", func(ctx context.Context) error {
		return w.saveEvents(ctx, message)
	})
}

func (w *persistenceWorker) handleSessionSnapshot(msg *nats.Msg) {
	var snapshot messaging.SessionSnapshot
	if !decode(msg, &snapshot) {
		return
	}
	w.saveWithRetry("update session", func(ctx context.Context) error {
		return w.updateSession(ctx, snapshot)
	})
}

func (w *persistenceWorker) handlePrediction(msg *nats.Msg) {
	var prediction messaging.Prediction
	if !decode(msg, &prediction) {
		return
	}
	w.saveWithRetry("save prediction", func(ctx context.Context) error {
		_, err := w.db.Exec(ctx, `
			INSERT INTO predictions (prediction_id, session_id, created_at, trigger_time, trigger_event,
				risk_score, model_version, used_fallback, latency_ms)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (prediction_id) DO NOTHING`,
			prediction.PredictionID, prediction.SessionID, prediction.CreatedAt, prediction.TriggerTime,
			prediction.TriggerEvent, prediction.RiskScore, prediction.ModelVersion,
			prediction.UsedFallback, prediction.LatencyMs)
		return err
	})
}

func (w *persistenceWorker) handleIntervention(msg *nats.Msg) {
	var message messaging.Intervention
	if !decode(msg, &message) {
		return
	}
	w.saveWithRetry("save intervention", func(ctx context.Context) error {
		if message.Kind == messaging.InterventionCreated {
			return w.insertIntervention(ctx, message)
		}
		return w.updateInterventionOutcome(ctx, message)
	})
	if message.Kind == messaging.InterventionCreated && !message.Holdout && message.Type != events.InterventionNone {
		w.notify(context.Background(), message.SiteID, sites.WebhookInterventionDecided, map[string]any{
			"intervention_id": message.InterventionID,
			"session_id":      message.SessionID,
			"type":            message.Type,
			"priority":        message.Priority,
			"reason":          message.Reason,
			"risk_score":      message.RiskScore,
			"channel":         message.Channel,
			"cart_value":      message.CartValue,
			"decided_at":      message.At,
		})
	}
}

func (w *persistenceWorker) insertIntervention(ctx context.Context, message messaging.Intervention) error {
	eligible := message.Eligible
	if eligible == nil {
		eligible = []string{}
	}
	_, err := w.db.Exec(ctx, `
		INSERT INTO interventions (intervention_id, session_id, created_at, type, priority, reason,
			risk_score, model_version, holdout, trigger_event, eligible, propensity, selection, segment, channel)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		ON CONFLICT (intervention_id) DO NOTHING`,
		message.InterventionID, message.SessionID, message.At, message.Type, message.Priority,
		message.Reason, message.RiskScore, message.ModelVersion, message.Holdout, message.TriggerEvent,
		eligible, message.Propensity, message.Selection, message.Segment, message.Channel)
	return err
}

func (w *persistenceWorker) updateInterventionOutcome(ctx context.Context, message messaging.Intervention) error {
	_, err := w.db.Exec(ctx, `
		UPDATE interventions SET
			shown = shown OR $2,
			clicked = clicked OR $3,
			dismissed = dismissed OR $4,
			outcome_at = $5
		WHERE intervention_id = $1`,
		message.InterventionID, message.Outcome == "shown", message.Outcome == "clicked",
		message.Outcome == "dismissed", message.At)
	return err
}

func (w *persistenceWorker) saveEvents(ctx context.Context, message messaging.RawEvents) error {
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for _, event := range message.Events {
		metadata := event.Metadata
		if metadata == nil {
			metadata = map[string]any{}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO events (event_id, session_id, event_type, event_time, received_at, page, product_id, metadata)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (event_id) DO NOTHING`,
			event.EventID, event.SessionID, event.EventType, event.Timestamp,
			message.ReceivedAt, event.Page, event.ProductID, metadata)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (w *persistenceWorker) updateSession(ctx context.Context, snapshot messaging.SessionSnapshot) error {
	_, err := w.db.Exec(ctx, `
		UPDATE sessions SET
			last_seen_at = $2,
			last_event_type = $3,
			total_events = $4,
			cart_value = $5,
			status = $6,
			converted = ($6 = 'converted'),
			ended_at = CASE WHEN $6 = 'converted' THEN $2 ELSE ended_at END
		WHERE session_id = $1 AND status = 'active'`,
		snapshot.SessionID, snapshot.LastSeenAt, snapshot.LastEventType,
		snapshot.TotalEvents, snapshot.CartValue, snapshot.Status)
	return err
}

func (w *persistenceWorker) saveWithRetry(action string, save func(ctx context.Context) error) {
	for attempt := 0; ; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		start := time.Now()
		err := save(ctx)
		cancel()

		if err == nil {
			metrics.DBWriteLatency.Add(metrics.Since(start))
			return
		}
		if attempt == len(retryDelays) {
			metrics.DBWriteErrors.Add(1)
			slog.Error("giving up after retries", "action", action, "error", err)
			return
		}
		slog.Warn("database write failed, retrying", "action", action, "attempt", attempt+1, "error", err)
		time.Sleep(retryDelays[attempt])
	}
}

func decode(msg *nats.Msg, target any) bool {
	if err := json.Unmarshal(msg.Data, target); err != nil {
		slog.Error("could not decode message", "subject", msg.Subject, "error", err)
		return false
	}
	return true
}
