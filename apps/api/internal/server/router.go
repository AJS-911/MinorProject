package server

import (
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"mira-stream/api/internal/admin"
	"mira-stream/api/internal/auth"
	"mira-stream/api/internal/config"
	"mira-stream/api/internal/ingest"
	"mira-stream/api/internal/middleware"
	"mira-stream/api/internal/shop"
)

const adminLoginsPerMinute = 5

type Handlers struct {
	Health    *HealthHandler
	Shop      *shop.Handler
	Ingest    *ingest.Handler
	AdminAuth *admin.AuthHandler
	Admin     *admin.Handler
}

func NewRouter(cfg config.Config, valkey *redis.Client, tokens *auth.Manager, handlers Handlers) (*gin.Engine, error) {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, err
	}

	router.Use(gin.Recovery(), middleware.RequestLogger(), middleware.Metrics())
	router.Use(middleware.SecurityHeaders(cfg.IsProduction()))
	router.Use(cors.New(cors.Config{
		AllowOrigins:  cfg.CORSAllowedOrigins,
		AllowMethods:  []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:  []string{"Authorization", "Content-Type", "Content-Encoding"},
		ExposeHeaders: []string{"Retry-After"},
		MaxAge:        12 * time.Hour,
	}))

	router.GET("/health", handlers.Health.Check)

	api := router.Group("/api/v1")
	api.GET("/products", handlers.Shop.ListProducts)
	api.GET("/products/:id", handlers.Shop.GetProduct)
	api.GET("/products/:id/related", handlers.Shop.RelatedProducts)
	api.GET("/categories", handlers.Shop.Categories)
	api.GET("/store/settings", handlers.Shop.StoreSettings)

	api.POST("/sessions",
		middleware.RateLimit(valkey, "sessions", cfg.RateLimitSessionsPerMinute, middleware.ByIP),
		handlers.Ingest.CreateSession)
	api.POST("/events",
		middleware.RequireRole(tokens, auth.RoleSession),
		middleware.RateLimit(valkey, "events", cfg.RateLimitEventsPerMinute, middleware.BySubject),
		middleware.LimitAndDecompress(),
		handlers.Ingest.ReceiveEvents)

	adminRoutes := api.Group("/admin")
	adminRoutes.POST("/login",
		middleware.RateLimit(valkey, "login", adminLoginsPerMinute, middleware.ByIP),
		handlers.AdminAuth.Login)

	requireAdmin := middleware.RequireRole(tokens, auth.RoleAdmin)
	adminRoutes.GET("/me", requireAdmin, handlers.AdminAuth.Me)
	adminRoutes.GET("/sessions/:id/live", requireAdmin, handlers.Admin.LiveSession)
	adminRoutes.GET("/metrics", requireAdmin, handlers.Admin.Metrics)
	adminRoutes.GET("/overview", requireAdmin, handlers.Admin.Overview)
	adminRoutes.GET("/sessions", requireAdmin, handlers.Admin.ListSessions)
	adminRoutes.GET("/sessions/:id", requireAdmin, handlers.Admin.SessionDetail)
	adminRoutes.GET("/model", requireAdmin, handlers.Admin.Model)

	return router, nil
}
