export type AdminLogin = {
  token: string;
  expires_at: string;
  username: string;
};

export type TimeRange = "1h" | "24h" | "7d" | "30d";

export type InterventionStats = {
  type: string;
  total: number;
  holdout: number;
  shown: number;
  clicked: number;
  dismissed: number;
};

export type GroupConversion = {
  group: "treated" | "holdout";
  sessions: number;
  converted: number;
  conversion_rate: number;
};

export type Overview = {
  range: TimeRange;
  active_sessions: number;
  events_last_minute: number;
  events_per_second: number;
  sessions_started: number;
  converted: number;
  abandoned: number;
  conversion_rate: number;
  abandonment_rate: number;
  risk_distribution: { bucket: string; count: number }[];
  interventions_by_type: InterventionStats[];
  intervention_totals: InterventionStats;
  treatment_groups: GroupConversion[];
  active_model: { version: string; algorithm: string } | null;
};

export type Percentiles = {
  p50: number;
  p95: number;
  p99: number;
};

export type MetricsSummary = {
  uptime_seconds: number;
  events_api_ms: Percentiles;
  inference_ms: Percentiles;
  db_write_ms: Percentiles;
  http_requests: number;
  events_received: number;
  events_duplicate: number;
  events_rejected: number;
  predictions: number;
  interventions: number;
  cache_hit_rate: number;
  error_rate: number;
  fallback_rate: number;
  intervention_rate: number;
  nats_pending: number;
};

export type SessionStatus = "active" | "converted" | "abandoned";

export type SessionListItem = {
  session_id: string;
  status: SessionStatus;
  started_at: string;
  last_seen_at: string;
  total_events: number;
  cart_value: number;
  is_holdout: boolean;
  latest_risk: number | null;
  interventions: number;
};

export type SessionPage = {
  items: SessionListItem[];
  total: number;
  page: number;
  limit: number;
};

export type PolicySettings = {
  risk_low_threshold: number;
  risk_medium_threshold: number;
  risk_high_threshold: number;
  cooldown_seconds: number;
  max_interventions_per_session: number;
  min_events_for_intervention: number;
  holdout_percent: number;
  free_shipping_threshold: number;
};

export type EventRecord = {
  event_id: string;
  event_type: string;
  event_time: string;
  page: string;
  product_id: string;
  metadata: Record<string, string | number | boolean>;
};

export type PredictionRecord = {
  trigger_time: string;
  trigger_event: string;
  risk_score: number;
  model_version: string;
  used_fallback: boolean;
  latency_ms: number;
};

export type InterventionRecord = {
  intervention_id: string;
  created_at: string;
  type: string;
  priority: string;
  reason: string;
  risk_score: number;
  holdout: boolean;
  shown: boolean;
  clicked: boolean;
  dismissed: boolean;
  trigger_event: string;
  eligible: string[];
  propensity: number;
  selection: string;
  segment: string;
  channel: string;
  coupon_code: string;
  coupon_redeemed: boolean;
};

export type SessionDetail = {
  session: {
    session_id: string;
    site_id: string;
    anonymous_user_id: string;
    status: SessionStatus;
    started_at: string;
    ended_at: string | null;
    total_events: number;
    cart_value: number;
    is_holdout: boolean;
  };
  events: EventRecord[];
  predictions: PredictionRecord[];
  interventions: InterventionRecord[];
  policy: PolicySettings;
};

export type LiveSession = {
  state: { last_event_type: string; risk_score: number; model_version: string; intervention_count: number };
  features: Record<string, number>;
};

export type ModelMetrics = {
  roc_auc: number;
  pr_auc: number;
  precision: number;
  recall: number;
  f1: number;
  confusion_matrix: number[][];
};

export type ModelVersion = {
  version: string;
  algorithm: string;
  feature_names: string[];
  metrics: {
    test: ModelMetrics;
    candidates: Record<string, { validation: ModelMetrics; test: ModelMetrics }>;
    feature_importance: { feature: string; importance: number }[];
  };
  trained_at: string;
  training_rows: number;
  is_active: boolean;
  registered_at: string;
  site_id: string;
  base_version: string;
  calibration: { a: number; b: number } | null;
  thresholds: { low: number; medium: number; high: number } | null;
};

export type ModelServing = {
  active: string;
  challenger: string;
  challenger_percent: number;
};

export type ModelRollout = {
  model: string;
  sessions: number;
  converted: number;
  abandoned: number;
  mean_risk: number;
};

export type ModelInfo = {
  mode: string;
  versions: ModelVersion[];
  policy: PolicySettings;
  serving: ModelServing;
  rollout: ModelRollout[];
};

export type Selection = "rules" | "random" | "bandit";

export type SiteSettings = {
  demo_mode: boolean;
  selection: Selection;
  actions: Record<string, boolean>;
  host_actions: string[];
  links: { cart: string; checkout: string; product: string; compare: string };
  coupon: { percent: number; min_cart: number; max_discount: number; daily_budget: number; valid_minutes: number };
  pay_later: { min_cart: number; message: string };
  trust_message: string;
  webhook_events: string[];
};

export type Site = {
  site_id: string;
  name: string;
  site_key: string;
  allowed_origins: string[];
  settings: SiteSettings;
  webhook_url: string;
  has_webhook_secret: boolean;
  created_at: string;
};

export type CatalogEntry = {
  type: string;
  minimum_priority: "low" | "medium" | "high";
};

export type WebhookDelivery = {
  delivery_id: string;
  event: string;
  status: "pending" | "delivered" | "failed";
  attempts: number;
  response_status: number;
  last_error: string;
  created_at: string;
  delivered_at: string | null;
};

export type ActionOutcome = {
  type: string;
  segment: string;
  decisions: number;
  shown: number;
  clicked: number;
  converted: number;
  avg_propensity: number;
};

export type SegmentBaseline = {
  segment: string;
  decisions: number;
  converted: number;
};

export type ComparedAction = {
  type: string;
  decisions: number;
  rate: number;
  expected_rate: number;
  rules_decisions: number;
  rules_rate: number;
  rules_expected_rate: number;
  gain: number;
  chance: number;
};

export type Situation = {
  segment: string;
  rules: string;
  preferred: string;
  alternatives: ComparedAction[];
};

export type LearningReport = {
  selection: Selection;
  since: string;
  actions: ActionOutcome[];
  baselines: SegmentBaseline[];
  situations: Situation[];
};
