package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/metrics"
)

const eventsRoute = "/api/v1/events"

func Metrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		metrics.HTTPRequests.Add(1)
		if c.Writer.Status() >= http.StatusInternalServerError {
			metrics.HTTPErrors.Add(1)
		}
		if c.FullPath() == eventsRoute {
			metrics.EventsAPILatency.Add(metrics.Since(start))
		}
	}
}
