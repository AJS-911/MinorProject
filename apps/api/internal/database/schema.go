package database

const schemaSQL = `
CREATE TABLE IF NOT EXISTS products (
	product_id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	category TEXT NOT NULL,
	price INTEGER NOT NULL CHECK (price > 0),
	description TEXT NOT NULL,
	rating NUMERIC(2,1) NOT NULL DEFAULT 0,
	stock INTEGER NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_products_category ON products (category);

CREATE TABLE IF NOT EXISTS sessions (
	session_id TEXT PRIMARY KEY,
	anonymous_user_id TEXT NOT NULL,
	started_at TIMESTAMPTZ NOT NULL,
	last_seen_at TIMESTAMPTZ NOT NULL,
	ended_at TIMESTAMPTZ,
	last_event_type TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'converted', 'abandoned')),
	total_events INTEGER NOT NULL DEFAULT 0,
	cart_value INTEGER NOT NULL DEFAULT 0,
	converted BOOLEAN NOT NULL DEFAULT false
);
CREATE INDEX IF NOT EXISTS idx_sessions_status_seen ON sessions (status, last_seen_at);

CREATE TABLE IF NOT EXISTS events (
	event_id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES sessions (session_id),
	event_type TEXT NOT NULL,
	event_time TIMESTAMPTZ NOT NULL,
	received_at TIMESTAMPTZ NOT NULL,
	page TEXT NOT NULL DEFAULT '',
	product_id TEXT NOT NULL DEFAULT '',
	metadata JSONB NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_events_session_time ON events (session_id, event_time);
CREATE INDEX IF NOT EXISTS idx_events_received ON events (received_at);

CREATE TABLE IF NOT EXISTS model_versions (
	version TEXT PRIMARY KEY,
	algorithm TEXT NOT NULL,
	feature_names JSONB NOT NULL,
	metrics JSONB NOT NULL,
	trained_at TIMESTAMPTZ NOT NULL,
	training_rows INTEGER NOT NULL,
	is_active BOOLEAN NOT NULL DEFAULT false,
	registered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS predictions (
	prediction_id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES sessions (session_id),
	created_at TIMESTAMPTZ NOT NULL,
	trigger_time TIMESTAMPTZ NOT NULL,
	trigger_event TEXT NOT NULL,
	risk_score REAL NOT NULL,
	model_version TEXT NOT NULL,
	used_fallback BOOLEAN NOT NULL DEFAULT false,
	latency_ms REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_predictions_session ON predictions (session_id, trigger_time);
CREATE INDEX IF NOT EXISTS idx_predictions_created ON predictions (created_at);

ALTER TABLE sessions ADD COLUMN IF NOT EXISTS is_holdout BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS interventions (
	intervention_id TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES sessions (session_id),
	created_at TIMESTAMPTZ NOT NULL,
	type TEXT NOT NULL,
	priority TEXT NOT NULL,
	reason TEXT NOT NULL,
	risk_score REAL NOT NULL,
	model_version TEXT NOT NULL,
	holdout BOOLEAN NOT NULL DEFAULT false,
	shown BOOLEAN NOT NULL DEFAULT false,
	clicked BOOLEAN NOT NULL DEFAULT false,
	dismissed BOOLEAN NOT NULL DEFAULT false,
	outcome_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_interventions_session ON interventions (session_id);
CREATE INDEX IF NOT EXISTS idx_interventions_created ON interventions (created_at);
`
