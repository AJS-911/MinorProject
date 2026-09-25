package policy

import (
	"slices"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/sessions"
)

const (
	PriorityLow    = "low"
	PriorityMedium = "medium"
	PriorityHigh   = "high"
)

type Config struct {
	LowThreshold          float64
	MediumThreshold       float64
	HighThreshold         float64
	Cooldown              time.Duration
	MaxPerSession         int
	MinEvents             int
	FreeShippingThreshold int
}

type Decision struct {
	Intervene bool
	Type      string
	Priority  string
	Reason    string
}

type candidate struct {
	interventionType string
	why              string
}

func Decide(state *sessions.State, prediction inference.Prediction, cfg Config) Decision {
	if state.Status != sessions.StatusActive {
		return noAction("session closed")
	}
	if state.EventCount < cfg.MinEvents {
		return noAction("not enough evidence")
	}
	if state.InterventionCount >= cfg.MaxPerSession {
		return noAction("budget used")
	}
	if !state.LastInterventionAt.IsZero() && state.LastEventAt.Sub(state.LastInterventionAt) < cfg.Cooldown {
		return noAction("cooldown")
	}

	priority := riskBand(prediction.Score, cfg)
	if priority == "" {
		return noAction("low risk")
	}

	reason := priority + " risk"
	if prediction.UsedFallback && priority != PriorityLow {
		priority = PriorityLow
		reason = "fallback model, conservative"
	}

	for _, option := range candidatesFor(priority, state, cfg) {
		if !slices.Contains(state.DismissedTypes, option.interventionType) {
			return Decision{Intervene: true, Type: option.interventionType, Priority: priority, Reason: reason + ", " + option.why}
		}
	}
	return noAction("nothing actionable")
}

func noAction(reason string) Decision {
	return Decision{Reason: reason}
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

func candidatesFor(priority string, state *sessions.State, cfg Config) []candidate {
	hasCart := state.CartItems > 0
	comparing := len(state.ViewedProductIDs) >= 2
	viewedProducts := len(state.ViewedProductIDs) > 0
	inCheckout := !state.CheckoutStartedAt.IsZero()

	var options []candidate
	switch priority {
	case PriorityLow:
		if hasCart && state.CartValue >= cfg.FreeShippingThreshold {
			options = append(options, candidate{events.InterventionShippingInfo, "free shipping unlocked"})
		}
		if hasCart {
			options = append(options, candidate{events.InterventionReminder, "items in cart"})
		}
	case PriorityMedium:
		if !hasCart && comparing {
			options = append(options, candidate{events.InterventionAssistance, "comparing products"})
		}
		if viewedProducts {
			options = append(options, candidate{events.InterventionRecommendation, "browsing products"})
		}
		if hasCart {
			options = append(options, candidate{events.InterventionReminder, "items in cart"})
		}
	case PriorityHigh:
		if inCheckout && hasCart {
			options = append(options, candidate{events.InterventionAssistance, "checkout in progress"})
		}
		if hasCart {
			options = append(options, candidate{events.InterventionReminder, "items in cart"})
		}
		if comparing {
			options = append(options, candidate{events.InterventionAssistance, "comparing products"})
		}
		if viewedProducts {
			options = append(options, candidate{events.InterventionRecommendation, "browsing products"})
		}
	}
	return options
}
