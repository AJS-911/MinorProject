package shop

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/respond"
)

var categoryPattern = regexp.MustCompile(`^[a-z]+$`)

type Handler struct {
	repo     *Repository
	settings StoreSettings
}

func NewHandler(repo *Repository, settings StoreSettings) *Handler {
	return &Handler{repo: repo, settings: settings}
}

func (h *Handler) ListProducts(c *gin.Context) {
	filter, err := parseProductFilter(c)
	if err != nil {
		respond.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	products, err := h.repo.ListProducts(c.Request.Context(), filter)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, products)
}

func (h *Handler) GetProduct(c *gin.Context) {
	product, ok := h.findProduct(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, product)
}

func (h *Handler) RelatedProducts(c *gin.Context) {
	product, ok := h.findProduct(c)
	if !ok {
		return
	}

	related, err := h.repo.RelatedProducts(c.Request.Context(), product, 4)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, related)
}

func (h *Handler) Categories(c *gin.Context) {
	categories, err := h.repo.Categories(c.Request.Context())
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, categories)
}

func (h *Handler) StoreSettings(c *gin.Context) {
	c.JSON(http.StatusOK, h.settings)
}

func (h *Handler) findProduct(c *gin.Context) (Product, bool) {
	product, err := h.repo.GetProduct(c.Request.Context(), c.Param("id"))
	if errors.Is(err, ErrProductNotFound) {
		respond.Error(c, http.StatusNotFound, "product not found")
		return product, false
	}
	if err != nil {
		respond.InternalError(c, err)
		return product, false
	}
	return product, true
}

func parseProductFilter(c *gin.Context) (ProductFilter, error) {
	filter := ProductFilter{
		Query:    strings.TrimSpace(c.Query("q")),
		Category: c.Query("category"),
		Sort:     c.DefaultQuery("sort", "relevance"),
	}

	if utf8.RuneCountInString(filter.Query) > 50 {
		return filter, errors.New("search text must be at most 50 characters")
	}
	if filter.Category != "" && !categoryPattern.MatchString(filter.Category) {
		return filter, errors.New("invalid category")
	}
	if _, ok := sortOrders[filter.Sort]; !ok {
		return filter, errors.New("invalid sort option")
	}

	if rawIDs := c.Query("ids"); rawIDs != "" {
		filter.IDs = strings.Split(rawIDs, ",")
		if len(filter.IDs) > 4 {
			return filter, errors.New("at most 4 products can be compared")
		}
		for _, id := range filter.IDs {
			if !ids.IsProductID(id) {
				return filter, errors.New("invalid product id")
			}
		}
	}

	return filter, nil
}
