package ingest

import (
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/messaging"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/sessions"
)

type InterventionPayload struct {
	InterventionID string `json:"intervention_id"`
	Type           string `json:"type"`
	Priority       string `json:"priority"`
	policy.Message
}

func (s *Service) decideIntervention(state *sessions.State, prediction inference.Prediction, now time.Time) *InterventionPayload {
	decision := policy.Decide(state, prediction, s.policy)
	if !decision.Intervene {
		return nil
	}

	metrics.Interventions.Add(1)
	interventionID := ids.New("int_")
	state.InterventionCount++
	state.LastInterventionAt = state.LastEventAt

	messaging.Publish(s.nats, messaging.SubjectInterventions, messaging.Intervention{
		Kind:           messaging.InterventionCreated,
		InterventionID: interventionID,
		SessionID:      state.SessionID,
		At:             now,
		Type:           decision.Type,
		Priority:       decision.Priority,
		Reason:         decision.Reason,
		RiskScore:      prediction.Score,
		ModelVersion:   prediction.ModelVersion,
		Holdout:        state.IsHoldout,
	})

	if state.IsHoldout {
		return nil
	}
	return &InterventionPayload{
		InterventionID: interventionID,
		Type:           decision.Type,
		Priority:       decision.Priority,
		Message:        policy.BuildMessage(decision, state),
	}
}

func (s *Service) publishOutcomes(batch []events.Event, now time.Time) {
	for _, event := range batch {
		outcome, isOutcome := events.InterventionOutcome(event.EventType)
		if !isOutcome {
			continue
		}
		interventionID, _ := events.MetadataString(event.Metadata, "intervention_id")
		messaging.Publish(s.nats, messaging.SubjectInterventions, messaging.Intervention{
			Kind:           messaging.InterventionOutcome,
			InterventionID: interventionID,
			At:             now,
			Outcome:        outcome,
		})
	}
}
