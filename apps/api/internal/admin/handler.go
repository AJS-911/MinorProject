package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/features"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/respond"
	"mira-stream/api/internal/sessions"
)

type Handler struct {
	store *sessions.Store
}

func NewHandler(store *sessions.Store) *Handler {
	return &Handler{store: store}
}

func (h *Handler) LiveSession(c *gin.Context) {
	state, found, err := h.store.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		respond.Error(c, http.StatusServiceUnavailable, "live session data is unavailable right now")
		return
	}
	if !found {
		respond.Error(c, http.StatusNotFound, "session is not active")
		return
	}

	c.JSON(http.StatusOK, gin.H{"state": state, "features": features.Extract(state)})
}

func (h *Handler) Metrics(c *gin.Context) {
	c.JSON(http.StatusOK, metrics.Snapshot())
}
