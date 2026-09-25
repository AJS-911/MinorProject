package middleware

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"mira-stream/api/internal/cache"
	"mira-stream/api/internal/respond"
)

type KeyFunc func(c *gin.Context) string

func ByIP(c *gin.Context) string {
	return c.ClientIP()
}

func BySubject(c *gin.Context) string {
	return Subject(c)
}

func RateLimit(client *redis.Client, name string, limit int, keyFunc KeyFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, err := cache.Allow(c.Request.Context(), client, name+":"+keyFunc(c), limit)
		if err != nil {
			slog.Warn("rate limiter is unavailable, allowing the request", "error", err)
		}

		if !allowed {
			secondsLeft := 60 - time.Now().Second()
			c.Header("Retry-After", strconv.Itoa(secondsLeft))
			respond.Error(c, http.StatusTooManyRequests, "too many requests, please slow down")
			return
		}
		c.Next()
	}
}
