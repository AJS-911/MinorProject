package admin

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/features"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/respond"
	"mira-stream/api/internal/sites"
)

const (
	maxModelUploadBytes = 64 << 20
	rolloutWindow       = 7 * 24 * time.Hour
)

var versionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,80}$`)

type ModelAdmin struct {
	db       *pgxpool.Pool
	models   *inference.Models
	repo     *sites.Repository
	registry *sites.Registry
	queries  *Queries
	policy   PolicySettings
}

func NewModelAdmin(db *pgxpool.Pool, models *inference.Models, repo *sites.Repository, registry *sites.Registry,
	queries *Queries, policy PolicySettings) *ModelAdmin {
	return &ModelAdmin{db: db, models: models, repo: repo, registry: registry, queries: queries, policy: policy}
}

func (a *ModelAdmin) Info(c *gin.Context) {
	siteID := siteParam(c)
	site, ok := a.registry.Get(siteID)
	if !ok {
		respond.Error(c, http.StatusNotFound, "site not found")
		return
	}
	versions, err := a.queries.ModelVersions(c.Request.Context(), siteID)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	rollout, err := a.queries.Rollout(c.Request.Context(), siteID, time.Now().Add(-rolloutWindow))
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, ModelInfo{
		Mode:     a.models.Base().Status(),
		Versions: versions,
		Policy:   a.policy,
		Serving:  site.Settings.Models,
		Rollout:  rollout,
	})
}

func (a *ModelAdmin) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxModelUploadBytes)
	var request struct {
		SiteID   string          `json:"site_id"`
		Metadata json.RawMessage `json:"metadata"`
		ONNX     string          `json:"onnx"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		respond.Error(c, http.StatusBadRequest, "send JSON with site_id, metadata and the base64 onnx model (at most 64 MB)")
		return
	}
	if _, ok := a.registry.Get(request.SiteID); !ok {
		respond.Error(c, http.StatusNotFound, "site not found")
		return
	}

	metadata, err := inference.ParseMetadata(request.Metadata)
	if err == nil {
		err = checkModel(metadata, request.SiteID)
	}
	onnxData, decodeErr := base64.StdEncoding.DecodeString(request.ONNX)
	if err == nil && (decodeErr != nil || len(onnxData) == 0) {
		err = errors.New("onnx must be the base64-encoded model file")
	}
	if err != nil {
		respond.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if _, exists := a.models.SiteOf(metadata.Version); exists {
		respond.Error(c, http.StatusConflict, "a model with this version already exists")
		return
	}

	predictor, err := a.models.Check(metadata, onnxData)
	if err != nil {
		respond.Error(c, http.StatusUnprocessableEntity, "the model could not be loaded: "+err.Error())
		return
	}
	err = inference.SaveSiteModel(c.Request.Context(), a.db, metadata, request.Metadata, onnxData)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		predictor.Close()
		respond.Error(c, http.StatusConflict, "a model with this version already exists")
		return
	}
	if err != nil {
		predictor.Close()
		respond.InternalError(c, err)
		return
	}
	a.models.Put(predictor)
	c.JSON(http.StatusCreated, gin.H{"version": metadata.Version, "site_id": metadata.SiteID})
}

func (a *ModelAdmin) Assign(c *gin.Context) {
	site, ok := a.registry.Get(c.Param("id"))
	if !ok {
		respond.Error(c, http.StatusNotFound, "site not found")
		return
	}
	var models sites.ModelSettings
	if err := c.ShouldBindJSON(&models); err != nil {
		respond.Error(c, http.StatusBadRequest, "send JSON with active, challenger and challenger_percent")
		return
	}

	settings := site.Settings
	settings.Models = models
	problems := settings.Validate()
	for _, version := range []string{models.Active, models.Challenger} {
		if owner, exists := a.models.SiteOf(version); version != "" && (!exists || owner != site.SiteID) {
			problems = append(problems, "model "+version+" is not a model of this site")
		}
	}
	if len(problems) > 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": problems[0], "details": problems})
		return
	}

	if err := a.repo.SetModels(c.Request.Context(), site.SiteID, models); err != nil {
		respond.InternalError(c, err)
		return
	}
	if err := a.registry.Refresh(c.Request.Context()); err != nil {
		respond.InternalError(c, err)
		return
	}
	updated, _ := a.registry.Get(site.SiteID)
	c.JSON(http.StatusOK, updated)
}

func checkModel(metadata inference.Metadata, siteID string) error {
	if !versionPattern.MatchString(metadata.Version) {
		return errors.New("version must be 3 to 81 lowercase letters, digits, dots, dashes or underscores")
	}
	if metadata.SiteID != siteID {
		return errors.New("metadata.site_id must match site_id")
	}
	known := features.Names()
	for _, name := range metadata.FeatureNames {
		if !slices.Contains(known, name) {
			return errors.New("the model uses an unknown feature " + name)
		}
	}
	return nil
}
