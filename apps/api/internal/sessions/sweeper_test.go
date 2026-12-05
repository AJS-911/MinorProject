package sessions

import (
	"testing"
	"time"
)

func TestAbandonedPayloadSharesTheEmailOnlyWithConsent(t *testing.T) {
	ended := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	plain := abandonedPayload(ClosedSession{SessionID: "sess_1", SiteID: "demo", CartValue: 2499, EndedAt: ended})
	if _, saved := plain["saved_cart"]; saved || plain["cart_value"] != 2499 || plain["abandoned_at"] != ended {
		t.Fatalf("a session without a saved cart: got %v", plain)
	}

	withCart := abandonedPayload(ClosedSession{SessionID: "sess_2", CartValue: 599, SavedCartToken: "cart_abc"})
	savedCart := withCart["saved_cart"].(map[string]any)
	if savedCart["restore_path"] != "/cart/restore/cart_abc" || savedCart["email"] != nil {
		t.Fatalf("a saved cart without consent must not carry an email, got %v", savedCart)
	}

	consented := abandonedPayload(ClosedSession{SessionID: "sess_3", CartValue: 599, SavedCartToken: "cart_def", SavedCartEmail: "shopper@example.com"})
	if consented["saved_cart"].(map[string]any)["email"] != "shopper@example.com" {
		t.Fatalf("a consented email should be shared, got %v", consented)
	}
}
