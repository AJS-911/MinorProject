package policy

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/sites"
)

func testConfig() Config {
	return Config{
		LowThreshold:    0.40,
		MediumThreshold: 0.65,
		HighThreshold:   0.80,
		Cooldown:        60 * time.Second,
		MaxPerSession:   2,
		MinEvents:       5,
	}
}

func at(seconds int) time.Time {
	return time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC).Add(time.Duration(seconds) * time.Second)
}

func activeState() *sessions.State {
	state := sessions.NewState("sess_1", "anon_1")
	state.SiteID = sites.DemoSiteID
	state.EventCount = 8
	state.StartedAt = at(0)
	state.LastEventAt = at(300)
	return state
}

func withCart(state *sessions.State, items, value int, productIDs ...string) *sessions.State {
	state.CartItems = items
	state.CartValue = value
	state.CartProductIDs = productIDs
	return state
}

func withViewed(state *sessions.State, productIDs ...string) *sessions.State {
	state.ViewedProductIDs = productIDs
	return state
}

func inCheckoutState() *sessions.State {
	state := withCart(activeState(), 2, 3000)
	state.CheckoutStartedAt = at(200)
	return state
}

func risk(score float64) inference.Prediction {
	return inference.Prediction{Score: score, ModelVersion: "test-model"}
}

func input(state *sessions.State, prediction inference.Prediction) Input {
	return Input{
		State:      state,
		Prediction: prediction,
		Settings:   sites.DemoSettings(3000),
		Facts:      Facts{FreeShippingThreshold: 999},
	}
}

func seeded() *rand.Rand {
	return rand.New(rand.NewPCG(1, 2))
}

func decide(in Input) Decision {
	return Decide(in, testConfig(), seeded())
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
			decision := decide(input(tt.state(), risk(0.9)))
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

	if decision := decide(input(state, risk(0.5))); !decision.Intervene {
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

func TestRulesPickTheStrongestEligibleAction(t *testing.T) {
	addOns := func(in Input) Input {
		in.Facts.AddOns = []ProductCard{{ProductID: "120", Name: "Electric Kettle 1.5L", Price: 1199, Stock: 30}}
		return in
	}
	trust := func(in Input) Input {
		in.Facts.StoreTrust = "Cash on delivery and free returns."
		return in
	}
	couponReady := func(in Input) Input {
		in.Facts.CouponReady = true
		return in
	}
	plain := func(in Input) Input { return in }

	tests := []struct {
		name         string
		state        *sessions.State
		prediction   inference.Prediction
		adjust       func(Input) Input
		wantType     string
		wantPriority string
	}{
		{"low risk with a small cart", withCart(activeState(), 1, 499), risk(0.45), plain, events.InterventionReminder, PriorityLow},
		{"low risk below free shipping", withCart(activeState(), 1, 599), risk(0.45), addOns, events.InterventionFreeShipping, PriorityLow},
		{"low risk with free shipping", withCart(activeState(), 2, 1500), risk(0.45), plain, events.InterventionShippingInfo, PriorityLow},
		{"medium risk while comparing", withViewed(activeState(), "101", "102"), risk(0.70), plain, events.InterventionAssistance, PriorityMedium},
		{"medium risk after one product", withViewed(activeState(), "101"), risk(0.70), plain, events.InterventionRecommendation, PriorityMedium},
		{"medium risk with a cart", withCart(activeState(), 1, 1500), risk(0.70), trust, events.InterventionTrust, PriorityMedium},
		{"high risk in checkout", inCheckoutState(), risk(0.90), plain, events.InterventionHelpChat, PriorityHigh},
		{"high risk with a cart", withCart(activeState(), 1, 700), risk(0.90), plain, events.InterventionSaveCart, PriorityHigh},
		{"high risk with a coupon ready", withCart(activeState(), 1, 1700), risk(0.90), couponReady, events.InterventionCoupon, PriorityHigh},
		{
			"fallback model stays conservative",
			withCart(activeState(), 1, 700),
			inference.Prediction{Score: 0.90, ModelVersion: inference.FallbackVersion, UsedFallback: true},
			plain, events.InterventionReminder, PriorityLow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := decide(tt.adjust(input(tt.state, tt.prediction)))
			if !decision.Intervene || decision.Type != tt.wantType || decision.Priority != tt.wantPriority {
				t.Fatalf("want %s/%s, got %+v", tt.wantType, tt.wantPriority, decision)
			}
			if decision.Propensity != 1 || decision.Selection != sites.SelectionRules || decision.Eligible[0] != tt.wantType {
				t.Fatalf("rules must pick the first eligible action with propensity 1, got %+v", decision)
			}
		})
	}
}

func TestCatalogListsEveryInterventionTypeOnce(t *testing.T) {
	catalog := Catalog()
	if len(catalog) != len(events.InterventionTypes) {
		t.Fatalf("catalog has %d actions, want %d", len(catalog), len(events.InterventionTypes))
	}
	for i, entry := range catalog {
		if entry.Type != events.InterventionTypes[i] || bandRank[entry.MinimumPriority] == 0 {
			t.Errorf("catalog entry %d is %+v, want type %s with a valid band", i, entry, events.InterventionTypes[i])
		}
	}
}

func TestExitIntentRaisesPriority(t *testing.T) {
	cartState := withCart(activeState(), 1, 700)
	in := input(cartState, risk(0.10))
	in.Trigger = events.ExitIntent
	if decision := decide(in); !decision.Intervene || decision.Priority != PriorityHigh || decision.Reason != "exit intent" {
		t.Fatalf("exit intent with a cart should be high priority, got %+v", decision)
	}

	in = input(withViewed(activeState(), "101"), risk(0.10))
	in.Trigger = events.ExitIntent
	if decision := decide(in); decision.Priority != PriorityMedium {
		t.Fatalf("exit intent while browsing should be medium priority, got %+v", decision)
	}

	in = input(activeState(), risk(0.10))
	in.Trigger = events.ExitIntent
	if decision := decide(in); decision.Intervene || decision.Reason != "low risk" {
		t.Fatalf("exit intent with nothing to save should not intervene, got %+v", decision)
	}
}

func TestEligibleSkipsDismissedRepeatedAndDisabledActions(t *testing.T) {
	state := withViewed(withCart(activeState(), 2, 1500), "101")
	in := input(state, risk(0.45))
	before := Eligible(in, PriorityLow)
	for _, want := range []string{events.InterventionShippingInfo, events.InterventionRecommendation, events.InterventionReminder} {
		if !slices.Contains(before, want) {
			t.Fatalf("%s should be eligible, got %v", want, before)
		}
	}

	state.DismissedTypes = []string{events.InterventionShippingInfo}
	state.InterventionTypes = []string{events.InterventionRecommendation}
	in.Settings.Actions[events.InterventionReminder] = false
	after := Eligible(in, PriorityLow)
	for _, gone := range []string{events.InterventionShippingInfo, events.InterventionRecommendation, events.InterventionReminder} {
		if slices.Contains(after, gone) {
			t.Fatalf("%s should not be eligible, got %v", gone, after)
		}
	}
}

func TestDecideSkipsLowRiskAndNothingActionable(t *testing.T) {
	if decision := decide(input(withCart(activeState(), 1, 500), risk(0.2))); decision.Intervene || decision.Reason != "low risk" {
		t.Fatalf("expected low risk, got %+v", decision)
	}
	if decision := decide(input(activeState(), risk(0.5))); decision.Intervene || decision.Reason != "nothing actionable" {
		t.Fatalf("an empty cart at low risk has nothing to act on, got %+v", decision)
	}
}

func TestHoldoutDoesNotChangeDecision(t *testing.T) {
	treated := withCart(activeState(), 1, 700)
	holdout := withCart(activeState(), 1, 700)
	holdout.IsHoldout = true

	first, second := decide(input(treated, risk(0.9))), decide(input(holdout, risk(0.9)))
	if first.Type != second.Type || first.Priority != second.Priority || !slices.Equal(first.Eligible, second.Eligible) {
		t.Fatal("holdout sessions must get the same decision as treated sessions")
	}
}

func TestRandomSelectionLogsUniformPropensity(t *testing.T) {
	in := input(withViewed(withCart(activeState(), 2, 1500), "101"), risk(0.45))
	in.Settings.Selection = sites.SelectionRandom
	rng := seeded()

	chosen := map[string]bool{}
	for range 300 {
		decision := Decide(in, testConfig(), rng)
		if decision.Propensity != 1/float64(len(decision.Eligible)) {
			t.Fatalf("random selection must log 1/k, got %v for %d actions", decision.Propensity, len(decision.Eligible))
		}
		chosen[decision.Type] = true
	}
	if len(chosen) != len(Eligible(in, PriorityLow)) {
		t.Fatalf("random selection should try every eligible action, tried %v", chosen)
	}
}

func evidence(decisions, converted int) Evidence {
	return Evidence{Decisions: decisions, Size: float64(decisions), Purchases: float64(converted), Squares: float64(converted)}
}

func weighted(decisions int, weight, weightSquares, purchases float64) Evidence {
	return Sums{Decisions: decisions, Weight: weight, WeightSquares: weightSquares, Purchases: purchases, Squares: purchases}.Evidence()
}

func TestLearningWithoutEvidenceFollowsTheRules(t *testing.T) {
	in := input(inCheckoutState(), risk(0.90))
	in.Settings.Selection = sites.SelectionBandit
	rules := Eligible(in, PriorityHigh)[0]
	rng := seeded()

	followed := 0
	for range 400 {
		decision := Decide(in, testConfig(), rng)
		uniform := 1 / float64(len(decision.Eligible))
		want := explorationRate * uniform
		if decision.Type == rules {
			followed++
			want += 1 - explorationRate
		}
		if math.Abs(decision.Propensity-want) > 1e-9 {
			t.Fatalf("%s was logged with p=%v, want %v", decision.Type, decision.Propensity, want)
		}
	}
	if followed < 370 || followed == 400 {
		t.Fatalf("without evidence learning should follow the rules about 95%% of the time, followed %d of 400", followed)
	}
}

func TestLearningSwitchesOnlyWhenAnotherActionIsClearlyBetter(t *testing.T) {
	in := input(withCart(activeState(), 1, 1700), risk(0.90))
	in.Facts.CouponReady = true
	in.Settings.Selection = sites.SelectionBandit
	segment := "cart/direct"
	if rules := Eligible(in, PriorityHigh)[0]; rules != events.InterventionCoupon {
		t.Fatalf("the rules should pick the coupon here, got %s", rules)
	}
	in.Comparisons = Comparisons{
		{Segment: segment, Rules: events.InterventionCoupon, Alternative: events.InterventionShippingInfo}: {
			Rules: evidence(300, 60), Alternative: evidence(300, 120),
		},
		{Segment: segment, Rules: events.InterventionCoupon, Alternative: events.InterventionReminder}: {
			Rules: evidence(10, 3), Alternative: evidence(10, 6),
		},
	}
	rng := seeded()

	switched := 0
	for range 200 {
		decision := Decide(in, testConfig(), rng)
		if decision.Segment != segment {
			t.Fatalf("unexpected segment %s", decision.Segment)
		}
		if decision.Type == events.InterventionShippingInfo {
			switched++
			if want := 1 - explorationRate + explorationRate/float64(len(decision.Eligible)); math.Abs(decision.Propensity-want) > 1e-9 {
				t.Fatalf("the preferred action should be logged with p=%v, got %v", want, decision.Propensity)
			}
		}
	}
	if switched < 185 {
		t.Fatalf("a clearly better action should replace the rules' choice, chosen %d of 200 times", switched)
	}
	if preferred := in.Comparisons.Preferred(segment, Eligible(in, PriorityHigh)); preferred != events.InterventionShippingInfo {
		t.Fatalf("ten decisions are not enough to prefer the reminder, preferred %s", preferred)
	}
}

func TestMoreAlternativesNeedMoreCertainty(t *testing.T) {
	segment, rules, better := "cart/direct", events.InterventionCoupon, events.InterventionReminder
	comparisons := Comparisons{{Segment: segment, Rules: rules, Alternative: better}: {Rules: evidence(200, 60), Alternative: evidence(200, 80)}}
	if chance := comparisons[Pair{Segment: segment, Rules: rules, Alternative: better}].Chance(); math.Abs(chance-0.9803583213171109) > 1e-9 {
		t.Fatalf("the chance should match the offline replay (ml/evaluation/policy_replay.py), got %v", chance)
	}

	if got := comparisons.Preferred(segment, []string{rules, better}); got != better {
		t.Fatalf("against one alternative 95%% is enough, preferred %s", got)
	}
	many := []string{rules, better, events.InterventionSaveCart, events.InterventionTrust, events.InterventionShippingInfo, events.InterventionNone}
	if got := comparisons.Preferred(segment, many); got != rules {
		t.Fatalf("five alternatives need 99%%, preferred %s", got)
	}
}

func TestFewHeavilyWeightedDecisionsCountAsFewDecisions(t *testing.T) {
	even := Comparison{Rules: evidence(400, 120), Alternative: weighted(100, 100, 100, 40)}
	uneven := Comparison{Rules: evidence(400, 120), Alternative: weighted(100, 100, 1000, 40)}

	if even.Chance() < 0.95 {
		t.Fatalf("100 evenly weighted decisions should show the difference, got %v", even.Chance())
	}
	if uneven.Chance() >= even.Chance()-0.1 {
		t.Fatalf("decisions with uneven weights count as fewer decisions, got %v against %v", uneven.Chance(), even.Chance())
	}
	if equal := (Comparison{Rules: evidence(100, 30), Alternative: evidence(100, 30)}).Chance(); math.Abs(equal-0.5) > 1e-9 {
		t.Fatalf("equal evidence should give an even chance, got %v", equal)
	}
	if none := (Comparison{}).Chance(); math.Abs(none-0.5) > 1e-9 {
		t.Fatalf("no evidence should give an even chance, got %v", none)
	}
}

func TestARandomTestIsNotDrownedOutByRareTries(t *testing.T) {
	randomTest := weighted(300, 2400, 19200, 960)
	rareTries := weighted(10, 1600, 256000, 160)
	pooled := randomTest.Plus(rareTries)
	if pooled.Decisions != 310 || math.Abs(pooled.Size-310) > 1e-9 || math.Abs(pooled.Rate()-121.0/310) > 1e-9 {
		t.Fatalf("300 decisions at 40%% and 10 at 10%% should pool to 310 at 39%%, got %+v (rate %v)", pooled, pooled.Rate())
	}
	if empty := (Sums{}).Evidence(); empty.Size != 0 || empty.Rate() != 0 {
		t.Fatalf("no decisions should be no evidence, got %+v", empty)
	}
}

func TestAlternativesStartAsGoodAsTheRulesChoice(t *testing.T) {
	rarelySold := evidence(1000, 20)
	if chance := (Comparison{Rules: rarelySold}).Chance(); chance != 0.5 {
		t.Fatalf("an action without decisions should have an even chance, got %v", chance)
	}
	if chance := (Comparison{Rules: rarelySold, Alternative: evidence(1, 1)}).Chance(); chance >= 0.95 {
		t.Fatalf("one lucky purchase is not clear evidence, got %v", chance)
	}
	if chance := (Comparison{Rules: rarelySold, Alternative: evidence(400, 40)}).Chance(); chance < 0.999 {
		t.Fatalf("400 decisions at 10%% against 2%% are clear evidence, got %v", chance)
	}
	if chance := (Comparison{Rules: evidence(200, 0), Alternative: evidence(30, 0)}).Chance(); chance != 0.5 {
		t.Fatalf("no purchases on either side should give an even chance, got %v", chance)
	}
}

func TestPurchasesCountAgainstWhatWasExpected(t *testing.T) {
	asExpected := Comparison{
		Rules:       Evidence{Decisions: 300, Size: 300, Purchases: 60, Expected: 60, Squares: 48},
		Alternative: Evidence{Decisions: 300, Size: 300, Purchases: 90, Expected: 90, Squares: 63},
	}
	if raw := (Comparison{Rules: evidence(300, 60), Alternative: evidence(300, 90)}).Chance(); raw < 0.99 {
		t.Fatalf("without expectations 30%% against 20%% looks clear, got %v", raw)
	}
	if chance := asExpected.Chance(); math.Abs(chance-0.5) > 1e-9 || asExpected.Gain() != 0 {
		t.Fatalf("shoppers who bought just as expected show no difference, got %v", chance)
	}

	unexplained := Comparison{Rules: evidence(200, 60), Alternative: evidence(200, 75)}
	explained := Comparison{
		Rules:       Evidence{Decisions: 200, Size: 200, Purchases: 60, Expected: 60, Squares: 20},
		Alternative: Evidence{Decisions: 200, Size: 200, Purchases: 75, Expected: 60, Squares: 22},
	}
	if chance := explained.Chance(); math.Abs(chance-0.9890938621346113) > 1e-9 {
		t.Fatalf("the chance should match the offline replay (ml/evaluation/policy_replay.py), got %v", chance)
	}
	if unexplained.Chance() >= 0.95 || explained.Chance() < 0.95 {
		t.Fatalf("15 extra purchases should become clear once expectations explain the noise, got %v and %v",
			unexplained.Chance(), explained.Chance())
	}
	if math.Abs(explained.Gain()-unexplained.Gain()) > 1e-9 {
		t.Fatalf("both should estimate the same gain, got %v and %v", explained.Gain(), unexplained.Gain())
	}
}

func TestSituationsShowTheEvidenceBehindEachChoice(t *testing.T) {
	comparisons := Comparisons{
		{Segment: "cart/direct", Rules: events.InterventionCoupon, Alternative: events.InterventionShippingInfo}: {
			Rules: evidence(300, 60), Alternative: evidence(300, 120), RulesChoice: true,
		},
		{Segment: "cart/direct", Rules: events.InterventionShippingInfo, Alternative: events.InterventionCoupon}: {
			Rules: evidence(300, 120), Alternative: evidence(300, 60),
		},
		{Segment: "cart/direct", Rules: events.InterventionCoupon, Alternative: events.InterventionNone}: {
			Rules: evidence(310, 62), Alternative: evidence(20, 4), RulesChoice: true,
		},
		{Segment: "browse/comparing", Rules: events.InterventionAssistance, Alternative: events.InterventionNone}: {
			Rules: evidence(50, 10), Alternative: evidence(5, 1), RulesChoice: true,
		},
	}

	situations := comparisons.Situations()
	if len(situations) != 2 || situations[0].Segment != "browse/comparing" || situations[1].Segment != "cart/direct" {
		t.Fatalf("expected two situations in order, got %+v", situations)
	}
	if situations[0].Preferred != events.InterventionAssistance {
		t.Fatalf("without clear evidence the rules' choice stays, got %s", situations[0].Preferred)
	}
	cart := situations[1]
	if cart.Rules != events.InterventionCoupon || cart.Preferred != events.InterventionShippingInfo || len(cart.Alternatives) != 2 {
		t.Fatalf("unexpected cart situation %+v", cart)
	}
	nothing, shipping := cart.Alternatives[0], cart.Alternatives[1]
	if nothing.Type != events.InterventionNone || nothing.Decisions != 20 || nothing.RulesDecisions != 310 || nothing.Rate != 0.2 {
		t.Fatalf("unexpected evidence for showing nothing %+v", nothing)
	}
	if shipping.Rate != 0.4 || shipping.RulesRate != 0.2 || shipping.Chance < 0.99 || math.Abs(shipping.Gain-0.2) > 0.01 {
		t.Fatalf("unexpected evidence for shipping information %+v", shipping)
	}
	if empty := (Comparisons(nil)).Situations(); empty == nil || len(empty) != 0 {
		t.Fatalf("no comparisons should give an empty list, got %#v", empty)
	}
}

func TestShowNothingIsAnOptionOnlyWhileLearning(t *testing.T) {
	in := input(withCart(activeState(), 1, 700), risk(0.90))
	if slices.Contains(Eligible(in, PriorityHigh), events.InterventionNone) {
		t.Fatal("fixed rules always show their first action")
	}

	for _, selection := range []string{sites.SelectionRandom, sites.SelectionBandit} {
		in.Settings.Selection = selection
		eligible := Eligible(in, PriorityHigh)
		if eligible[len(eligible)-1] != events.InterventionNone {
			t.Fatalf("%s selection should be able to show nothing, got %v", selection, eligible)
		}
		in.State.InterventionTypes = []string{events.InterventionNone}
		if again := Eligible(in, PriorityHigh); !slices.Contains(again, events.InterventionNone) {
			t.Fatalf("showing nothing can be chosen again later in the session, got %v", again)
		}
		in.State.InterventionTypes = []string{}
	}

	in.Settings.Actions[events.InterventionNone] = false
	if slices.Contains(Eligible(in, PriorityHigh), events.InterventionNone) {
		t.Fatal("a site can switch showing nothing off")
	}
	in.Settings.Actions[events.InterventionNone] = true
	if eligible := Eligible(input(activeState(), risk(0.5)), PriorityLow); len(eligible) != 0 {
		t.Fatalf("showing nothing is only offered next to a real action, got %v", eligible)
	}
}

func TestBuildMessage(t *testing.T) {
	compare, _ := BuildMessage(events.InterventionAssistance, input(withViewed(activeState(), "101", "102", "103", "104"), risk(0.7)), nil)
	if compare.CTAURL != "/compare?ids=102,103,104" {
		t.Errorf("compare link: got %s", compare.CTAURL)
	}

	recommend, _ := BuildMessage(events.InterventionRecommendation, input(withViewed(activeState(), "101", "108"), risk(0.5)), nil)
	if recommend.CTAURL != "/product/108#related" {
		t.Errorf("recommendation link: got %s", recommend.CTAURL)
	}

	checkoutState := withCart(activeState(), 2, 123456)
	checkoutState.CheckoutStartedAt = at(100)
	checkout, _ := BuildMessage(events.InterventionAssistance, input(checkoutState, risk(0.9)), nil)
	if checkout.CTAURL != "/checkout" || checkout.Message != "Your cart total is ₹1,23,456. Review your items and place the order in one step." {
		t.Errorf("checkout assistance: got %+v", checkout)
	}

	offer := &CouponOffer{Code: "SAVE5-ABC234", Percent: 5, MaxDiscount: 300, ExpiresAt: time.Now().Add(30 * time.Minute)}
	coupon, _ := BuildMessage(events.InterventionCoupon, input(withCart(activeState(), 1, 1700), risk(0.9)), offer)
	if coupon.CTAURL != "/checkout?coupon=SAVE5-ABC234" || !strings.Contains(coupon.Message, "₹300") || coupon.Title != "5% off this order" {
		t.Errorf("coupon: got %+v", coupon)
	}

	shippingInput := input(withCart(activeState(), 1, 599), risk(0.5))
	shippingInput.Facts.AddOns = []ProductCard{{ProductID: "120", Price: 1199}}
	shipping, products := BuildMessage(events.InterventionFreeShipping, shippingInput, nil)
	if shipping.Title != "You are ₹400 away from free shipping" || len(products) != 1 {
		t.Errorf("free shipping progress: got %+v %v", shipping, products)
	}

	lowStockInput := input(withCart(activeState(), 1, 5499, "122"), risk(0.7))
	lowStockInput.Facts.LowStock = &ProductCard{ProductID: "122", Name: "Air Fryer 4L", Price: 5499, Stock: 3}
	lowStock, _ := BuildMessage(events.InterventionLowStock, lowStockInput, nil)
	if lowStock.CTAURL != "/checkout" || lowStock.Title != "Only 3 left in stock" {
		t.Errorf("low stock in cart: got %+v", lowStock)
	}

	chat, _ := BuildMessage(events.InterventionHelpChat, input(inCheckoutState(), risk(0.9)), nil)
	if chat.CTAAction != ActionOpenChat || chat.CTAURL != "" {
		t.Errorf("help chat: got %+v", chat)
	}
}

func BenchmarkDecideRules(b *testing.B) {
	in := input(withViewed(withCart(activeState(), 2, 1500), "101", "102"), risk(0.7))
	config := testConfig()
	rng := seeded()
	for b.Loop() {
		Decide(in, config, rng)
	}
}

func BenchmarkDecideBandit(b *testing.B) {
	in := input(withViewed(withCart(activeState(), 2, 1500), "101", "102"), risk(0.9))
	in.Settings.Selection = sites.SelectionBandit
	eligible := Eligible(in, PriorityHigh)
	in.Comparisons = Comparisons{}
	for _, alternative := range eligible[1:] {
		pair := Pair{Segment: in.State.Stage() + "/" + in.State.Behaviour(), Rules: eligible[0], Alternative: alternative}
		in.Comparisons[pair] = Comparison{Rules: evidence(500, 150), Alternative: evidence(40, 13)}
	}
	config := testConfig()
	rng := seeded()
	for b.Loop() {
		Decide(in, config, rng)
	}
}
