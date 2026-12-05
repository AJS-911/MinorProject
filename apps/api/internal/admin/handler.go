package admin

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/features"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/respond"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/sites"
)

var (
	sessionSearchPattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,40}$`)
	sessionStatuses      = map[string]bool{"": true, "active": true, "converted": true, "abandoned": true}
	timeRanges           = map[string]time.Duration{
		"1h":  time.Hour,
		"24h": 24 * time.Hour,
		"7d":  7 * 24 * time.Hour,
		"30d": 30 * 24 * time.Hour,
	}
)

type Handler struct {
	store     *sessions.Store
	queries   *Queries
	predictor *inference.Predictor
	settings  Settings
}

func NewHandler(store *sessions.Store, queries *Queries, predictor *inference.Predictor, settings Settings) *Handler {
	return &Handler{store: store, queries: queries, predictor: predictor, settings: settings}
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

func (h *Handler) Overview(c *gin.Context) {
	rangeName := c.DefaultQuery("range", "24h")
	period, ok := timeRanges[rangeName]
	if !ok {
		respond.Error(c, http.StatusBadRequest, "range must be 1h, 24h, 7d or 30d")
		return
	}

	overview, err := h.queries.Overview(c.Request.Context(), siteParam(c), time.Now().Add(-period), h.settings.SessionTTL)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	overview.Range = rangeName
	c.JSON(http.StatusOK, overview)
}

func (h *Handler) ListSessions(c *gin.Context) {
	filter, err := parseSessionFilter(c)
	if err != nil {
		respond.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	page, err := h.queries.ListSessions(c.Request.Context(), filter)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *Handler) SessionDetail(c *gin.Context) {
	detail, err := h.queries.SessionDetail(c.Request.Context(), c.Param("id"))
	if errors.Is(err, ErrSessionNotFound) {
		respond.Error(c, http.StatusNotFound, "session not found")
		return
	}
	if err != nil {
		respond.InternalError(c, err)
		return
	}

	detail.Policy = h.settings.Policy
	c.JSON(http.StatusOK, detail)
}

func (h *Handler) Model(c *gin.Context) {
	versions, err := h.queries.ModelVersions(c.Request.Context())
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, ModelInfo{Mode: h.predictor.Status(), Versions: versions, Policy: h.settings.Policy})
}

func parseSessionFilter(c *gin.Context) (SessionFilter, error) {
	filter := SessionFilter{
		SiteID: siteParam(c),
		Status: c.Query("status"),
		Search: strings.TrimSpace(c.Query("search")),
	}

	if !sessionStatuses[filter.Status] {
		return filter, errors.New("status must be active, converted or abandoned")
	}
	if filter.Search != "" && !sessionSearchPattern.MatchString(filter.Search) {
		return filter, errors.New("search can only contain letters, digits and underscores")
	}

	var err error
	if filter.Page, err = numberParam(c, "page", 1, 100000); err != nil {
		return filter, err
	}
	filter.Limit, err = numberParam(c, "limit", 20, 50)
	return filter, err
}

func siteParam(c *gin.Context) string {
	return c.DefaultQuery("site", sites.DemoSiteID)
}

func numberParam(c *gin.Context, name string, fallback, maximum int) (int, error) {
	raw := c.Query(name)
	if raw == "" {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > maximum {
		return 0, fmt.Errorf("%s must be a number between 1 and %d", name, maximum)
	}
	return value, nil
}
