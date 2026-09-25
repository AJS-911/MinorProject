package features

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/sessions"
)

func at(seconds int) time.Time {
	return time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC).Add(time.Duration(seconds) * time.Second)
}

func stateFrom(history ...events.Event) *sessions.State {
	state := sessions.NewState("sess_1", "anon_1")
	for _, event := range history {
		state.Apply(event)
	}
	return state
}

func simple(eventType string, seconds int) events.Event {
	return events.Event{EventType: eventType, Timestamp: at(seconds)}
}

func productView(productID string, seconds int) events.Event {
	event := simple(events.ProductView, seconds)
	event.ProductID = productID
	return event
}

func cartEvent(eventType string, seconds, items, value int) events.Event {
	event := simple(eventType, seconds)
	event.ProductID = "101"
	event.Metadata = map[string]any{"quantity": 1.0, "cart_items": float64(items), "cart_value": float64(value)}
	return event
}

func assertFeatures(t *testing.T, got map[string]float64, want map[string]float64) {
	t.Helper()
	for name, expected := range want {
		if math.Abs(got[name]-expected) > 1e-9 {
			t.Errorf("%s: got %v, want %v", name, got[name], expected)
		}
	}
}

func TestEmptyStateUsesDefaults(t *testing.T) {
	values := Extract(sessions.NewState("sess_1", "anon_1"))

	assertFeatures(t, values, map[string]float64{
		"session_duration_sec":        0,
		"events_per_minute":           0,
		"time_since_product_view_sec": -1,
		"time_since_cart_change_sec":  -1,
		"session_stage":               0,
	})
}

func TestEngagementAndSearchFeatures(t *testing.T) {
	state := stateFrom(
		simple(events.SessionStart, 0),
		productView("101", 30),
		productView("102", 60),
		productView("101", 90),
		simple(events.ProductClick, 100),
		simple(events.Search, 110),
		simple(events.PageView, 120),
	)

	assertFeatures(t, Extract(state), map[string]float64{
		"session_duration_sec": 120,
		"event_count":          7,
		"events_per_minute":    3.5,
		"page_views":           1,
		"products_viewed":      3,
		"unique_products":      2,
		"product_repetition":   1.0 / 3.0,
		"click_count":          1,
		"search_count":         1,
		"searches_per_minute":  0.5,
		"session_stage":        1,
	})
}

func TestCartAndCheckoutFeatures(t *testing.T) {
	state := stateFrom(
		simple(events.SessionStart, 0),
		cartEvent(events.AddToCart, 10, 1, 1000),
		cartEvent(events.AddToCart, 20, 2, 2500),
		cartEvent(events.RemoveFromCart, 30, 1, 1500),
		cartEvent(events.CartUpdate, 40, 2, 3000),
		cartEvent(events.CheckoutStart, 60, 2, 3000),
		simple(events.CheckoutExit, 150),
	)

	assertFeatures(t, Extract(state), map[string]float64{
		"cart_items":            2,
		"cart_value":            3000,
		"cart_additions":        2,
		"cart_removals":         1,
		"cart_changes":          4,
		"cart_instability":      1.5,
		"checkout_started":      1,
		"checkout_duration_sec": 90,
		"checkout_exits":        1,
		"session_stage":         3,
	})
}

func TestTemporalFeaturesUseIdleEvents(t *testing.T) {
	state := stateFrom(
		simple(events.SessionStart, 0),
		productView("101", 10),
		cartEvent(events.AddToCart, 20, 1, 1999),
		simple(events.Idle, 80),
	)

	assertFeatures(t, Extract(state), map[string]float64{
		"idle_count":                   1,
		"time_since_last_activity_sec": 60,
		"time_since_product_view_sec":  70,
		"time_since_cart_change_sec":   60,
		"session_stage":                2,
	})
}

func BenchmarkExtract(b *testing.B) {
	state := stateFrom(
		simple(events.SessionStart, 0),
		productView("101", 30),
		productView("102", 60),
		cartEvent(events.AddToCart, 90, 1, 1999),
		simple(events.Idle, 150),
	)
	for b.Loop() {
		Extract(state)
	}
}

func TestVectorFollowsRequestedOrder(t *testing.T) {
	values := map[string]float64{"cart_items": 2, "idle_count": 1, "session_stage": 3}

	vector, err := Vector(values, []string{"session_stage", "cart_items", "idle_count"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(vector, []float32{3, 2, 1}) {
		t.Fatalf("unexpected vector %v", vector)
	}

	if _, err := Vector(values, []string{"not_a_feature"}); err == nil {
		t.Fatal("expected an error for an unknown feature name")
	}
}

func TestFeatureNamesMatchSharedContract(t *testing.T) {
	data, err := os.ReadFile("../../../../schemas/features.json")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Features []string `json:"features"`
	}
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}

	var extracted []string
	for name := range Extract(sessions.NewState("sess_1", "anon_1")) {
		extracted = append(extracted, name)
	}

	if !slices.Equal(slices.Sorted(slices.Values(contract.Features)), slices.Sorted(slices.Values(extracted))) {
		t.Fatalf("feature names differ from schemas/features.json\ncontract: %v\nextracted: %v", contract.Features, extracted)
	}
}
