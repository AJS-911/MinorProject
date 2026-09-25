package config

import (
	"strings"
	"testing"
)

func productionConfig() Config {
	return Config{
		AppEnv:             "production",
		DatabaseURL:        "postgres://user:secret@db.example.com/mira?sslmode=require",
		JWTSecret:          strings.Repeat("s", 40),
		AdminPassword:      "a-long-admin-password",
		CORSAllowedOrigins: []string{"https://mira-store.vercel.app"},
	}
}

func TestProductionConfigIsAccepted(t *testing.T) {
	if problems := productionProblems(productionConfig()); len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
}

func TestProductionConfigProblems(t *testing.T) {
	tests := []struct {
		name   string
		change func(cfg *Config)
		want   string
	}{
		{"short jwt secret", func(cfg *Config) { cfg.JWTSecret = "short" }, "JWT_SECRET"},
		{"short admin password", func(cfg *Config) { cfg.AdminPassword = "admin" }, "ADMIN_PASSWORD"},
		{"wildcard origin", func(cfg *Config) { cfg.CORSAllowedOrigins = []string{"*"} }, "CORS_ALLOWED_ORIGINS"},
		{"localhost origin", func(cfg *Config) { cfg.CORSAllowedOrigins = []string{"http://localhost:3000"} }, "CORS_ALLOWED_ORIGINS"},
		{"database without tls", func(cfg *Config) { cfg.DatabaseURL = "postgres://u:p@localhost/mira" }, "sslmode=require"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := productionConfig()
			tt.change(&cfg)
			problems := strings.Join(productionProblems(cfg), "; ")
			if !strings.Contains(problems, tt.want) {
				t.Fatalf("expected a problem about %s, got %q", tt.want, problems)
			}
		})
	}
}
