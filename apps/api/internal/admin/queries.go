package admin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/policy"
)

var ErrSessionNotFound = errors.New("session not found")

const maxEventsInDetail = 500

type Queries struct {
	db *pgxpool.Pool
}

func NewQueries(db *pgxpool.Pool) *Queries {
	return &Queries{db: db}
}

func (q *Queries) Overview(ctx context.Context, siteID string, since time.Time, sessionTTL time.Duration) (Overview, error) {
	var overview Overview

	err := q.db.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE status = 'active' AND last_seen_at > now() - make_interval(secs => $2)),
			count(*) FILTER (WHERE started_at >= $1),
			count(*) FILTER (WHERE started_at >= $1 AND status = 'converted'),
			count(*) FILTER (WHERE started_at >= $1 AND status = 'abandoned')
		FROM sessions WHERE site_id = $3`, since, sessionTTL.Seconds(), siteID).
		Scan(&overview.ActiveSessions, &overview.SessionsStarted, &overview.Converted, &overview.Abandoned)
	if err != nil {
		return overview, fmt.Errorf("session counts: %w", err)
	}

	err = q.db.QueryRow(ctx, `
		SELECT count(*) FROM events e JOIN sessions s ON s.session_id = e.session_id
		WHERE s.site_id = $1 AND e.received_at > now() - interval '1 minute'`, siteID).
		Scan(&overview.EventsLastMinute)
	if err != nil {
		return overview, fmt.Errorf("recent events: %w", err)
	}

	finished := overview.Converted + overview.Abandoned
	overview.EventsPerSecond = rate(overview.EventsLastMinute, 60)
	overview.ConversionRate = rate(overview.Converted, finished)
	overview.AbandonmentRate = rate(overview.Abandoned, finished)

	if overview.RiskDistribution, err = q.riskDistribution(ctx, siteID, since); err != nil {
		return overview, err
	}
	if overview.InterventionsByType, err = q.interventionsByType(ctx, siteID, since); err != nil {
		return overview, err
	}
	overview.InterventionTotals = sumInterventions(overview.InterventionsByType)
	if overview.TreatmentGroups, err = q.treatmentGroups(ctx, siteID, since); err != nil {
		return overview, err
	}
	overview.ActiveModel, err = q.activeModel(ctx)
	return overview, err
}

func (q *Queries) riskDistribution(ctx context.Context, siteID string, since time.Time) ([]RiskBucket, error) {
	rows, err := q.db.Query(ctx, `
		SELECT least(floor(p.risk_score * 10), 9)::int AS bucket, count(*)
		FROM predictions p JOIN sessions s ON s.session_id = p.session_id
		WHERE s.site_id = $2 AND p.created_at >= $1
		GROUP BY 1`, since, siteID)
	if err != nil {
		return nil, fmt.Errorf("risk distribution: %w", err)
	}

	counts := make([]int, 10)
	var bucket, count int
	_, err = pgx.ForEachRow(rows, []any{&bucket, &count}, func() error {
		counts[bucket] = count
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("risk distribution: %w", err)
	}

	buckets := make([]RiskBucket, 10)
	for i := range buckets {
		buckets[i] = RiskBucket{Bucket: fmt.Sprintf("%.1f-%.1f", float64(i)/10, float64(i+1)/10), Count: counts[i]}
	}
	return buckets, nil
}

func (q *Queries) interventionsByType(ctx context.Context, siteID string, since time.Time) ([]InterventionStats, error) {
	rows, err := q.db.Query(ctx, `
		SELECT i.type, count(*),
			count(*) FILTER (WHERE i.holdout),
			count(*) FILTER (WHERE i.shown),
			count(*) FILTER (WHERE i.clicked),
			count(*) FILTER (WHERE i.dismissed)
		FROM interventions i JOIN sessions s ON s.session_id = i.session_id
		WHERE s.site_id = $2 AND i.created_at >= $1 AND i.type <> $3
		GROUP BY i.type ORDER BY i.type`, since, siteID, events.InterventionNone)
	if err != nil {
		return nil, fmt.Errorf("interventions by type: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[InterventionStats])
}

func sumInterventions(byType []InterventionStats) InterventionStats {
	total := InterventionStats{Type: "ALL"}
	for _, stats := range byType {
		total.Total += stats.Total
		total.Holdout += stats.Holdout
		total.Shown += stats.Shown
		total.Clicked += stats.Clicked
		total.Dismissed += stats.Dismissed
	}
	return total
}

func (q *Queries) treatmentGroups(ctx context.Context, siteID string, since time.Time) ([]GroupConversion, error) {
	rows, err := q.db.Query(ctx, `
		SELECT CASE WHEN s.is_holdout THEN 'holdout' ELSE 'treated' END,
			count(*),
			count(*) FILTER (WHERE s.status = 'converted')
		FROM sessions s
		WHERE s.site_id = $2 AND s.started_at >= $1
		  AND s.status IN ('converted', 'abandoned')
		  AND EXISTS (SELECT 1 FROM interventions i WHERE i.session_id = s.session_id)
		GROUP BY 1 ORDER BY 1 DESC`, since, siteID)
	if err != nil {
		return nil, fmt.Errorf("treatment groups: %w", err)
	}

	groups := []GroupConversion{}
	var group GroupConversion
	_, err = pgx.ForEachRow(rows, []any{&group.Group, &group.Sessions, &group.Converted}, func() error {
		group.ConversionRate = rate(group.Converted, group.Sessions)
		groups = append(groups, group)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("treatment groups: %w", err)
	}
	return groups, nil
}

func (q *Queries) activeModel(ctx context.Context) (*ModelSummary, error) {
	var model ModelSummary
	err := q.db.QueryRow(ctx, "SELECT version, algorithm FROM model_versions WHERE is_active AND site_id IS NULL").
		Scan(&model.Version, &model.Algorithm)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("active model: %w", err)
	}
	return &model, nil
}

func (q *Queries) ListSessions(ctx context.Context, filter SessionFilter) (SessionPage, error) {
	page := SessionPage{Page: filter.Page, Limit: filter.Limit, Items: []SessionListItem{}}

	err := q.db.QueryRow(ctx, `
		SELECT count(*) FROM sessions
		WHERE site_id = $3 AND ($1 = '' OR status = $1) AND ($2 = '' OR session_id LIKE $2 || '%')`,
		filter.Status, filter.Search, filter.SiteID).Scan(&page.Total)
	if err != nil {
		return page, fmt.Errorf("count sessions: %w", err)
	}

	rows, err := q.db.Query(ctx, `
		SELECT s.session_id, s.status, s.started_at, s.last_seen_at, s.total_events, s.cart_value, s.is_holdout,
			(SELECT p.risk_score::float8 FROM predictions p WHERE p.session_id = s.session_id
			 ORDER BY p.trigger_time DESC LIMIT 1),
			(SELECT count(*) FROM interventions i WHERE i.session_id = s.session_id)::int
		FROM sessions s
		WHERE s.site_id = $5 AND ($1 = '' OR s.status = $1) AND ($2 = '' OR s.session_id LIKE $2 || '%')
		ORDER BY s.started_at DESC
		LIMIT $3 OFFSET $4`,
		filter.Status, filter.Search, filter.Limit, (filter.Page-1)*filter.Limit, filter.SiteID)
	if err != nil {
		return page, fmt.Errorf("list sessions: %w", err)
	}

	page.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SessionListItem])
	return page, err
}

func (q *Queries) SessionDetail(ctx context.Context, sessionID string) (SessionDetail, error) {
	var detail SessionDetail

	rows, err := q.db.Query(ctx, `
		SELECT session_id, site_id, anonymous_user_id, status, started_at, last_seen_at, ended_at,
			last_event_type, total_events, cart_value, converted, is_holdout
		FROM sessions WHERE session_id = $1`, sessionID)
	if err != nil {
		return detail, err
	}
	detail.Session, err = pgx.CollectOneRow(rows, pgx.RowToStructByPos[SessionRecord])
	if errors.Is(err, pgx.ErrNoRows) {
		return detail, ErrSessionNotFound
	}
	if err != nil {
		return detail, err
	}

	if detail.Events, err = q.sessionEvents(ctx, sessionID); err != nil {
		return detail, err
	}
	if detail.Predictions, err = q.sessionPredictions(ctx, sessionID); err != nil {
		return detail, err
	}
	detail.Interventions, err = q.sessionInterventions(ctx, sessionID)
	return detail, err
}

func (q *Queries) sessionEvents(ctx context.Context, sessionID string) ([]EventRecord, error) {
	rows, err := q.db.Query(ctx, `
		SELECT event_id, event_type, event_time, received_at, page, product_id, metadata
		FROM events WHERE session_id = $1
		ORDER BY event_time, received_at LIMIT $2`, sessionID, maxEventsInDetail)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EventRecord])
}

func (q *Queries) sessionPredictions(ctx context.Context, sessionID string) ([]PredictionRecord, error) {
	rows, err := q.db.Query(ctx, `
		SELECT trigger_time, trigger_event, risk_score::float8, model_version, used_fallback, latency_ms::float8
		FROM predictions WHERE session_id = $1
		ORDER BY trigger_time`, sessionID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PredictionRecord])
}

func (q *Queries) sessionInterventions(ctx context.Context, sessionID string) ([]InterventionRecord, error) {
	rows, err := q.db.Query(ctx, `
		SELECT i.intervention_id, i.created_at, i.type, i.priority, i.reason, i.risk_score::float8,
			i.holdout, i.shown, i.clicked, i.dismissed, i.outcome_at, i.trigger_event, i.eligible,
			i.propensity::float8, i.selection, i.segment, i.channel,
			coalesce(c.code, ''), c.redeemed_at IS NOT NULL
		FROM interventions i LEFT JOIN coupons c ON c.intervention_id = i.intervention_id
		WHERE i.session_id = $1
		ORDER BY i.created_at`, sessionID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[InterventionRecord])
}

func (q *Queries) ModelVersions(ctx context.Context, siteID string) ([]ModelVersion, error) {
	rows, err := q.db.Query(ctx, `
		SELECT version, algorithm, feature_names, metrics, trained_at, training_rows, is_active, registered_at,
			coalesce(site_id, ''), coalesce(details->>'base_version', ''),
			coalesce(details->'calibration', 'null'::jsonb), coalesce(details->'thresholds', 'null'::jsonb)
		FROM model_versions
		WHERE site_id IS NULL OR site_id = $1
		ORDER BY site_id IS NULL, is_active DESC, registered_at DESC`, siteID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ModelVersion])
}

func (q *Queries) Rollout(ctx context.Context, siteID string, since time.Time) ([]ModelRollout, error) {
	rows, err := q.db.Query(ctx, `
		SELECT model, count(*)::int, sum(converted)::int, sum(abandoned)::int, coalesce(avg(mean_risk), 0)::float8
		FROM (
			SELECT CASE WHEN s.model_version = '' THEN 'base' ELSE s.model_version END AS model,
				(s.status = 'converted')::int AS converted,
				(s.status = 'abandoned')::int AS abandoned,
				(SELECT avg(p.risk_score) FROM predictions p WHERE p.session_id = s.session_id) AS mean_risk
			FROM sessions s
			WHERE s.site_id = $1 AND s.started_at >= $2
		) per_session
		GROUP BY model ORDER BY model`, siteID, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ModelRollout])
}

func (q *Queries) Learning(ctx context.Context, siteID string, since time.Time) (LearningReport, error) {
	report := LearningReport{Actions: []ActionOutcome{}, Baselines: []SegmentBaseline{}}

	rows, err := q.db.Query(ctx, `
		SELECT i.type, i.segment, count(*)::int,
			(count(*) FILTER (WHERE i.shown OR i.type = $3))::int,
			(count(*) FILTER (WHERE i.clicked))::int,
			(count(*) FILTER (WHERE (i.shown OR i.type = $3) AND s.status = 'converted'))::int,
			avg(i.propensity)::float8
		FROM interventions i JOIN sessions s ON s.session_id = i.session_id
		WHERE s.site_id = $1 AND NOT i.holdout AND i.segment <> '' AND i.created_at >= $2
		  AND s.status IN ('converted', 'abandoned')
		GROUP BY 1, 2 ORDER BY 2, 1`, siteID, since, events.InterventionNone)
	if err != nil {
		return report, fmt.Errorf("action outcomes: %w", err)
	}
	if report.Actions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ActionOutcome]); err != nil {
		return report, fmt.Errorf("action outcomes: %w", err)
	}
	arms := policy.Arms{}
	for _, action := range report.Actions {
		arms[policy.ArmKey(action.Segment, action.Type)] = policy.Arm{Decisions: action.Shown, Conversions: action.Converted}
	}
	for i, action := range report.Actions {
		report.Actions[i].ExpectedRate = arms.Expected(action.Segment, action.Type)
	}

	rows, err = q.db.Query(ctx, `
		SELECT i.segment, count(*)::int, (count(*) FILTER (WHERE s.status = 'converted'))::int
		FROM interventions i JOIN sessions s ON s.session_id = i.session_id
		WHERE s.site_id = $1 AND i.holdout AND i.segment <> '' AND i.created_at >= $2
		  AND s.status IN ('converted', 'abandoned')
		GROUP BY 1 ORDER BY 1`, siteID, since)
	if err != nil {
		return report, fmt.Errorf("holdout baselines: %w", err)
	}
	report.Baselines, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SegmentBaseline])
	return report, err
}

func rate(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(float64(part)/float64(total)*10000) / 10000
}
