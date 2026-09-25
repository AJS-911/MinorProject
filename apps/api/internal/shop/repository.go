package shop

import (
	"context"
	"errors"
	"fmt"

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

func (r *Repository) ListProducts(ctx context.Context, filter ProductFilter) ([]Product, error) {
	query := "SELECT " + productColumns + " FROM products WHERE 1=1"
	var args []any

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

func (r *Repository) GetProduct(ctx context.Context, id string) (Product, error) {
	rows, err := r.db.Query(ctx, "SELECT "+productColumns+" FROM products WHERE product_id = $1", id)
	if err != nil {
		return Product{}, err
	}

	product, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Product])
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, ErrProductNotFound
	}
	return product, err
}

func (r *Repository) RelatedProducts(ctx context.Context, product Product, limit int) ([]Product, error) {
	query := "SELECT " + productColumns + ` FROM products
		WHERE category = $1 AND product_id <> $2
		ORDER BY rating DESC, name LIMIT $3`
	return r.queryProducts(ctx, query, product.Category, product.ProductID, limit)
}

func (r *Repository) Categories(ctx context.Context) ([]Category, error) {
	rows, err := r.db.Query(ctx, "SELECT category, count(*) FROM products GROUP BY category ORDER BY category")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
}

func (r *Repository) queryProducts(ctx context.Context, query string, args ...any) ([]Product, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Product])
}
