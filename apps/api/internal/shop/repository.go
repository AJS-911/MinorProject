package shop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrProductNotFound = errors.New("product not found")

const productColumns = "product_id, name, category, price, description, rating, stock"

var sortOrders = map[string]string{
	"relevance":  "rating DESC, name",
	"price_asc":  "price ASC, name",
	"price_desc": "price DESC, name",
	"rating":     "rating DESC, name",
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListProducts(ctx context.Context, siteID string, filter ProductFilter) ([]Product, error) {
	query := "SELECT " + productColumns + " FROM products WHERE site_id = $1"
	args := []any{siteID}

	if filter.Query != "" {
		args = append(args, "%"+filter.Query+"%")
		query += fmt.Sprintf(" AND (name ILIKE $%d OR description ILIKE $%d)", len(args), len(args))
	}
	if filter.Category != "" {
		args = append(args, filter.Category)
		query += fmt.Sprintf(" AND category = $%d", len(args))
	}
	if len(filter.IDs) > 0 {
		args = append(args, filter.IDs)
		query += fmt.Sprintf(" AND product_id = ANY($%d)", len(args))
	}

	query += " ORDER BY " + sortOrders[filter.Sort] + " LIMIT 60"
	return r.queryProducts(ctx, query, args...)
}

func (r *Repository) GetProduct(ctx context.Context, siteID, id string) (Product, error) {
	rows, err := r.db.Query(ctx, "SELECT "+productColumns+" FROM products WHERE site_id = $1 AND product_id = $2", siteID, id)
	if err != nil {
		return Product{}, err
	}

	product, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Product])
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrProductNotFound
	}
	return product, err
}

func (r *Repository) RelatedProducts(ctx context.Context, siteID string, product Product, limit int) ([]Product, error) {
	query := "SELECT " + productColumns + ` FROM products
		WHERE site_id = $1 AND category = $2 AND product_id <> $3
		ORDER BY rating DESC, name LIMIT $4`
	return r.queryProducts(ctx, query, siteID, product.Category, product.ProductID, limit)
}

func (r *Repository) Categories(ctx context.Context, siteID string) ([]Category, error) {
	rows, err := r.db.Query(ctx,
		"SELECT category, count(*) FROM products WHERE site_id = $1 GROUP BY category ORDER BY category", siteID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
}

func (r *Repository) AllProducts(ctx context.Context) (map[string][]Product, error) {
	rows, err := r.db.Query(ctx, "SELECT site_id, "+productColumns+" FROM products ORDER BY site_id, product_id")
	if err != nil {
		return nil, err
	}

	bySite := map[string][]Product{}
	var siteID string
	var product Product
	_, err = pgx.ForEachRow(rows, []any{&siteID, &product.ProductID, &product.Name, &product.Category, &product.Price,
		&product.Description, &product.Rating, &product.Stock}, func() error {
		bySite[siteID] = append(bySite[siteID], product)
		return nil
	})
	return bySite, err
}

func (r *Repository) CartCounts(ctx context.Context, since time.Time) (map[string]map[string]int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.site_id, e.product_id, count(DISTINCT e.session_id)::int
		FROM events e JOIN sessions s ON s.session_id = e.session_id
		WHERE e.event_type = 'ADD_TO_CART' AND e.event_time >= $1 AND e.product_id <> ''
		GROUP BY 1, 2`, since)
	if err != nil {
		return nil, err
	}

	counts := map[string]map[string]int{}
	var siteID, productID string
	var carts int
	_, err = pgx.ForEachRow(rows, []any{&siteID, &productID, &carts}, func() error {
		if counts[siteID] == nil {
			counts[siteID] = map[string]int{}
		}
		counts[siteID][productID] = carts
		return nil
	})
	return counts, err
}

func (r *Repository) UpsertProducts(ctx context.Context, siteID string, products []Product) error {
	batch := &pgx.Batch{}
	for _, product := range products {
		batch.Queue(`
			INSERT INTO products (site_id, product_id, name, category, price, description, rating, stock)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (site_id, product_id) DO UPDATE SET
				name = EXCLUDED.name, category = EXCLUDED.category, price = EXCLUDED.price,
				description = EXCLUDED.description, rating = EXCLUDED.rating, stock = EXCLUDED.stock`,
			siteID, product.ProductID, product.Name, product.Category, product.Price, product.Description,
			product.Rating, product.Stock)
	}
	return r.db.SendBatch(ctx, batch).Close()
}

func (r *Repository) queryProducts(ctx context.Context, query string, args ...any) ([]Product, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
}
