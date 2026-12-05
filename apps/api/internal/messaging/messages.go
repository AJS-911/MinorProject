package messaging

import (
	"time"

	"mira-stream/api/internal/events"
)

const (
	SubjectRawEvents     = "mira.events.raw"
	SubjectSessions      = "mira.events.session"
	SubjectPredictions   = "mira.predictions"
	SubjectInterventions = "mira.interventions"
	PersistenceQueue     = "mira-persistence"

	InterventionCreated = "created"
	InterventionOutcome = "outcome"
)

type RawEvents struct {
	ReceivedAt time.Time      `json:"received_at"`
	Events     []events.Event `json:"events"`
}

type SessionSnapshot struct {
	SessionID     string    `json:"session_id"`
	Status        string    `json:"status"`
	TotalEvents   int       `json:"total_events"`
	CartValue     int       `json:"cart_value"`
	LastEventType string    `json:"last_event_type"`
	LastSeenAt    time.Time `json:"last_seen_at"`
}

type Prediction struct {
	PredictionID string    `json:"prediction_id"`
	SessionID    string    `json:"session_id"`
	CreatedAt    time.Time `json:"created_at"`
	TriggerTime  time.Time `json:"trigger_time"`
	TriggerEvent string    `json:"trigger_event"`
	RiskScore    float64   `json:"risk_score"`
	ModelVersion string    `json:"model_version"`
	UsedFallback bool      `json:"used_fallback"`
	LatencyMs    float64   `json:"latency_ms"`
}

type Intervention struct {
	Kind           string    `json:"kind"`
	InterventionID string    `json:"intervention_id"`
	SessionID      string    `json:"session_id,omitempty"`
	SiteID         string    `json:"site_id,omitempty"`
	At             time.Time `json:"at"`
	Type           string    `json:"type,omitempty"`
	Priority       string    `json:"priority,omitempty"`
	Reason         string    `json:"reason,omitempty"`
	RiskScore      float64   `json:"risk_score,omitempty"`
	ModelVersion   string    `json:"model_version,omitempty"`
	Holdout        bool      `json:"holdout,omitempty"`
	TriggerEvent   string    `json:"trigger_event,omitempty"`
	Eligible       []string  `json:"eligible,omitempty"`
	Propensity     float64   `json:"propensity,omitempty"`
	Selection      string    `json:"selection,omitempty"`
	Segment        string    `json:"segment,omitempty"`
	Channel        string    `json:"channel,omitempty"`
	CartValue      int       `json:"cart_value,omitempty"`
	Outcome        string    `json:"outcome,omitempty"`
}
