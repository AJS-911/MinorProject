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
	"mira-stream/api/internal/learning"
	"mira-stream/api/internal/messaging"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/server"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/shop"
	"mira-stream/api/internal/sites"
	"mira-stream/api/internal/webhooks"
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

	siteRepo := sites.NewRepository(db)
	err = siteRepo.EnsureDemo(ctx, sites.DemoSettings(shop.EMIMinCart), cfg.CORSAllowedOrigins, cfg.DemoWebhookURL, cfg.DemoWebhookSecret)
	if err != nil {
		return fmt.Errorf("prepare the demo site: %w", err)
	}
	siteRegistry := sites.NewRegistry(siteRepo)
	if err := loadAndRefresh(ctx, "sites", 30*time.Second, siteRegistry.Refresh); err != nil {
		return err
	}

	outbox := webhooks.NewOutbox(db, siteRegistry)
	go outbox.Run(ctx)

	if err := worker.Start(nc, db, outbox.Enqueue); err != nil {
		return fmt.Errorf("start persistence worker: %w", err)
	}

	shopRepo := shop.NewRepository(db)
	catalog := shop.NewCatalog(shopRepo)
	if err := loadAndRefresh(ctx, "the product catalog", time.Minute, catalog.Refresh); err != nil {
		return err
	}

	learningStats := learning.NewStats(db, cfg.LearningDelay)
	if err := loadAndRefresh(ctx, "intervention outcomes", 30*time.Second, learningStats.Refresh); err != nil {
		return err
	}

	predictor := inference.NewPredictor(cfg.OnnxRuntimeLibPath, cfg.ModelPath, cfg.ModelMetadataPath, cfg.InferenceTimeout)
	models := inference.NewModels(predictor, cfg.OnnxRuntimeLibPath, cfg.InferenceTimeout)
	defer models.Close()
	if err := inference.RegisterModel(ctx, db, predictor); err != nil {
		return fmt.Errorf("register model version: %w", err)
	}
	if err := models.LoadStored(ctx, db); err != nil {
		return fmt.Errorf("load site models: %w", err)
	}

	tokens := auth.NewManager(cfg.JWTSecret)
	sessionStore := sessions.NewStore(valkey, cfg.SessionTTL)
	sessionRepo := sessions.NewRepository(db)
	go sessions.Sweeper{
		Repo:          sessionRepo,
		Store:         sessionStore,
		InactiveAfter: cfg.SessionTTL,
		EndGrace:      cfg.SessionEndGrace,
		Notify:        outbox.Enqueue,
		Cleanup:       shopRepo.DeleteExpiredCarts,
	}.Run(ctx)

	storeSettings := shop.NewStoreSettings(cfg.FreeShippingThreshold, cfg.ShippingFee)
	shopperOf := func(ctx context.Context, sessionID string) (shop.Shopper, error) {
		row, err := sessionRepo.Find(ctx, sessionID)
		return shop.Shopper{SiteID: row.SiteID, SessionID: sessionID, AnonymousUserID: row.AnonymousUserID}, err
	}
	ingestService := ingest.NewService(ingest.Dependencies{
		Store:          sessionStore,
		Repo:           sessionRepo,
		Valkey:         valkey,
		NATS:           nc,
		Tokens:         tokens,
		Models:         models,
		Policy:         interventionPolicy(cfg),
		HoldoutPercent: cfg.HoldoutPercent,
		Sites:          siteRegistry,
		Catalog:        catalog,
		Shop:           shopRepo,
		StoreSettings:  storeSettings,
		Learning:       learningStats,
	})

	adminQueries := admin.NewQueries(db)
	policySettings := adminPolicySettings(cfg)
	router, err := server.NewRouter(cfg, valkey, tokens, siteRegistry, server.Handlers{
		Health:    &server.HealthHandler{DB: db, Valkey: valkey, NATS: nc, Predictor: predictor},
		Shop:      shop.NewHandler(shopRepo, storeSettings, shopperOf, outbox.Enqueue),
		Ingest:    ingest.NewHandler(ingestService),
		AdminAuth: admin.NewAuthHandler(tokens, cfg.AdminUsername, cfg.AdminPassword),
		Sites:     admin.NewSiteAdmin(siteRepo, siteRegistry, outbox, shopRepo, catalog, adminQueries, learningStats, !cfg.IsProduction()),
		Models:    admin.NewModelAdmin(db, models, siteRepo, siteRegistry, adminQueries, policySettings),
		Admin:     admin.NewHandler(sessionStore, adminQueries, admin.Settings{SessionTTL: cfg.SessionTTL, Policy: policySettings}),
	})
	if err != nil {
		return fmt.Errorf("build router: %w", err)
	}
	return serve(ctx, cfg, router)
}

func interventionPolicy(cfg config.Config) policy.Config {
	return policy.Config{
		LowThreshold:    cfg.RiskLowThreshold,
		MediumThreshold: cfg.RiskMediumThreshold,
		HighThreshold:   cfg.RiskHighThreshold,
		Cooldown:        cfg.InterventionCooldown,
		MaxPerSession:   cfg.MaxInterventionsPerSession,
		MinEvents:       cfg.MinEventsForIntervention,
	}
}

func adminPolicySettings(cfg config.Config) admin.PolicySettings {
	return admin.PolicySettings{
		RiskLowThreshold:           cfg.RiskLowThreshold,
		RiskMediumThreshold:        cfg.RiskMediumThreshold,
		RiskHighThreshold:          cfg.RiskHighThreshold,
		CooldownSeconds:            int(cfg.InterventionCooldown.Seconds()),
		MaxInterventionsPerSession: cfg.MaxInterventionsPerSession,
		MinEventsForIntervention:   cfg.MinEventsForIntervention,
		HoldoutPercent:             cfg.HoldoutPercent,
		FreeShippingThreshold:      cfg.FreeShippingThreshold,
	}
}

func loadAndRefresh(ctx context.Context, name string, every time.Duration, refresh func(context.Context) error) error {
	if err := refresh(ctx); err != nil {
		return fmt.Errorf("load %s: %w", name, err)
	}
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := refresh(ctx); err != nil {
					slog.Warn("could not refresh "+name, "error", err)
				}
			}
		}
	}()
	return nil
}

func serve(ctx context.Context, cfg config.Config, router http.Handler) error {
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
