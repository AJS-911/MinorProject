package features

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"mira-stream/api/internal/sessions"
)

func Extract(state *sessions.State) map[string]float64 {
	now := state.LastEventAt
	duration := secondsSince(now, state.StartedAt, 0)
	minutes := math.Max(duration, 1) / 60

	productsViewed := float64(state.ProductsViewed)
	uniqueProducts := float64(len(state.ViewedProductIDs))
	cartItems := float64(state.CartItems)
	additions := float64(state.CartAdditions)
	removals := float64(state.CartRemovals)
	checkoutStarted := 0.0
	if !state.CheckoutStartedAt.IsZero() {
		checkoutStarted = 1
	}

	return map[string]float64{
		"session_duration_sec":         duration,
		"event_count":                  float64(state.EventCount),
		"events_per_minute":            float64(state.EventCount) / minutes,
		"page_views":                   float64(state.PageViews),
		"products_viewed":              productsViewed,
		"unique_products":              uniqueProducts,
		"product_repetition":           (productsViewed - uniqueProducts) / math.Max(productsViewed, 1),
		"click_count":                  float64(state.ClickCount),
		"search_count":                 float64(state.SearchCount),
		"searches_per_minute":          float64(state.SearchCount) / minutes,
		"cart_items":                   cartItems,
		"cart_value":                   float64(state.CartValue),
		"cart_additions":               additions,
		"cart_removals":                removals,
		"cart_changes":                 additions + removals + float64(state.CartUpdates),
		"cart_instability":             (additions + removals) / math.Max(cartItems, 1),
		"checkout_started":             checkoutStarted,
		"checkout_duration_sec":        secondsSince(now, state.CheckoutStartedAt, 0),
		"checkout_exits":               float64(state.CheckoutExits),
		"idle_count":                   float64(state.IdleCount),
		"exit_intents":                 float64(state.ExitIntents),
		"time_since_last_activity_sec": secondsSince(now, state.LastActivityAt, 0),
		"time_since_product_view_sec":  secondsSince(now, state.LastProductViewAt, -1),
		"time_since_cart_change_sec":   secondsSince(now, state.LastCartChangeAt, -1),
		"session_stage":                sessionStage(state),
	}
}

func Names() []string {
	return slices.Sorted(maps.Keys(Extract(sessions.NewState("", ""))))
}

func Vector(values map[string]float64, names []string) ([]float32, error) {
	vector := make([]float32, len(names))
	for i, name := range names {
		value, ok := values[name]
		if !ok {
			return nil, fmt.Errorf("the model expects an unknown feature %q", name)
		}
		vector[i] = float32(value)
	}
	return vector, nil
}

func secondsSince(now, then time.Time, missing float64) float64 {
	if then.IsZero() {
		return missing
	}
	return now.Sub(then).Seconds()
}

func sessionStage(state *sessions.State) float64 {
	switch {
	case !state.CheckoutStartedAt.IsZero():
		return 3
	case state.CartItems > 0:
		return 2
	case state.ProductsViewed > 0:
		return 1
	default:
		return 0
	}
}
