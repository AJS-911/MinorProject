package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mira-stream/api/internal/admin"
	"mira-stream/api/internal/auth"
	"mira-stream/api/internal/cache"
	"mira-stream/api/internal/config"
	"mira-stream/api/internal/database"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/ingest"
	"mira-stream/api/internal/messaging"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/server"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/shop"
	"mira-stream/api/internal/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("api stopped with an error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer db.Close()

	if err := database.Migrate(ctx, db); err != nil {
		return err
	}

	valkey, err := cache.Connect(cfg.ValkeyURL)
	if err != nil {
		return fmt.Errorf("connect valkey: %w", err)
	}
	defer valkey.Close()

	nc, err := messaging.Connect(cfg.NATSURL, cfg.NATSCredsFile)
	if err != nil {
		return fmt.Errorf("connect nats: %w", err)
	}
	defer nc.Drain()

	if err := worker.Start(nc, db); err != nil {
		return fmt.Errorf("start persistence worker: %w", err)
	}

	predictor := inference.NewPredictor(cfg.OnnxRuntimeLibPath, cfg.ModelPath, cfg.ModelMetadataPath, cfg.InferenceTimeout)
	defer predictor.Close()
	if err := inference.RegisterModel(ctx, db, predictor); err != nil {
		return fmt.Errorf("register model version: %w", err)
	}

	tokens := auth.NewManager(cfg.JWTSecret)
	sessionStore := sessions.NewStore(valkey, cfg.SessionTTL)
	sessionRepo := sessions.NewRepository(db)
	go sessions.RunSweeper(ctx, sessionRepo, sessionStore, cfg.SessionTTL, cfg.SessionEndGrace)

	storeSettings := shop.StoreSettings{
		Currency:              "INR",
		FreeShippingThreshold: cfg.FreeShippingThreshold,
		ShippingFee:           cfg.ShippingFee,
	}
	ingestService := ingest.NewService(ingest.Dependencies{
		Store:     sessionStore,
		Repo:      sessionRepo,
		Valkey:    valkey,
		NATS:      nc,
		Tokens:    tokens,
		Predictor: predictor,
		Policy: policy.Config{
			LowThreshold:          cfg.RiskLowThreshold,
			MediumThreshold:       cfg.RiskMediumThreshold,
			HighThreshold:         cfg.RiskHighThreshold,
			Cooldown:              cfg.InterventionCooldown,
			MaxPerSession:         cfg.MaxInterventionsPerSession,
			MinEvents:             cfg.MinEventsForIntervention,
			FreeShippingThreshold: cfg.FreeShippingThreshold,
		},
		HoldoutPercent: cfg.HoldoutPercent,
	})

	router, err := server.NewRouter(cfg, valkey, tokens, server.Handlers{
		Health:    &server.HealthHandler{DB: db, Valkey: valkey, NATS: nc, Predictor: predictor},
		Shop:      shop.NewHandler(shop.NewRepository(db), storeSettings),
		Ingest:    ingest.NewHandler(ingestService),
		AdminAuth: admin.NewAuthHandler(tokens, cfg.AdminUsername, cfg.AdminPassword),
		Admin: admin.NewHandler(sessionStore, admin.NewQueries(db), predictor, admin.Settings{
			SessionTTL: cfg.SessionTTL,
			Policy: admin.PolicySettings{
				RiskLowThreshold:           cfg.RiskLowThreshold,
				RiskMediumThreshold:        cfg.RiskMediumThreshold,
				RiskHighThreshold:          cfg.RiskHighThreshold,
				CooldownSeconds:            int(cfg.InterventionCooldown.Seconds()),
				MaxInterventionsPerSession: cfg.MaxInterventionsPerSession,
				MinEventsForIntervention:   cfg.MinEventsForIntervention,
				HoldoutPercent:             cfg.HoldoutPercent,
				FreeShippingThreshold:      cfg.FreeShippingThreshold,
			},
		}),
	})
	if err != nil {
		return fmt.Errorf("build router: %w", err)
	}

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", metrics.Handler())
	metricsServer := &http.Server{
		Addr:              ":" + cfg.MetricsPort,
		Handler:           metricsMux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErrors := make(chan error, 2)
	go func() {
		slog.Info("api listening", "port", cfg.Port)
		serverErrors <- httpServer.ListenAndServe()
	}()
	go func() {
		slog.Info("metrics listening", "port", cfg.MetricsPort)
		serverErrors <- metricsServer.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return errors.Join(httpServer.Shutdown(shutdownCtx), metricsServer.Shutdown(shutdownCtx))
}
