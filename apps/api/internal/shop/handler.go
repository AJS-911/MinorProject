package shop

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/middleware"
	"mira-stream/api/internal/respond"
	"mira-stream/api/internal/sites"
)

const (
	maxCartLines   = 20
	maxEmailLength = 254
	maxCartValue   = 10000000
)

var (
	categoryPattern   = regexp.MustCompile(`^[a-z]+$`)
	couponPattern     = regexp.MustCompile(`^SAVE[0-9]{1,2}-[A-Z0-9]{6}$`)
	savedCartPattern  = regexp.MustCompile(`^cart_[a-f0-9]{24}$`)
	emailPattern      = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	errInvalidRequest = errors.New("invalid request")
)

type ShopperFinder func(ctx context.Context, sessionID string) (Shopper, error)

type Notifier func(ctx context.Context, siteID, event string, payload any)

type Handler struct {
	repo     *Repository
	settings StoreSettings
	shopper  ShopperFinder
	notify   Notifier
}

func NewHandler(repo *Repository, settings StoreSettings, shopper ShopperFinder, notify Notifier) *Handler {
	return &Handler{repo: repo, settings: settings, shopper: shopper, notify: notify}
}

func (h *Handler) ListProducts(c *gin.Context) {
	filter, err := parseProductFilter(c)
	if err != nil {
		respond.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	products, err := h.repo.ListProducts(c.Request.Context(), sites.DemoSiteID, filter)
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

	related, err := h.repo.RelatedProducts(c.Request.Context(), sites.DemoSiteID, product, 4)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, related)
}

func (h *Handler) Categories(c *gin.Context) {
	categories, err := h.repo.Categories(c.Request.Context(), sites.DemoSiteID)
	if err != nil {
		respond.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, categories)
}

func (h *Handler) StoreSettings(c *gin.Context) {
	c.JSON(http.StatusOK, h.settings)
}

func (h *Handler) DeliveryEstimate(c *gin.Context) {
	c.JSON(http.StatusOK, EstimateDelivery(time.Now()))
}

func (h *Handler) Assistant(c *gin.Context) {
	var request struct {
		Message   string `json:"message"`
		CartValue int    `json:"cart_value"`
	}
	err := c.ShouldBindJSON(&request)
	length := utf8.RuneCountInString(strings.TrimSpace(request.Message))
	if err != nil || length == 0 || length > 200 || request.CartValue < 0 || request.CartValue > maxCartValue {
		respond.Error(c, http.StatusBadRequest, "message must be 1 to 200 characters and cart_value a valid amount")
		return
	}
	c.JSON(http.StatusOK, Answer(request.Message, request.CartValue, h.settings, time.Now()))
}

func (h *Handler) CheckCoupon(c *gin.Context) {
	var request struct {
		Code     string `json:"code"`
		Subtotal int    `json:"subtotal"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || !couponPattern.MatchString(request.Code) ||
		request.Subtotal < 0 || request.Subtotal > maxCartValue {
		respond.Error(c, http.StatusBadRequest, "This coupon code is not valid")
		return
	}

	shopper, ok := h.currentShopper(c)
	if !ok {
		return
	}
	coupon, discount, err := h.repo.CheckCoupon(c.Request.Context(), shopper, request.Code, request.Subtotal, time.Now())
	if !h.handleError(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"coupon": coupon, "discount": discount})
}

func (h *Handler) PlaceOrder(c *gin.Context) {
	var request OrderRequest
	if err := c.ShouldBindJSON(&request); err != nil || validateLines(request.Items) != nil ||
		(request.CouponCode != "" && !couponPattern.MatchString(request.CouponCode)) {
		respond.Error(c, http.StatusBadRequest, "order must have 1 to 20 products with quantities from 1 to 10")
		return
	}

	shopper, ok := h.currentShopper(c)
	if !ok {
		return
	}
	order, err := h.repo.PlaceOrder(c.Request.Context(), shopper, request, h.settings, time.Now())
	if !h.handleError(c, err) {
		return
	}
	c.JSON(http.StatusCreated, order)
}

func (h *Handler) SaveCart(c *gin.Context) {
	var request SaveCartRequest
	if err := c.ShouldBindJSON(&request); err != nil || validateLines(request.Items) != nil {
		respond.Error(c, http.StatusBadRequest, "cart must have 1 to 20 products with quantities from 1 to 10")
		return
	}
	request.Email = strings.TrimSpace(request.Email)
	if request.Consent && (len(request.Email) > maxEmailLength || !emailPattern.MatchString(request.Email)) {
		respond.Error(c, http.StatusBadRequest, "Enter a valid email address")
		return
	}

	shopper, ok := h.currentShopper(c)
	if !ok {
		return
	}
	now := time.Now()
	cart, err := h.repo.SaveCart(c.Request.Context(), shopper, request, now)
	if !h.handleError(c, err) {
		return
	}
	if request.Consent {
		h.notify(c.Request.Context(), shopper.SiteID, sites.WebhookCartSaved, gin.H{
			"session_id":   shopper.SessionID,
			"email":        request.Email,
			"restore_path": "/cart/restore/" + cart.Token,
			"items":        cart.Items,
			"cart_value":   cart.CartValue,
			"expires_at":   cart.ExpiresAt,
			"saved_at":     now,
		})
	}
	c.JSON(http.StatusCreated, cart)
}

func (h *Handler) GetSavedCart(c *gin.Context) {
	token := c.Param("token")
	if !savedCartPattern.MatchString(token) {
		respond.Error(c, http.StatusNotFound, "This saved cart does not exist or has expired")
		return
	}
	cart, err := h.repo.SavedCart(c.Request.Context(), token, time.Now())
	if errors.Is(err, ErrSavedCartNotFound) {
		respond.Error(c, http.StatusNotFound, "This saved cart does not exist or has expired")
		return
	}
	if !h.handleError(c, err) {
		return
	}
	c.JSON(http.StatusOK, cart)
}

func (h *Handler) currentShopper(c *gin.Context) (Shopper, bool) {
	shopper, err := h.shopper(c.Request.Context(), middleware.Subject(c))
	if err != nil {
		respond.Error(c, http.StatusConflict, "session_closed")
		return shopper, false
	}
	return shopper, true
}

func (h *Handler) handleError(c *gin.Context, err error) bool {
	var rejected RejectedError
	switch {
	case err == nil:
		return true
	case errors.As(err, &rejected):
		respond.Error(c, http.StatusUnprocessableEntity, rejected.Reason)
	default:
		respond.InternalError(c, err)
	}
	return false
}

func (h *Handler) findProduct(c *gin.Context) (Product, bool) {
	product, err := h.repo.GetProduct(c.Request.Context(), sites.DemoSiteID, c.Param("id"))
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

func validateLines(lines []CartLine) error {
	if len(lines) == 0 || len(lines) > maxCartLines {
		return errInvalidRequest
	}
	seen := map[string]bool{}
	for _, line := range lines {
		if !ids.IsProductID(line.ProductID) || line.Quantity < 1 || line.Quantity > MaxQuantity || seen[line.ProductID] {
			return errInvalidRequest
		}
		seen[line.ProductID] = true
	}
	return nil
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
		if slices.ContainsFunc(filter.IDs, func(id string) bool { return !ids.IsProductID(id) }) {
			return filter, errors.New("invalid product id")
		}
	}

	return filter, nil
}
