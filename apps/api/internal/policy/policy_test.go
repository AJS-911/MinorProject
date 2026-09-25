package policy

import (
	"testing"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/sessions"
)

func testConfig() Config {
	return Config{
		LowThreshold:          0.40,
		MediumThreshold:       0.65,
		HighThreshold:         0.80,
		Cooldown:              60 * time.Second,
		MaxPerSession:         2,
		MinEvents:             5,
		FreeShippingThreshold: 999,
	}
}

func at(seconds int) time.Time {
	return time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC).Add(time.Duration(seconds) * time.Second)
}

func activeState() *sessions.State {
	state := sessions.NewState("sess_1", "anon_1")
	state.EventCount = 8
	state.StartedAt = at(0)
	state.LastEventAt = at(300)
	return state
}

func withCart(state *sessions.State, items, value int) *sessions.State {
	state.CartItems = items
	state.CartValue = value
	return state
}

func withViewed(state *sessions.State, productIDs ...string) *sessions.State {
	state.ViewedProductIDs = productIDs
	return state
}

func risk(score float64) inference.Prediction {
	return inference.Prediction{Score: score, ModelVersion: "test-model"}
}

func TestDecideGates(t *testing.T) {
	tests := []struct {
		name   string
		state  func() *sessions.State
		reason string
	}{
		{"closed session", func() *sessions.State {
			state := withCart(activeState(), 1, 500)
			state.Status = sessions.StatusConverted
			return state
		}, "session closed"},
		{"not enough evidence", func() *sessions.State {
			state := withCart(activeState(), 1, 500)
			state.EventCount = 3
			return state
		}, "not enough evidence"},
		{"budget used", func() *sessions.State {
			state := withCart(activeState(), 1, 500)
			state.InterventionCount = 2
			return state
		}, "budget used"},
		{"cooldown", func() *sessions.State {
			state := withCart(activeState(), 1, 500)
			state.InterventionCount = 1
			state.LastInterventionAt = at(270)
			return state
		}, "cooldown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := Decide(tt.state(), risk(0.9), testConfig())
			if decision.Intervene || decision.Reason != tt.reason {
				t.Fatalf("expected no action because of %q, got %+v", tt.reason, decision)
			}
		})
	}
}

func TestCooldownEndsAfterConfiguredTime(t *testing.T) {
	state := withCart(activeState(), 1, 500)
	state.InterventionCount = 1
	state.LastInterventionAt = at(240)

	if decision := Decide(state, risk(0.5), testConfig()); !decision.Intervene {
		t.Fatalf("an intervention should be allowed exactly one cooldown later, got %+v", decision)
	}
}

func TestRiskBandBoundaries(t *testing.T) {
	tests := map[float64]string{
		0.3999: "",
		0.40:   PriorityLow,
		0.6499: PriorityLow,
		0.65:   PriorityMedium,
		0.7999: PriorityMedium,
		0.80:   PriorityHigh,
		0.99:   PriorityHigh,
	}
	for score, want := range tests {
		if got := riskBand(score, testConfig()); got != want {
			t.Errorf("score %v: got %q, want %q", score, got, want)
		}
	}
}

func TestDecideChoosesActionableIntervention(t *testing.T) {
	inCheckout := func() *sessions.State {
		state := withCart(activeState(), 2, 3000)
		state.CheckoutStartedAt = at(200)
		return state
	}

	tests := []struct {
		name         string
		state        *sessions.State
		prediction   inference.Prediction
		wantType     string
		wantPriority string
	}{
		{"low risk with a small cart", withCart(activeState(), 1, 499), risk(0.45), events.InterventionReminder, PriorityLow},
		{"low risk with free shipping", withCart(activeState(), 2, 1500), risk(0.45), events.InterventionShippingInfo, PriorityLow},
		{"medium risk while comparing", withViewed(activeState(), "101", "102"), risk(0.70), events.InterventionAssistance, PriorityMedium},
		{"medium risk after one product", withViewed(activeState(), "101"), risk(0.70), events.InterventionRecommendation, PriorityMedium},
		{"high risk in checkout", inCheckout(), risk(0.90), events.InterventionAssistance, PriorityHigh},
		{"high risk with a cart", withCart(activeState(), 1, 700), risk(0.90), events.InterventionReminder, PriorityHigh},
		{
			"fallback model stays conservative",
			withCart(activeState(), 1, 700),
			inference.Prediction{Score: 0.90, ModelVersion: inference.FallbackVersion, UsedFallback: true},
			events.InterventionReminder, PriorityLow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := Decide(tt.state, tt.prediction, testConfig())
			if !decision.Intervene || decision.Type != tt.wantType || decision.Priority != tt.wantPriority {
				t.Fatalf("want %s/%s, got %+v", tt.wantType, tt.wantPriority, decision)
			}
		})
	}
}

func TestDecideSkipsLowRiskAndNothingActionable(t *testing.T) {
	if decision := Decide(withCart(activeState(), 1, 500), risk(0.2), testConfig()); decision.Intervene || decision.Reason != "low risk" {
		t.Fatalf("expected low risk, got %+v", decision)
	}
	if decision := Decide(activeState(), risk(0.5), testConfig()); decision.Intervene || decision.Reason != "nothing actionable" {
		t.Fatalf("an empty cart at low risk has nothing to act on, got %+v", decision)
	}
}

func TestDecideRespectsDismissedTypes(t *testing.T) {
	state := withCart(activeState(), 2, 1500)
	state.DismissedTypes = []string{events.InterventionShippingInfo}
	if decision := Decide(state, risk(0.45), testConfig()); decision.Type != events.InterventionReminder {
		t.Fatalf("expected the next option after a dismissed type, got %+v", decision)
	}

	state.DismissedTypes = []string{events.InterventionShippingInfo, events.InterventionReminder}
	if decision := Decide(state, risk(0.45), testConfig()); decision.Intervene {
		t.Fatalf("all options were dismissed, got %+v", decision)
	}
}

func TestHoldoutDoesNotChangeDecision(t *testing.T) {
	treated := withCart(activeState(), 1, 700)
	holdout := withCart(activeState(), 1, 700)
	holdout.IsHoldout = true

	if Decide(treated, risk(0.9), testConfig()) != Decide(holdout, risk(0.9), testConfig()) {
		t.Fatal("holdout sessions must get the same decision as treated sessions")
	}
}

func TestBuildMessage(t *testing.T) {
	compare := BuildMessage(Decision{Type: events.InterventionAssistance}, withViewed(activeState(), "101", "102", "103", "104"))
	if compare.CTAURL != "/compare?ids=102,103,104" {
		t.Errorf("compare link: got %s", compare.CTAURL)
	}

	recommend := BuildMessage(Decision{Type: events.InterventionRecommendation}, withViewed(activeState(), "101", "108"))
	if recommend.CTAURL != "/product/108#related" {
		t.Errorf("recommendation link: got %s", recommend.CTAURL)
	}

	checkoutState := withCart(activeState(), 2, 123456)
	checkoutState.CheckoutStartedAt = at(100)
	checkout := BuildMessage(Decision{Type: events.InterventionAssistance}, checkoutState)
	if checkout.CTAURL != "/checkout" || checkout.Message != "Your cart total is ₹1,23,456. Review your items and place the order in one step." {
		t.Errorf("checkout assistance: got %+v", checkout)
	}
}

func BenchmarkDecide(b *testing.B) {
	state := withViewed(withCart(activeState(), 2, 1500), "101", "102")
	config := testConfig()
	for b.Loop() {
		Decide(state, risk(0.7), config)
	}
}

func TestFormatRupees(t *testing.T) {
	tests := map[int]string{0: "₹0", 999: "₹999", 3499: "₹3,499", 54999: "₹54,999", 123456: "₹1,23,456", 12345678: "₹1,23,45,678"}
	for amount, want := range tests {
		if got := formatRupees(amount); got != want {
			t.Errorf("%d: got %s, want %s", amount, got, want)
		}
	}
}
