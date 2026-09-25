package server

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"

	"mira-stream/api/internal/inference"
)

type HealthHandler struct {
	DB        *pgxpool.Pool
	Valkey    *redis.Client
	NATS      *nats.Conn
	Predictor *inference.Predictor
}

func (h *HealthHandler) Check(c *gin.Context) {
	natsStatus := "down"
	if h.NATS.IsConnected() {
		natsStatus = "up"
	}

	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"postgres": pingStatus(c, h.DB.Ping),
		"valkey": pingStatus(c, func(ctx context.Context) error {
			return h.Valkey.Ping(ctx).Err()
		}),
		"nats":  natsStatus,
		"model": h.Predictor.Status(),
	})
}

func pingStatus(parent context.Context, ping func(context.Context) error) string {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()

	if err := ping(ctx); err != nil {
		return "down"
	}
	return "up"
}
