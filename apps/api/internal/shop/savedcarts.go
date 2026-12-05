package shop

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"mira-stream/api/internal/ids"
)

const savedCartLifetime = 7 * 24 * time.Hour

var ErrSavedCartNotFound = errors.New("saved cart not found")

type SaveCartRequest struct {
	Items   []CartLine `json:"items"`
	Email   string     `json:"email"`
	Consent bool       `json:"consent"`
}

func (r *Repository) SaveCart(ctx context.Context, shopper Shopper, request SaveCartRequest, now time.Time) (SavedCart, error) {
	items, err := lineItems(ctx, r.db, shopper.SiteID, request.Items, "")
	if err != nil {
		return SavedCart{}, err
	}

	email := ""
	if request.Consent {
		email = request.Email
	}
	cart := SavedCart{
		Token:     ids.New("cart_"),
		Items:     items,
		CartValue: subtotal(items),
		ExpiresAt: now.Add(savedCartLifetime),
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO saved_carts (token, site_id, session_id, items, cart_value, email, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		cart.Token, shopper.SiteID, shopper.SessionID, request.Items, cart.CartValue, email, now, cart.ExpiresAt)
	return cart, err
}

func (r *Repository) SavedCart(ctx context.Context, token string, now time.Time) (SavedCart, error) {
	cart := SavedCart{Token: token}
	var siteID string
	var lines []CartLine
	err := r.db.QueryRow(ctx, "SELECT site_id, items, expires_at FROM saved_carts WHERE token = $1 AND expires_at > $2",
		token, now).Scan(&siteID, &lines, &cart.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return cart, ErrSavedCartNotFound
	}
	if err != nil {
		return cart, err
	}

	cart.Items, err = lineItems(ctx, r.db, siteID, lines, "")
	cart.CartValue = subtotal(cart.Items)
	return cart, err
}

func (r *Repository) DeleteExpiredCarts(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, "DELETE FROM saved_carts WHERE expires_at <= $1", now)
	return tag.RowsAffected(), err
}
