package policy

import (
	"math/rand/v2"
	"slices"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/sites"
)

const (
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
)

var bandRank = map[string]int{PriorityLow: 1, PriorityMedium: 2, PriorityHigh: 3}

type Config struct {
	LowThreshold    float64
	MediumThreshold float64
	HighThreshold   float64
	Cooldown        time.Duration
	MaxPerSession   int
	MinEvents       int
}

func DemoConfig() Config {
	return Config{
		LowThreshold:    0.30,
		MediumThreshold: 0.45,
		HighThreshold:   0.60,
		Cooldown:        20 * time.Second,
		MaxPerSession:   3,
		MinEvents:       3,
	}
}

type ProductCard struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Price     int    `json:"price"`
	Stock     int    `json:"stock"`
}

type Swap struct {
	From ProductCard
	To   ProductCard
}

type Popularity struct {
	Product ProductCard
	Carts   int
}

type Delivery struct {
	Label       string
	OrderWithin string
}

type Facts struct {
	FreeShippingThreshold int
	AddOns                []ProductCard
	Cheaper               *Swap
	LowStock              *ProductCard
	Popular               *Popularity
	CouponReady           bool
	Delivery              *Delivery
	StoreTrust            string
}

type Input struct {
	State       *sessions.State
	Prediction  inference.Prediction
	Trigger     string
	Settings    sites.Settings
	Facts       Facts
	Comparisons Comparisons
}

type Decision struct {
	Intervene  bool
	Type       string
	Priority   string
	Reason     string
	Segment    string
	Eligible   []string
	Propensity float64
	Selection  string
}

type action struct {
	kind    string
	band    string
	applies func(in Input) bool
}

var actions = []action{
	{events.InterventionHelpChat, PriorityHigh, func(in Input) bool {
		return inCheckout(in.State)
	}},
	{events.InterventionCoupon, PriorityHigh, func(in Input) bool {
		return hasCart(in.State) && in.Facts.CouponReady && in.Settings.Links.Checkout != ""
	}},
	{events.InterventionSaveCart, PriorityHigh, func(in Input) bool {
		return hasCart(in.State)
	}},
	{events.InterventionAssistance, PriorityMedium, func(in Input) bool {
		checkoutHelp := inCheckout(in.State) && in.Settings.Links.Checkout != ""
		compareHelp := !hasCart(in.State) && len(in.State.ViewedProductIDs) >= 2 && in.Settings.Links.Compare != ""
		return checkoutHelp || compareHelp
	}},
	{events.InterventionTrust, PriorityMedium, func(in Input) bool {
		return hasCart(in.State) && trustMessage(in) != "" && in.Settings.Links.Checkout != ""
	}},
	{events.InterventionCheaper, PriorityMedium, func(in Input) bool {
		return in.Facts.Cheaper != nil && in.Settings.Links.Product != ""
	}},
	{events.InterventionLowStock, PriorityMedium, func(in Input) bool {
		return in.Facts.LowStock != nil && in.Settings.Links.Product != "" && in.Settings.Links.Checkout != ""
	}},
	{events.InterventionPayLater, PriorityMedium, func(in Input) bool {
		payLater := in.Settings.PayLater
		return hasCart(in.State) && in.State.CartValue >= payLater.MinCart && payLater.Message != "" && in.Settings.Links.Checkout != ""
	}},
	{events.InterventionFreeShipping, PriorityLow, func(in Input) bool {
		return hasCart(in.State) && in.State.CartValue < in.Facts.FreeShippingThreshold && len(in.Facts.AddOns) > 0 &&
			in.Settings.Links.Cart != ""
	}},
	{events.InterventionShippingInfo, PriorityLow, func(in Input) bool {
		return hasCart(in.State) && in.Facts.FreeShippingThreshold > 0 &&
			in.State.CartValue >= in.Facts.FreeShippingThreshold && in.Settings.Links.Checkout != ""
	}},
	{events.InterventionDelivery, PriorityLow, func(in Input) bool {
		return hasCart(in.State) && in.Facts.Delivery != nil && in.Settings.Links.Checkout != ""
	}},
	{events.InterventionSocialProof, PriorityLow, func(in Input) bool {
		return in.Facts.Popular != nil && in.Settings.Links.Product != ""
	}},
	{events.InterventionRecommendation, PriorityLow, func(in Input) bool {
		return len(in.State.ViewedProductIDs) > 0 && in.Settings.Links.Product != ""
	}},
	{events.InterventionReminder, PriorityLow, func(in Input) bool {
		return hasCart(in.State) && in.Settings.Links.Cart != ""
	}},
}

type CatalogEntry struct {
	Type            string `json:"type"`
	MinimumPriority string `json:"minimum_priority"`
}

func Catalog() []CatalogEntry {
	entries := make([]CatalogEntry, 0, len(actions)+1)
	for _, option := range actions {
		entries = append(entries, CatalogEntry{Type: option.kind, MinimumPriority: option.band})
	}
	return append(entries, CatalogEntry{Type: events.InterventionNone, MinimumPriority: PriorityLow})
}

func Decide(in Input, cfg Config, rng *rand.Rand) Decision {
	priority, reason, ok := Screen(in.State, in.Prediction, in.Trigger, cfg)
	if !ok {
		return Decision{Reason: reason}
	}
	return Choose(in, priority, reason, rng)
}

func Screen(state *sessions.State, prediction inference.Prediction, trigger string, cfg Config) (string, string, bool) {
	switch {
	case state.Status != sessions.StatusActive:
		return "", "session closed", false
	case state.EventCount < cfg.MinEvents:
		return "", "not enough evidence", false
	case state.InterventionCount >= cfg.MaxPerSession:
		return "", "budget used", false
	case !state.LastInterventionAt.IsZero() && state.LastEventAt.Sub(state.LastInterventionAt) < cfg.Cooldown:
		return "", "cooldown", false
	}

	priority, reason := riskBand(prediction.Score, cfg), ""
	if trigger == events.ExitIntent && (hasCart(state) || len(state.ViewedProductIDs) > 0) {
		priority, reason = PriorityMedium, "exit intent"
		if hasCart(state) {
			priority = PriorityHigh
		}
	}
	if priority == "" {
		return "", "low risk", false
	}
	if reason == "" {
		reason = priority + " risk"
	}
	if prediction.UsedFallback && priority != PriorityLow {
		return PriorityLow, "fallback model, conservative", true
	}
	return priority, reason, true
}

func Choose(in Input, priority, reason string, rng *rand.Rand) Decision {
	eligible := Eligible(in, priority)
	if len(eligible) == 0 {
		return Decision{Reason: "nothing actionable"}
	}

	segment := in.State.Stage() + "/" + in.State.Behaviour()
	chosen, propensity := choose(in.Settings.Selection, eligible, segment, in.Comparisons, rng)
	return Decision{
		Intervene:  true,
		Type:       chosen,
		Priority:   priority,
		Reason:     reason,
		Segment:    segment,
		Eligible:   eligible,
		Propensity: propensity,
		Selection:  in.Settings.Selection,
	}
}

func Eligible(in Input, priority string) []string {
	eligible := []string{}
	for _, option := range actions {
		usable := in.Settings.ActionEnabled(option.kind) && bandRank[priority] >= bandRank[option.band] &&
			!slices.Contains(in.State.DismissedTypes, option.kind) && !slices.Contains(in.State.InterventionTypes, option.kind)
		if usable && option.applies(in) {
			eligible = append(eligible, option.kind)
		}
	}
	if len(eligible) > 0 && in.Settings.Selection != sites.SelectionRules && in.Settings.ActionEnabled(events.InterventionNone) {
		eligible = append(eligible, events.InterventionNone)
	}
	return eligible
}

func riskBand(score float64, cfg Config) string {
	switch {
	case score >= cfg.HighThreshold:
		return PriorityHigh
	case score >= cfg.MediumThreshold:
		return PriorityMedium
	case score >= cfg.LowThreshold:
		return PriorityLow
	default:
		return ""
	}
}

func hasCart(state *sessions.State) bool {
	return state.CartItems > 0
}

func inCheckout(state *sessions.State) bool {
	return state.Stage() == "checkout"
}

func trustMessage(in Input) string {
	if in.Settings.TrustMessage != "" {
		return in.Settings.TrustMessage
	}
	return in.Facts.StoreTrust
}
