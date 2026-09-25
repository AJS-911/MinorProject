package sessions

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"mira-stream/api/internal/events"
)

func at(seconds int) time.Time {
	return time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC).Add(time.Duration(seconds) * time.Second)
}

func event(eventType string, seconds int) events.Event {
	return events.Event{EventType: eventType, Timestamp: at(seconds)}
}

func productView(productID string, seconds int) events.Event {
	e := event(events.ProductView, seconds)
	e.ProductID = productID
	return e
}

func cartEvent(eventType string, seconds, items, value int) events.Event {
	e := event(eventType, seconds)
	e.ProductID = "101"
	e.Metadata = map[string]any{"quantity": 1.0, "cart_items": float64(items), "cart_value": float64(value)}
	return e
}

func TestApplyBuildsSessionState(t *testing.T) {
	state := NewState("sess_1", "anon_1")
	history := []events.Event{
		event(events.SessionStart, 0),
		event(events.PageView, 2),
		productView("101", 5),
		productView("102", 20),
		productView("101", 30),
		event(events.Search, 35),
		cartEvent(events.AddToCart, 40, 1, 1999),
		cartEvent(events.CheckoutStart, 90, 1, 1999),
		event(events.Idle, 120),
	}
	for _, e := range history {
		state.Apply(e)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"total events", state.TotalEvents, 9},
		{"activity events", state.EventCount, 8},
		{"page views", state.PageViews, 1},
		{"products viewed", state.ProductsViewed, 3},
		{"search count", state.SearchCount, 1},
		{"cart items", state.CartItems, 1},
		{"cart value", state.CartValue, 1999},
		{"cart additions", state.CartAdditions, 1},
		{"idle count", state.IdleCount, 1},
		{"started at", state.StartedAt, at(0)},
		{"last event at", state.LastEventAt, at(120)},
		{"last activity at", state.LastActivityAt, at(90)},
		{"checkout started at", state.CheckoutStartedAt, at(90)},
		{"last cart change", state.LastCartChangeAt, at(40)},
		{"last product view", state.LastProductViewAt, at(30)},
		{"status", state.Status, StatusActive},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s: got %v, want %v", check.name, check.got, check.want)
		}
	}

	if !slices.Equal(state.ViewedProductIDs, []string{"102", "101"}) {
		t.Errorf("viewed products should be unique with the most recent last, got %v", state.ViewedProductIDs)
	}
}

func TestApplyPurchaseConvertsSession(t *testing.T) {
	state := NewState("sess_1", "anon_1")
	purchase := event(events.Purchase, 10)
	purchase.Metadata = map[string]any{"cart_items": 2.0, "cart_value": 2500.0, "payment_method": "cod"}

	state.Apply(purchase)

	if state.Status != StatusConverted || state.CartValue != 2500 {
		t.Fatalf("expected converted session with cart value 2500, got %s and %d", state.Status, state.CartValue)
	}
}

func TestDismissedInterventionTypesAreRemembered(t *testing.T) {
	state := NewState("sess_1", "anon_1")
	dismissed := event(events.InterventionDismissed, 10)
	dismissed.Metadata = map[string]any{"intervention_id": "int_0123456789abcdef01234567", "intervention_type": events.InterventionReminder}

	state.Apply(dismissed)
	state.Apply(dismissed)

	if !slices.Equal(state.DismissedTypes, []string{events.InterventionReminder}) {
		t.Fatalf("expected one dismissed type, got %v", state.DismissedTypes)
	}
	if state.EventCount != 0 {
		t.Fatal("intervention feedback must not count as shopper activity")
	}
}

func TestViewedProductsAreCapped(t *testing.T) {
	state := NewState("sess_1", "anon_1")
	for i := 1; i <= 60; i++ {
		state.Apply(productView(fmt.Sprint(i), i))
	}

	if len(state.ViewedProductIDs) != maxViewedProducts {
		t.Fatalf("expected %d products, got %d", maxViewedProducts, len(state.ViewedProductIDs))
	}
	if state.ViewedProductIDs[0] != "11" || state.ProductsViewed != 60 {
		t.Fatalf("oldest products should be dropped, got first=%s viewed=%d", state.ViewedProductIDs[0], state.ProductsViewed)
	}
}
