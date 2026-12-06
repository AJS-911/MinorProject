package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv                     string
	Port                       string
	DatabaseURL                string
	ValkeyURL                  string
	NATSURL                    string
	NATSCredsFile              string
	CORSAllowedOrigins         []string
	FreeShippingThreshold      int
	ShippingFee                int
	JWTSecret                  string
	AdminUsername              string
	AdminPassword              string
	TrustedProxies             []string
	SessionTTL                 time.Duration
	SessionEndGrace            time.Duration
	RateLimitEventsPerMinute   int
	RateLimitSessionsPerMinute int
	ModelPath                  string
	ModelMetadataPath          string
	OnnxRuntimeLibPath         string
	InferenceTimeout           time.Duration
	RiskLowThreshold           float64
	RiskMediumThreshold        float64
	RiskHighThreshold          float64
	InterventionCooldown       time.Duration
	MaxInterventionsPerSession int
	MinEventsForIntervention   int
	HoldoutPercent             int
	MetricsPort                string
	DemoWebhookURL             string
	DemoWebhookSecret          string
	LearningDelay              time.Duration
}

func Load() (Config, error) {
	_ = godotenv.Load()
	var problems []string

	cfg := Config{
		AppEnv:                     getEnv("APP_ENV", "development"),
		Port:                       getEnv("PORT", "8080"),
		DatabaseURL:                getEnv("DATABASE_URL", ""),
		ValkeyURL:                  getEnv("VALKEY_URL", "redis://localhost:6379/0"),
		NATSURL:                    getEnv("NATS_URL", "nats://localhost:4222"),
		NATSCredsFile:              getEnv("NATS_CREDS_FILE", ""),
		CORSAllowedOrigins:         getList("CORS_ALLOWED_ORIGINS", "http://localhost:3000"),
		FreeShippingThreshold:      getInt("FREE_SHIPPING_THRESHOLD", 999, &problems),
		ShippingFee:                getInt("SHIPPING_FEE", 79, &problems),
		JWTSecret:                  getEnv("JWT_SECRET", ""),
		AdminUsername:              getEnv("ADMIN_USERNAME", ""),
		AdminPassword:              getEnv("ADMIN_PASSWORD", ""),
		TrustedProxies:             getList("TRUSTED_PROXIES", ""),
		SessionTTL:                 getMinutes("SESSION_TTL_MINUTES", 30, &problems),
		SessionEndGrace:            getMinutes("SESSION_END_GRACE_MINUTES", 2, &problems),
		RateLimitEventsPerMinute:   getInt("RATE_LIMIT_EVENTS_PER_MINUTE", 120, &problems),
		RateLimitSessionsPerMinute: getInt("RATE_LIMIT_SESSIONS_PER_MINUTE", 20, &problems),
		ModelPath:                  getEnv("MODEL_PATH", "../../ml/models/mira_risk_model.onnx"),
		ModelMetadataPath:          getEnv("MODEL_METADATA_PATH", "../../ml/models/model_metadata.json"),
		OnnxRuntimeLibPath:         getEnv("ONNXRUNTIME_LIB_PATH", ""),
		InferenceTimeout:           time.Duration(getInt("INFERENCE_TIMEOUT_MS", 50, &problems)) * time.Millisecond,
		RiskLowThreshold:           getFloat("RISK_LOW_THRESHOLD", 0.65, &problems),
		RiskMediumThreshold:        getFloat("RISK_MEDIUM_THRESHOLD", 0.70, &problems),
		RiskHighThreshold:          getFloat("RISK_HIGH_THRESHOLD", 0.80, &problems),
		InterventionCooldown:       time.Duration(getInt("INTERVENTION_COOLDOWN_SECONDS", 60, &problems)) * time.Second,
		MaxInterventionsPerSession: getInt("MAX_INTERVENTIONS_PER_SESSION", 2, &problems),
		MinEventsForIntervention:   getInt("MIN_EVENTS_FOR_INTERVENTION", 5, &problems),
		HoldoutPercent:             getInt("HOLDOUT_PERCENT", 10, &problems),
		MetricsPort:                getEnv("METRICS_PORT", "9091"),
		DemoWebhookURL:             getEnv("DEMO_WEBHOOK_URL", ""),
		DemoWebhookSecret:          getEnv("DEMO_WEBHOOK_SECRET", ""),
		LearningDelay:              time.Duration(getInt("LEARNING_DELAY_SECONDS", 300, &problems)) * time.Second,
	}

	if cfg.RiskLowThreshold > cfg.RiskMediumThreshold || cfg.RiskMediumThreshold > cfg.RiskHighThreshold {
		problems = append(problems, "risk thresholds must be ordered: low <= medium <= high")
	}
	if cfg.HoldoutPercent > 50 {
		problems = append(problems, "HOLDOUT_PERCENT must be between 0 and 50")
	}
	if (cfg.DemoWebhookURL == "") != (cfg.DemoWebhookSecret == "") {
		problems = append(problems, "DEMO_WEBHOOK_URL and DEMO_WEBHOOK_SECRET must be set together")
	}
	if cfg.DemoWebhookSecret != "" && len(cfg.DemoWebhookSecret) < 32 {
		problems = append(problems, "DEMO_WEBHOOK_SECRET must be at least 32 characters")
	}

	requireValue(&problems, "DATABASE_URL", cfg.DatabaseURL)
	requireValue(&problems, "JWT_SECRET", cfg.JWTSecret)
	requireValue(&problems, "ADMIN_USERNAME", cfg.AdminUsername)
	requireValue(&problems, "ADMIN_PASSWORD", cfg.AdminPassword)
	if cfg.IsProduction() {
		problems = append(problems, productionProblems(cfg)...)
	}

	if len(problems) > 0 {
		return cfg, errors.New(strings.Join(problems, "; "))
	}
	return cfg, nil
}

func (c Config) IsProduction() bool {
	return c.AppEnv == "production"
}

func productionProblems(cfg Config) []string {
	var problems []string
	if len(cfg.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET must be at least 32 characters in production")
	}
	if len(cfg.AdminPassword) < 10 {
		problems = append(problems, "ADMIN_PASSWORD must be at least 10 characters in production")
	}
	for _, origin := range cfg.CORSAllowedOrigins {
		if origin == "*" || strings.Contains(origin, "localhost") {
			problems = append(problems, "CORS_ALLOWED_ORIGINS must list the real frontend URL in production")
			break
		}
	}
	if !strings.Contains(cfg.DatabaseURL, "sslmode=require") && !strings.Contains(cfg.DatabaseURL, "sslmode=verify") {
		problems = append(problems, "DATABASE_URL must use sslmode=require in production")
	}
	return problems
}

func requireValue(problems *[]string, key, value string) {
	if value == "" {
		*problems = append(*problems, key+" is required")
	}
}

func getEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func getList(key, fallback string) []string {
	var items []string
	for _, part := range strings.Split(getEnv(key, fallback), ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			items = append(items, part)
		}
	}
	return items
}

func getInt(key string, fallback int, problems *[]string) int {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		*problems = append(*problems, key+" must be a whole number")
		return fallback
	}
	return value
}

func getFloat(key string, fallback float64, problems *[]string) float64 {
	raw := getEnv(key, "")
	if raw == "" {
		return fallback
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 || value > 1 {
		*problems = append(*problems, key+" must be a number between 0 and 1")
		return fallback
	}
	return value
}

func getMinutes(key string, fallback int, problems *[]string) time.Duration {
	return time.Duration(getInt(key, fallback, problems)) * time.Minute
}
