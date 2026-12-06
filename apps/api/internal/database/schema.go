package database

const schemaSQL = `
CREATE TABLE IF NOT EXISTS sites (
	site_id TEXT PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	site_key TEXT NOT NULL UNIQUE,
	allowed_origins JSONB NOT NULL DEFAULT '[]',
	settings JSONB NOT NULL DEFAULT '{}',
	webhook_url TEXT NOT NULL DEFAULT '',
	webhook_secret TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO sites (site_id, name, site_key) VALUES ('demo', 'MIRA Store', 'pk_demo_store')
ON CONFLICT (site_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS products (
	site_id TEXT NOT NULL DEFAULT 'demo' REFERENCES sites (site_id),
	product_id TEXT NOT NULL,
	name TEXT NOT NULL,
	category TEXT NOT NULL,
	price INTEGER NOT NULL CHECK (price > 0),
	description TEXT NOT NULL,
	rating NUMERIC(2,1) NOT NULL DEFAULT 0,
	stock INTEGER NOT NULL DEFAULT 0,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (site_id, product_id)
);
DO $$
BEGIN
	IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'products' AND column_name = 'site_id') THEN
		ALTER TABLE products ADD COLUMN site_id TEXT NOT NULL DEFAULT 'demo' REFERENCES sites (site_id);
		ALTER TABLE products DROP CONSTRAINT products_pkey;
		ALTER TABLE products ADD PRIMARY KEY (site_id, product_id);
	END IF;
END
$$;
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
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS is_holdout BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS site_id TEXT NOT NULL DEFAULT 'demo' REFERENCES sites (site_id);
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS model_version TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_sessions_site_started ON sessions (site_id, started_at);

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
CREATE INDEX IF NOT EXISTS idx_events_type_time ON events (event_type, event_time);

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
ALTER TABLE model_versions ADD COLUMN IF NOT EXISTS site_id TEXT REFERENCES sites (site_id);
ALTER TABLE model_versions ADD COLUMN IF NOT EXISTS onnx BYTEA;
ALTER TABLE model_versions ADD COLUMN IF NOT EXISTS details JSONB NOT NULL DEFAULT '{}';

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
ALTER TABLE interventions ADD COLUMN IF NOT EXISTS trigger_event TEXT NOT NULL DEFAULT '';
ALTER TABLE interventions ADD COLUMN IF NOT EXISTS eligible JSONB NOT NULL DEFAULT '[]';
ALTER TABLE interventions ADD COLUMN IF NOT EXISTS propensity REAL NOT NULL DEFAULT 1;
ALTER TABLE interventions ADD COLUMN IF NOT EXISTS selection TEXT NOT NULL DEFAULT 'rules';
ALTER TABLE interventions ADD COLUMN IF NOT EXISTS segment TEXT NOT NULL DEFAULT '';
ALTER TABLE interventions ADD COLUMN IF NOT EXISTS channel TEXT NOT NULL DEFAULT 'popup';

CREATE TABLE IF NOT EXISTS coupons (
	code TEXT PRIMARY KEY,
	site_id TEXT NOT NULL REFERENCES sites (site_id),
	session_id TEXT NOT NULL REFERENCES sessions (session_id),
	anonymous_user_id TEXT NOT NULL,
	intervention_id TEXT NOT NULL,
	percent INTEGER NOT NULL,
	max_discount INTEGER NOT NULL,
	min_cart INTEGER NOT NULL,
	created_at TIMESTAMPTZ NOT NULL,
	expires_at TIMESTAMPTZ NOT NULL,
	redeemed_at TIMESTAMPTZ,
	order_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_coupons_user ON coupons (site_id, anonymous_user_id, created_at);
CREATE INDEX IF NOT EXISTS idx_coupons_created ON coupons (site_id, created_at);

CREATE TABLE IF NOT EXISTS orders (
	order_id TEXT PRIMARY KEY,
	site_id TEXT NOT NULL REFERENCES sites (site_id),
	session_id TEXT NOT NULL REFERENCES sessions (session_id),
	items JSONB NOT NULL,
	subtotal INTEGER NOT NULL,
	shipping INTEGER NOT NULL,
	discount INTEGER NOT NULL DEFAULT 0,
	total INTEGER NOT NULL,
	payment_method TEXT NOT NULL,
	coupon_code TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_orders_site_created ON orders (site_id, created_at);

CREATE TABLE IF NOT EXISTS saved_carts (
	token TEXT PRIMARY KEY,
	site_id TEXT NOT NULL REFERENCES sites (site_id),
	session_id TEXT NOT NULL REFERENCES sessions (session_id),
	items JSONB NOT NULL,
	cart_value INTEGER NOT NULL,
	email TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_saved_carts_session ON saved_carts (session_id);

CREATE TABLE IF NOT EXISTS webhook_deliveries (
	delivery_id TEXT PRIMARY KEY,
	site_id TEXT NOT NULL REFERENCES sites (site_id),
	event TEXT NOT NULL,
	payload JSONB NOT NULL,
	status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
	attempts INTEGER NOT NULL DEFAULT 0,
	response_status INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	delivered_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_webhooks_pending ON webhook_deliveries (status, next_attempt_at);
CREATE INDEX IF NOT EXISTS idx_webhooks_site ON webhook_deliveries (site_id, created_at);
`
