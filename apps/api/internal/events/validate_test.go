package events

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func validPageView(now time.Time) Event {
	return Event{
		EventID:   "evt_aaaaaaaa-0001",
		SessionID: "sess_1",
		EventType: PageView,
		Timestamp: now,
		Page:      "/",
	}
}

func hasProblem(problems []string, text string) bool {
	for _, problem := range problems {
		if strings.Contains(problem, text) {
			return true
		}
	}
	return false
}

func TestValidateBatchAcceptsValidEvents(t *testing.T) {
	now := time.Now()
	batch := Batch{Events: []Event{
		{EventID: "evt_aaaaaaaa-0001", SessionID: "sess_1", EventType: SessionStart, Timestamp: now},
		{EventID: "evt_aaaaaaaa-0002", SessionID: "sess_1", EventType: PageView, Timestamp: now, Page: "/"},
		{
			EventID: "evt_aaaaaaaa-0003", SessionID: "sess_1", EventType: AddToCart, Timestamp: now,
			Page: "/product/101", ProductID: "101",
			Metadata: map[string]any{"quantity": 1.0, "cart_items": 1.0, "cart_value": 1999.0},
		},
		{
			EventID: "evt_aaaaaaaa-0004", SessionID: "sess_1", EventType: Purchase, Timestamp: now,
			Metadata: map[string]any{"cart_items": 1.0, "cart_value": 1999.0, "payment_method": "upi"},
		},
		{
			EventID: "evt_aaaaaaaa-0005", SessionID: "sess_1", EventType: InterventionShown, Timestamp: now,
			Metadata: map[string]any{"intervention_id": "int_0123456789abcdef01234567", "intervention_type": InterventionReminder},
		},
	}}

	if problems := ValidateBatch(batch, "sess_1", now); len(problems) != 0 {
		t.Fatalf("expected no problems, got %v", problems)
	}
}

func TestValidateBatchRejectsInvalidEvents(t *testing.T) {
	now := time.Now()
	tooManyKeys := map[string]any{}
	for i := 0; i < 11; i++ {
		tooManyKeys[fmt.Sprintf("key%d", i)] = 1.0
	}

	tests := []struct {
		name   string
		change func(event *Event)
		want   string
	}{
		{"bad event id", func(e *Event) { e.EventID = "123" }, "event_id is invalid"},
		{"other session", func(e *Event) { e.SessionID = "sess_2" }, "session_id does not match"},
		{"unknown type", func(e *Event) { e.EventType = "HACKED" }, "event_type is not supported"},
		{"future timestamp", func(e *Event) { e.Timestamp = now.Add(10 * time.Minute) }, "timestamp"},
		{"old timestamp", func(e *Event) { e.Timestamp = now.Add(-25 * time.Hour) }, "timestamp"},
		{"page without slash", func(e *Event) { e.Page = "home" }, "page must start with /"},
		{"bad product id", func(e *Event) { e.ProductID = "10 1" }, "product_id is invalid"},
		{"missing page", func(e *Event) { e.Page = "" }, "page is required"},
		{"too many metadata keys", func(e *Event) { e.Metadata = tooManyKeys }, "at most 10 keys"},
		{"nested metadata", func(e *Event) { e.Metadata = map[string]any{"x": map[string]any{}} }, "string, number or boolean"},
		{"cart value not whole", func(e *Event) { e.Metadata = map[string]any{"cart_value": 1.5} }, "whole number"},
		{"negative quantity", func(e *Event) { e.Metadata = map[string]any{"quantity": -1.0} }, "whole number"},
		{"long text", func(e *Event) { e.Metadata = map[string]any{"note": strings.Repeat("a", 101)} }, "at most 100 characters"},
		{"bad payment method", func(e *Event) { e.Metadata = map[string]any{"payment_method": "cash"} }, "payment_method"},
		{"empty query", func(e *Event) { e.Metadata = map[string]any{"query": ""} }, "metadata.query"},
		{"bad intervention id", func(e *Event) { e.Metadata = map[string]any{"intervention_id": "int_xyz"} }, "intervention_id is invalid"},
		{"unknown intervention type", func(e *Event) { e.Metadata = map[string]any{"intervention_type": "DISCOUNT"} }, "intervention_type is not supported"},
		{"intervention event without metadata", func(e *Event) { e.EventType = InterventionShown }, "metadata.intervention_id is required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event := validPageView(now)
			tt.change(&event)

			problems := ValidateBatch(Batch{Events: []Event{event}}, "sess_1", now)
			if !hasProblem(problems, tt.want) {
				t.Fatalf("expected a problem containing %q, got %v", tt.want, problems)
			}
		})
	}
}

func TestValidateBatchRequiresTypeSpecificFields(t *testing.T) {
	now := time.Now()
	event := Event{EventID: "evt_aaaaaaaa-0001", SessionID: "sess_1", EventType: AddToCart, Timestamp: now}

	problems := ValidateBatch(Batch{Events: []Event{event}}, "sess_1", now)

	for _, want := range []string{"product_id is required", "metadata.quantity is required", "metadata.cart_value is required"} {
		if !hasProblem(problems, want) {
			t.Errorf("expected %q in %v", want, problems)
		}
	}
}

func TestValidateBatchChecksSizeAndDuplicates(t *testing.T) {
	now := time.Now()

	if problems := ValidateBatch(Batch{}, "sess_1", now); !hasProblem(problems, "between 1 and 50") {
		t.Errorf("empty batch should be rejected, got %v", problems)
	}

	large := Batch{}
	for i := 0; i < MaxBatchSize+1; i++ {
		event := validPageView(now)
		event.EventID = fmt.Sprintf("evt_aaaaaaaa-%04d", i)
		large.Events = append(large.Events, event)
	}
	if problems := ValidateBatch(large, "sess_1", now); !hasProblem(problems, "between 1 and 50") {
		t.Errorf("batch with 51 events should be rejected, got %v", problems)
	}

	duplicate := Batch{Events: []Event{validPageView(now), validPageView(now)}}
	if problems := ValidateBatch(duplicate, "sess_1", now); !hasProblem(problems, "appears twice") {
		t.Errorf("duplicate ids should be rejected, got %v", problems)
	}
}
