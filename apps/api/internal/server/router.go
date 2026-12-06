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
	"mira-stream/api/internal/sites"
)

const (
	adminLoginsPerMinute    = 5
	assistantCallsPerMinute = 30
	storeRequestsPerMinute  = 30
)

type Handlers struct {
	Health    *HealthHandler
	Shop      *shop.Handler
	Ingest    *ingest.Handler
	AdminAuth *admin.AuthHandler
	Admin     *admin.Handler
	Sites     *admin.SiteAdmin
	Models    *admin.ModelAdmin
}

func NewRouter(cfg config.Config, valkey *redis.Client, tokens *auth.Manager, registry *sites.Registry, handlers Handlers) (*gin.Engine, error) {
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
		AllowOrigins:    cfg.CORSAllowedOrigins,
		AllowOriginFunc: registry.AllowsOrigin,
		AllowMethods:    []string{"GET", "POST", "PUT", "OPTIONS"},
		AllowHeaders:    []string{"Authorization", "Content-Type", "Content-Encoding"},
		ExposeHeaders:   []string{"Retry-After"},
		MaxAge:          12 * time.Hour,
	}))

	router.GET("/health", handlers.Health.Check)

	api := router.Group("/api/v1")
	api.GET("/products", handlers.Shop.ListProducts)
	api.GET("/products/:id", handlers.Shop.GetProduct)
	api.GET("/products/:id/related", handlers.Shop.RelatedProducts)
	api.GET("/categories", handlers.Shop.Categories)
	api.GET("/store/settings", handlers.Shop.StoreSettings)
	api.GET("/store/delivery-estimate", handlers.Shop.DeliveryEstimate)
	api.POST("/store/assistant",
		middleware.RateLimit(valkey, "assistant", assistantCallsPerMinute, middleware.ByIP),
		handlers.Shop.Assistant)
	api.GET("/saved-carts/:token", handlers.Shop.GetSavedCart)

	requireSession := middleware.RequireRole(tokens, auth.RoleSession)
	limitStore := middleware.RateLimit(valkey, "store", storeRequestsPerMinute, middleware.BySubject)
	api.POST("/orders", requireSession, limitStore, handlers.Shop.PlaceOrder)
	api.POST("/coupons/check", requireSession, limitStore, handlers.Shop.CheckCoupon)
	api.POST("/saved-carts", requireSession, limitStore, handlers.Shop.SaveCart)

	api.POST("/sessions",
		middleware.RateLimit(valkey, "sessions", cfg.RateLimitSessionsPerMinute, middleware.ByIP),
		handlers.Ingest.CreateSession)
	api.POST("/events",
		requireSession,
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
	adminRoutes.GET("/model", requireAdmin, handlers.Models.Info)
	adminRoutes.POST("/models", requireAdmin, handlers.Models.Upload)
	adminRoutes.PUT("/sites/:id/models", requireAdmin, handlers.Models.Assign)
	adminRoutes.GET("/actions", requireAdmin, handlers.Sites.Actions)
	adminRoutes.GET("/sites", requireAdmin, handlers.Sites.List)
	adminRoutes.POST("/sites", requireAdmin, handlers.Sites.Create)
	adminRoutes.PUT("/sites/:id", requireAdmin, handlers.Sites.Update)
	adminRoutes.POST("/sites/:id/webhook-secret", requireAdmin, handlers.Sites.RotateWebhookSecret)
	adminRoutes.POST("/sites/:id/webhook-test", requireAdmin, handlers.Sites.TestWebhook)
	adminRoutes.GET("/sites/:id/webhooks", requireAdmin, handlers.Sites.Webhooks)
	adminRoutes.PUT("/sites/:id/products", requireAdmin, handlers.Sites.UploadProducts)
	adminRoutes.GET("/sites/:id/learning", requireAdmin, handlers.Sites.Learning)
	adminRoutes.POST("/sites/:id/learning/restart", requireAdmin, handlers.Sites.RestartLearning)

	return router, nil
}
