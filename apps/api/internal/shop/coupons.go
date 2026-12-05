package shop

import (
	"context"
	"crypto/rand"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"mira-stream/api/internal/sites"
)

const (
	codeAlphabet       = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	couponCooldownDays = 7
)

type RejectedError struct {
	Reason string
}

func (e RejectedError) Error() string {
	return e.Reason
}

func (c Coupon) DiscountFor(subtotal int) int {
	return min(subtotal*c.Percent/100, c.MaxDiscount)
}

func (r *Repository) CouponReady(ctx context.Context, shopper Shopper, settings sites.CouponSettings, now time.Time) (bool, error) {
	local := now.In(storeZone)
	startOfDay := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, storeZone)

	var recentForShopper, issuedToday int
	err := r.db.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE anonymous_user_id = $2)::int,
			coalesce(sum(max_discount) FILTER (WHERE created_at >= $4), 0)::int
		FROM coupons
		WHERE site_id = $1 AND created_at > $3`,
		shopper.SiteID, shopper.AnonymousUserID, now.AddDate(0, 0, -couponCooldownDays), startOfDay).
		Scan(&recentForShopper, &issuedToday)
	return recentForShopper == 0 && issuedToday+settings.MaxDiscount <= settings.DailyBudget, err
}

func (r *Repository) IssueCoupon(ctx context.Context, shopper Shopper, interventionID string, settings sites.CouponSettings, now time.Time) (Coupon, error) {
	coupon := Coupon{
		Code:        "SAVE" + strconv.Itoa(settings.Percent) + "-" + randomCode(6),
		Percent:     settings.Percent,
		MaxDiscount: settings.MaxDiscount,
		MinCart:     settings.MinCart,
		ExpiresAt:   now.Add(time.Duration(settings.ValidMinutes) * time.Minute),
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO coupons (code, site_id, session_id, anonymous_user_id, intervention_id, percent, max_discount,
			min_cart, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		coupon.Code, shopper.SiteID, shopper.SessionID, shopper.AnonymousUserID, interventionID,
		coupon.Percent, coupon.MaxDiscount, coupon.MinCart, now, coupon.ExpiresAt)
	return coupon, err
}

func (r *Repository) CheckCoupon(ctx context.Context, shopper Shopper, code string, subtotal int, now time.Time) (Coupon, int, error) {
	coupon, err := findCoupon(ctx, r.db, shopper, code, now, "")
	if err != nil {
		return coupon, 0, err
	}
	if subtotal < coupon.MinCart {
		return coupon, 0, RejectedError{"This coupon needs a cart of at least " + strconv.Itoa(coupon.MinCart) + " rupees"}
	}
	return coupon, coupon.DiscountFor(subtotal), nil
}

func findCoupon(ctx context.Context, db pgxQuerier, shopper Shopper, code string, now time.Time, lock string) (Coupon, error) {
	coupon := Coupon{Code: code}
	var redeemedAt *time.Time
	err := db.QueryRow(ctx, `
		SELECT percent, max_discount, min_cart, expires_at, redeemed_at
		FROM coupons WHERE code = $1 AND site_id = $2 AND anonymous_user_id = $3`+lock,
		code, shopper.SiteID, shopper.AnonymousUserID).
		Scan(&coupon.Percent, &coupon.MaxDiscount, &coupon.MinCart, &coupon.ExpiresAt, &redeemedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return coupon, RejectedError{"This coupon code is not valid"}
	case err != nil:
		return coupon, err
	case redeemedAt != nil:
		return coupon, RejectedError{"This coupon has already been used"}
	case now.After(coupon.ExpiresAt):
		return coupon, RejectedError{"This coupon has expired"}
	}
	return coupon, nil
}

func randomCode(length int) string {
	code := make([]byte, length)
	rand.Read(code)
	for i, value := range code {
		code[i] = codeAlphabet[int(value)%len(codeAlphabet)]
	}
	return string(code)
}
