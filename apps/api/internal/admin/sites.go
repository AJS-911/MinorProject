package admin

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/learning"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/respond"
	"mira-stream/api/internal/shop"
	"mira-stream/api/internal/sites"
	"mira-stream/api/internal/webhooks"
)

const (
	maxFeedProducts    = 500
	learningReportDays = 30
)

var categoryPattern = regexp.MustCompile(`^[a-z]{2,30}$`)

type SiteAdmin struct {
	repo      *sites.Repository
	registry  *sites.Registry
	outbox    *webhooks.Outbox
	shop      *shop.Repository
	catalog   *shop.Catalog
	queries   *Queries
	learning  *learning.Stats
	allowHTTP bool
}

func NewSiteAdmin(repo *sites.Repository, registry *sites.Registry, outbox *webhooks.Outbox, shopRepo *shop.Repository,
	catalog *shop.Catalog, queries *Queries, learningStats *learning.Stats, allowHTTP bool) *SiteAdmin {
	return &SiteAdmin{repo: repo, registry: registry, outbox: outbox, shop: shopRepo, catalog: catalog, queries: queries,
		learning: learningStats, allowHTTP: allowHTTP}
}

func (a *SiteAdmin) Actions(c *gin.Context) {
	c.JSON(http.StatusOK, policy.Catalog())
}

func (a *SiteAdmin) List(c *gin.Context) {
	c.JSON(http.StatusOK, a.registry.List())
}

func (a *SiteAdmin) Create(c *gin.Context) {
	var request struct {
		Name           string   `json:"name"`
		AllowedOrigins []string `json:"allowed_origins"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		respond.Error(c, http.StatusBadRequest, "name and allowed_origins are required")
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	if err := errors.Join(sites.ValidateName(request.Name), sites.ValidateOrigins(request.AllowedOrigins, a.allowHTTP)); err != nil {
		respond.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if request.AllowedOrigins == nil {
		request.AllowedOrigins = []string{}
	}

	site, err := a.repo.Create(c.Request.Context(), request.Name, request.AllowedOrigins)
	if errors.Is(err, sites.ErrSiteExists) {
		respond.Error(c, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	if a.refresh(c) {
		c.JSON(http.StatusCreated, site)
	}
}

func (a *SiteAdmin) Update(c *gin.Context) {
	current, ok := a.site(c)
	if !ok {
		return
	}

	var request struct {
		Name           string         `json:"name"`
		AllowedOrigins []string       `json:"allowed_origins"`
		Settings       sites.Settings `json:"settings"`
		WebhookURL     string         `json:"webhook_url"`
	}
	request.Settings = sites.DefaultSettings()
	if err := c.ShouldBindJSON(&request); err != nil {
		respond.Error(c, http.StatusBadRequest, "request body must be JSON with name, allowed_origins, settings and webhook_url")
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	request.WebhookURL = strings.TrimSpace(request.WebhookURL)
	if current.SiteID == sites.DemoSiteID || request.AllowedOrigins == nil {
		request.AllowedOrigins = current.AllowedOrigins
	}
	request.Settings.Models = current.Settings.Models

	problems := request.Settings.Validate()
	for _, err := range []error{
		sites.ValidateName(request.Name),
		sites.ValidateOrigins(request.AllowedOrigins, a.allowHTTP),
		sites.ValidateWebhookURL(request.WebhookURL, a.allowHTTP),
	} {
		if err != nil {
			problems = append(problems, err.Error())
		}
	}
	if len(problems) > 0 {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": strings.Join(problems, "; "), "details": problems})
		return
	}

	err := a.repo.Update(c.Request.Context(), current.SiteID, request.Name, request.AllowedOrigins, request.Settings, request.WebhookURL)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	if a.refresh(c) {
		site, _ := a.registry.Get(current.SiteID)
		c.JSON(http.StatusOK, site)
	}
}

func (a *SiteAdmin) RotateWebhookSecret(c *gin.Context) {
	site, ok := a.site(c)
	if !ok {
		return
	}
	secret, err := a.repo.RotateWebhookSecret(c.Request.Context(), site.SiteID)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	if a.refresh(c) {
		c.JSON(http.StatusOK, gin.H{"webhook_secret": secret})
	}
}

func (a *SiteAdmin) TestWebhook(c *gin.Context) {
	site, ok := a.site(c)
	if !ok {
		return
	}
	if !site.Subscribes(sites.WebhookTest) {
		respond.Error(c, http.StatusBadRequest, "set a webhook URL and create a secret first")
		return
	}
	a.outbox.Enqueue(c.Request.Context(), site.SiteID, sites.WebhookTest, gin.H{"message": "Test event from the MIRA dashboard", "sent_at": time.Now().UTC()})
	c.JSON(http.StatusAccepted, gin.H{"queued": true})
}

func (a *SiteAdmin) Webhooks(c *gin.Context) {
	site, ok := a.site(c)
	if !ok {
		return
	}
	deliveries, err := a.outbox.Recent(c.Request.Context(), site.SiteID, 50)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, deliveries)
}

func (a *SiteAdmin) UploadProducts(c *gin.Context) {
	site, ok := a.site(c)
	if !ok {
		return
	}
	var products []shop.Product
	if err := c.ShouldBindJSON(&products); err != nil || len(products) == 0 || len(products) > maxFeedProducts {
		respond.Error(c, http.StatusBadRequest, "send a JSON list of 1 to 500 products")
		return
	}
	for i, product := range products {
		if problem := productProblem(product); problem != "" {
			respond.Error(c, http.StatusBadRequest, "product "+product.ProductID+" (row "+strconv.Itoa(i+1)+"): "+problem)
			return
		}
	}

	if err := a.shop.UpsertProducts(c.Request.Context(), site.SiteID, products); err != nil {
		respond.InternalError(c, err)
		return
	}
	if err := a.catalog.Refresh(c.Request.Context()); err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"saved": len(products)})
}

func (a *SiteAdmin) Learning(c *gin.Context) {
	site, ok := a.site(c)
	if !ok {
		return
	}
	since := time.Now().AddDate(0, 0, -learningReportDays)
	if start, _ := site.Settings.LearningStart(); start.After(since) {
		since = start
	}
	report, err := a.queries.Learning(c.Request.Context(), site.SiteID, since)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	report.Selection = site.Settings.Selection
	report.Since = since
	report.Situations = a.learning.Comparisons(site.SiteID).Situations()
	c.JSON(http.StatusOK, report)
}

func (a *SiteAdmin) RestartLearning(c *gin.Context) {
	site, ok := a.site(c)
	if !ok {
		return
	}
	if err := a.repo.RestartLearning(c.Request.Context(), site.SiteID, time.Now()); err != nil {
		respond.InternalError(c, err)
		return
	}
	if err := a.learning.Refresh(c.Request.Context()); err != nil {
		respond.InternalError(c, err)
		return
	}
	if a.refresh(c) {
		updated, _ := a.registry.Get(site.SiteID)
		c.JSON(http.StatusOK, updated)
	}
}

func (a *SiteAdmin) site(c *gin.Context) (sites.Site, bool) {
	site, ok := a.registry.Get(c.Param("id"))
	if !ok {
		respond.Error(c, http.StatusNotFound, "site not found")
	}
	return site, ok
}

func (a *SiteAdmin) refresh(c *gin.Context) bool {
	if err := a.registry.Refresh(c.Request.Context()); err != nil {
		respond.InternalError(c, err)
		return false
	}
	return true
}

func productProblem(product shop.Product) string {
	switch {
	case !ids.IsProductID(product.ProductID):
		return "product_id must be 1 to 32 letters, digits, - or _"
	case utf8.RuneCountInString(strings.TrimSpace(product.Name)) < 2 || utf8.RuneCountInString(product.Name) > 120:
		return "name must be 2 to 120 characters"
	case !categoryPattern.MatchString(product.Category):
		return "category must be 2 to 30 lowercase letters"
	case product.Price < 1 || product.Price > 10000000:
		return "price must be between 1 and 10000000"
	case utf8.RuneCountInString(product.Description) > 500:
		return "description must be at most 500 characters"
	case product.Rating < 0 || product.Rating > 5:
		return "rating must be between 0 and 5"
	case product.Stock < 0 || product.Stock > 1000000:
		return "stock must be between 0 and 1000000"
	}
	return ""
}
