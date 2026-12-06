package admin

import (
	"encoding/json"
	"time"

	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/sites"
)

type Settings struct {
	SessionTTL time.Duration
	Policy     PolicySettings
}

type PolicySettings struct {
	RiskLowThreshold           float64 `json:"risk_low_threshold"`
	RiskMediumThreshold        float64 `json:"risk_medium_threshold"`
	RiskHighThreshold          float64 `json:"risk_high_threshold"`
	CooldownSeconds            int     `json:"cooldown_seconds"`
	MaxInterventionsPerSession int     `json:"max_interventions_per_session"`
	MinEventsForIntervention   int     `json:"min_events_for_intervention"`
	HoldoutPercent             int     `json:"holdout_percent"`
	FreeShippingThreshold      int     `json:"free_shipping_threshold"`
}

type Overview struct {
	Range               string              `json:"range"`
	ActiveSessions      int                 `json:"active_sessions"`
	EventsLastMinute    int                 `json:"events_last_minute"`
	EventsPerSecond     float64             `json:"events_per_second"`
	SessionsStarted     int                 `json:"sessions_started"`
	Converted           int                 `json:"converted"`
	Abandoned           int                 `json:"abandoned"`
	ConversionRate      float64             `json:"conversion_rate"`
	AbandonmentRate     float64             `json:"abandonment_rate"`
	RiskDistribution    []RiskBucket        `json:"risk_distribution"`
	InterventionsByType []InterventionStats `json:"interventions_by_type"`
	InterventionTotals  InterventionStats   `json:"intervention_totals"`
	TreatmentGroups     []GroupConversion   `json:"treatment_groups"`
	ActiveModel         *ModelSummary       `json:"active_model"`
}

type RiskBucket struct {
	Bucket string `json:"bucket"`
	Count  int    `json:"count"`
}

type InterventionStats struct {
	Type      string `json:"type"`
	Total     int    `json:"total"`
	Holdout   int    `json:"holdout"`
	Shown     int    `json:"shown"`
	Clicked   int    `json:"clicked"`
	Dismissed int    `json:"dismissed"`
}

type GroupConversion struct {
	Group          string  `json:"group"`
	Sessions       int     `json:"sessions"`
	Converted      int     `json:"converted"`
	ConversionRate float64 `json:"conversion_rate"`
}

type ModelSummary struct {
	Version   string `json:"version"`
	Algorithm string `json:"algorithm"`
}

type SessionFilter struct {
	SiteID string
	Status string
	Search string
	Page   int
	Limit  int
}

type SessionListItem struct {
	SessionID     string    `json:"session_id"`
	Status        string    `json:"status"`
	StartedAt     time.Time `json:"started_at"`
	LastSeenAt    time.Time `json:"last_seen_at"`
	TotalEvents   int       `json:"total_events"`
	CartValue     int       `json:"cart_value"`
	IsHoldout     bool      `json:"is_holdout"`
	LatestRisk    *float64  `json:"latest_risk"`
	Interventions int       `json:"interventions"`
}

type SessionPage struct {
	Items []SessionListItem `json:"items"`
	Total int               `json:"total"`
	Page  int               `json:"page"`
	Limit int               `json:"limit"`
}

type SessionRecord struct {
	SessionID       string     `json:"session_id"`
	SiteID          string     `json:"site_id"`
	AnonymousUserID string     `json:"anonymous_user_id"`
	Status          string     `json:"status"`
	StartedAt       time.Time  `json:"started_at"`
	LastSeenAt      time.Time  `json:"last_seen_at"`
	EndedAt         *time.Time `json:"ended_at"`
	LastEventType   string     `json:"last_event_type"`
	TotalEvents     int        `json:"total_events"`
	CartValue       int        `json:"cart_value"`
	Converted       bool       `json:"converted"`
	IsHoldout       bool       `json:"is_holdout"`
}

type EventRecord struct {
	EventID    string         `json:"event_id"`
	EventType  string         `json:"event_type"`
	EventTime  time.Time      `json:"event_time"`
	ReceivedAt time.Time      `json:"received_at"`
	Page       string         `json:"page"`
	ProductID  string         `json:"product_id"`
	Metadata   map[string]any `json:"metadata"`
}

type PredictionRecord struct {
	TriggerTime  time.Time `json:"trigger_time"`
	TriggerEvent string    `json:"trigger_event"`
	RiskScore    float64   `json:"risk_score"`
	ModelVersion string    `json:"model_version"`
	UsedFallback bool      `json:"used_fallback"`
	LatencyMs    float64   `json:"latency_ms"`
}

type InterventionRecord struct {
	InterventionID string     `json:"intervention_id"`
	CreatedAt      time.Time  `json:"created_at"`
	Type           string     `json:"type"`
	Priority       string     `json:"priority"`
	Reason         string     `json:"reason"`
	RiskScore      float64    `json:"risk_score"`
	Holdout        bool       `json:"holdout"`
	Shown          bool       `json:"shown"`
	Clicked        bool       `json:"clicked"`
	Dismissed      bool       `json:"dismissed"`
	OutcomeAt      *time.Time `json:"outcome_at"`
	TriggerEvent   string     `json:"trigger_event"`
	Eligible       []string   `json:"eligible"`
	Propensity     float64    `json:"propensity"`
	Selection      string     `json:"selection"`
	Segment        string     `json:"segment"`
	Channel        string     `json:"channel"`
	CouponCode     string     `json:"coupon_code"`
	CouponRedeemed bool       `json:"coupon_redeemed"`
}

type SessionDetail struct {
	Session       SessionRecord        `json:"session"`
	Events        []EventRecord        `json:"events"`
	Predictions   []PredictionRecord   `json:"predictions"`
	Interventions []InterventionRecord `json:"interventions"`
	Policy        PolicySettings       `json:"policy"`
}

type ModelVersion struct {
	Version      string          `json:"version"`
	Algorithm    string          `json:"algorithm"`
	FeatureNames []string        `json:"feature_names"`
	Metrics      json.RawMessage `json:"metrics"`
	TrainedAt    time.Time       `json:"trained_at"`
	TrainingRows int             `json:"training_rows"`
	IsActive     bool            `json:"is_active"`
	RegisteredAt time.Time       `json:"registered_at"`
	SiteID       string          `json:"site_id"`
	BaseVersion  string          `json:"base_version"`
	Calibration  json.RawMessage `json:"calibration"`
	Thresholds   json.RawMessage `json:"thresholds"`
}

type ModelRollout struct {
	Model     string  `json:"model"`
	Sessions  int     `json:"sessions"`
	Converted int     `json:"converted"`
	Abandoned int     `json:"abandoned"`
	MeanRisk  float64 `json:"mean_risk"`
}

type ModelInfo struct {
	Mode     string              `json:"mode"`
	Versions []ModelVersion      `json:"versions"`
	Policy   PolicySettings      `json:"policy"`
	Serving  sites.ModelSettings `json:"serving"`
	Rollout  []ModelRollout      `json:"rollout"`
}

type ActionOutcome struct {
	Type          string  `json:"type"`
	Segment       string  `json:"segment"`
	Decisions     int     `json:"decisions"`
	Shown         int     `json:"shown"`
	Clicked       int     `json:"clicked"`
	Converted     int     `json:"converted"`
	AvgPropensity float64 `json:"avg_propensity"`
}

type SegmentBaseline struct {
	Segment   string `json:"segment"`
	Decisions int    `json:"decisions"`
	Converted int    `json:"converted"`
}

type LearningReport struct {
	Selection  string             `json:"selection"`
	Since      time.Time          `json:"since"`
	Actions    []ActionOutcome    `json:"actions"`
	Baselines  []SegmentBaseline  `json:"baselines"`
	Situations []policy.Situation `json:"situations"`
}
