package shop

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

const (
	popularWindow     = 7 * 24 * time.Hour
	minPopularCarts   = 3
	cheaperPriceShare = 0.8
	minCheaperRating  = 4.0
	addOnMargin       = 500
)

type Catalog struct {
	repo     *Repository
	mu       sync.RWMutex
	products map[string][]Product
	carts    map[string]map[string]int
}

func NewCatalog(repo *Repository) *Catalog {
	return &Catalog{repo: repo, products: map[string][]Product{}, carts: map[string]map[string]int{}}
}

func (c *Catalog) Refresh(ctx context.Context) error {
	products, err := c.repo.AllProducts(ctx)
	if err != nil {
		return err
	}
	carts, err := c.repo.CartCounts(ctx, time.Now().Add(-popularWindow))
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.products, c.carts = products, carts
	c.mu.Unlock()
	return nil
}

func (c *Catalog) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.Refresh(ctx); err != nil {
				slog.Warn("could not refresh the product catalog", "error", err)
			}
		}
	}
}

func (c *Catalog) Product(siteID, productID string) (Product, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	index := slices.IndexFunc(c.products[siteID], func(product Product) bool {
		return product.ProductID == productID
	})
	if index < 0 {
		return Product{}, false
	}
	return c.products[siteID][index], true
}

func (c *Catalog) AddOns(siteID string, gap int, exclude []string, limit int) []Product {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var options []Product
	for _, product := range c.products[siteID] {
		fits := product.Price >= gap && product.Price <= 2*gap+addOnMargin
		if fits && product.Stock > 0 && !slices.Contains(exclude, product.ProductID) {
			options = append(options, product)
		}
	}
	slices.SortFunc(options, func(a, b Product) int {
		return a.Price - b.Price
	})
	return options[:min(limit, len(options))]
}

func (c *Catalog) CheaperAlternative(siteID string, productIDs []string) (Product, Product, bool) {
	for i := len(productIDs) - 1; i >= 0; i-- {
		original, ok := c.Product(siteID, productIDs[i])
		if !ok {
			continue
		}
		if alternative, found := c.cheaperThan(siteID, original); found {
			return original, alternative, true
		}
	}
	return Product{}, Product{}, false
}

func (c *Catalog) cheaperThan(siteID string, original Product) (Product, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var best Product
	found := false
	for _, product := range c.products[siteID] {
		cheaper := float64(product.Price) <= float64(original.Price)*cheaperPriceShare
		suitable := product.Category == original.Category && product.Stock > 0 && product.Rating >= minCheaperRating
		if cheaper && suitable && (!found || product.Rating > best.Rating) {
			best, found = product, true
		}
	}
	return best, found
}

func (c *Catalog) LowStock(siteID string, productIDs []string) (Product, bool) {
	for i := len(productIDs) - 1; i >= 0; i-- {
		product, ok := c.Product(siteID, productIDs[i])
		if ok && product.Stock > 0 && product.Stock <= LowStockLimit {
			return product, true
		}
	}
	return Product{}, false
}

func (c *Catalog) Popular(siteID string, productIDs []string) (Product, int, bool) {
	for i := len(productIDs) - 1; i >= 0; i-- {
		product, ok := c.Product(siteID, productIDs[i])
		if !ok {
			continue
		}
		c.mu.RLock()
		carts := c.carts[siteID][product.ProductID]
		c.mu.RUnlock()
		if carts >= minPopularCarts {
			return product, carts, true
		}
	}
	return Product{}, 0, false
}
