package ingest

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/middleware"
	"mira-stream/api/internal/respond"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateSession(c *gin.Context) {
	var request struct {
		AnonymousUserID string `json:"anonymous_user_id"`
		SiteKey         string `json:"site_key"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || !ids.IsAnonymousID(request.AnonymousUserID) {
		respond.Error(c, http.StatusBadRequest, "anonymous_user_id is missing or invalid")
		return
	}

	info, err := h.service.CreateSession(c.Request.Context(), request.AnonymousUserID, request.SiteKey, c.GetHeader("Origin"))
	switch {
	case errors.Is(err, ErrUnknownSite):
		respond.Error(c, http.StatusBadRequest, "site_key is not valid")
	case errors.Is(err, ErrOriginNotAllowed):
		respond.Error(c, http.StatusForbidden, "this website is not allowed to use this site key")
	case err != nil:
		respond.InternalError(c, err)
	default:
		c.JSON(http.StatusCreated, info)
	}
}

func (h *Handler) ReceiveEvents(c *gin.Context) {
	var batch events.Batch
	if err := c.ShouldBindJSON(&batch); err != nil {
		respond.Error(c, http.StatusBadRequest, "request body must be JSON with an events list")
		return
	}

	sessionID := middleware.Subject(c)
	if problems := events.ValidateBatch(batch, sessionID, time.Now()); len(problems) > 0 {
		metrics.EventsRejected.Add(int64(len(batch.Events)))
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid batch", "details": problems})
		return
	}

	result, err := h.service.ProcessBatch(c.Request.Context(), sessionID, batch)
	if errors.Is(err, ErrSessionClosed) {
		respond.Error(c, http.StatusConflict, "session_closed")
		return
	}
	if err != nil {
		respond.InternalError(c, err)
		return
	}

	metrics.EventsReceived.Add(int64(result.Accepted))
	metrics.EventsDuplicate.Add(int64(result.Duplicates))
	c.JSON(http.StatusOK, result)
}
