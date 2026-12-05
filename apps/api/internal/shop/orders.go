package shop

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type pgxQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type OrderRequest struct {
	Items         []CartLine `json:"items"`
	PaymentMethod string     `json:"payment_method"`
	CouponCode    string     `json:"coupon_code"`
}

func (r *Repository) PlaceOrder(ctx context.Context, shopper Shopper, request OrderRequest, settings StoreSettings, now time.Time) (Order, error) {
	if !slices.Contains(settings.PaymentMethods, request.PaymentMethod) {
		return Order{}, RejectedError{"Choose a valid payment method"}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer tx.Rollback(ctx)

	items, err := lineItems(ctx, tx, shopper.SiteID, request.Items, " FOR UPDATE")
	if err != nil {
		return Order{}, err
	}
	for _, item := range items {
		if item.Quantity > item.Stock {
			return Order{}, RejectedError{"Only " + strconv.Itoa(item.Stock) + " left of " + item.Name}
		}
	}

	order := Order{
		OrderID:       "ORD-" + randomCode(8),
		Items:         items,
		Subtotal:      subtotal(items),
		PaymentMethod: request.PaymentMethod,
		CouponCode:    request.CouponCode,
		CreatedAt:     now,
	}
	if order.PaymentMethod == "emi" && order.Subtotal < settings.EMIMinCart {
		return Order{}, RejectedError{"EMI is available for orders of " + strconv.Itoa(settings.EMIMinCart) + " rupees or more"}
	}
	order.Shipping = settings.Shipping(order.Subtotal)

	if request.CouponCode != "" {
		coupon, err := findCoupon(ctx, tx, shopper, request.CouponCode, now, " FOR UPDATE")
		if err != nil {
			return Order{}, err
		}
		if order.Subtotal < coupon.MinCart {
			return Order{}, RejectedError{"This coupon needs a cart of at least " + strconv.Itoa(coupon.MinCart) + " rupees"}
		}
		order.Discount = coupon.DiscountFor(order.Subtotal)
		if _, err := tx.Exec(ctx, "UPDATE coupons SET redeemed_at = $2, order_id = $3 WHERE code = $1",
			request.CouponCode, now, order.OrderID); err != nil {
			return Order{}, err
		}
	}
	order.Total = order.Subtotal + order.Shipping - order.Discount

	for _, item := range items {
		if _, err := tx.Exec(ctx, "UPDATE products SET stock = stock - $3 WHERE site_id = $1 AND product_id = $2",
			shopper.SiteID, item.ProductID, item.Quantity); err != nil {
			return Order{}, err
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO orders (order_id, site_id, session_id, items, subtotal, shipping, discount, total, payment_method,
			coupon_code, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		order.OrderID, shopper.SiteID, shopper.SessionID, order.Items, order.Subtotal, order.Shipping, order.Discount,
		order.Total, order.PaymentMethod, order.CouponCode, now)
	if err != nil {
		return Order{}, err
	}
	return order, tx.Commit(ctx)
}

func lineItems(ctx context.Context, db pgxQuerier, siteID string, lines []CartLine, lock string) ([]LineItem, error) {
	productIDs := make([]string, len(lines))
	for i, line := range lines {
		productIDs[i] = line.ProductID
	}

	rows, err := db.Query(ctx, `
		SELECT product_id, name, category, price, stock FROM products
		WHERE site_id = $1 AND product_id = ANY($2)`+lock, siteID, productIDs)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LineItem])
	if err != nil {
		return nil, err
	}

	items := make([]LineItem, 0, len(lines))
	for _, line := range lines {
		index := slices.IndexFunc(found, func(item LineItem) bool { return item.ProductID == line.ProductID })
		if index < 0 {
			return nil, RejectedError{"A product in your cart is no longer available"}
		}
		item := found[index]
		item.Quantity = line.Quantity
		items = append(items, item)
	}
	return items, nil
}

func subtotal(items []LineItem) int {
	total := 0
	for _, item := range items {
		total += item.Price * item.Quantity
	}
	return total
}
