package policy

import (
	"strconv"
	"strings"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/sessions"
)

type Message struct {
	Title    string `json:"title"`
	Message  string `json:"message"`
	CTALabel string `json:"cta_label"`
	CTAURL   string `json:"cta_url"`
}

func BuildMessage(decision Decision, state *sessions.State) Message {
	switch decision.Type {
	case events.InterventionShippingInfo:
		return Message{
			Title:    "Free shipping unlocked",
			Message:  "Free shipping is available on this order.",
			CTALabel: "Checkout now",
			CTAURL:   "/checkout",
		}
	case events.InterventionRecommendation:
		return Message{
			Title:    "You might also like",
			Message:  "Customers comparing these products also viewed similar items.",
			CTALabel: "See similar products",
			CTAURL:   "/product/" + lastViewed(state, 1) + "#related",
		}
	case events.InterventionAssistance:
		if !state.CheckoutStartedAt.IsZero() && state.CartItems > 0 {
			return Message{
				Title:    "Need help finishing your order?",
				Message:  "Your cart total is " + formatRupees(state.CartValue) + ". Review your items and place the order in one step.",
				CTALabel: "Review order",
				CTAURL:   "/checkout",
			}
		}
		return Message{
			Title:    "Need help deciding?",
			Message:  "Compare the products you looked at side by side.",
			CTALabel: "Compare products",
			CTAURL:   "/compare?ids=" + lastViewed(state, 3),
		}
	default:
		return Message{
			Title:    "Your items are waiting",
			Message:  "Your selected items are still in your cart.",
			CTALabel: "Go to cart",
			CTAURL:   "/cart",
		}
	}
}

func lastViewed(state *sessions.State, count int) string {
	viewed := state.ViewedProductIDs
	if len(viewed) > count {
		viewed = viewed[len(viewed)-count:]
	}
	return strings.Join(viewed, ",")
}

func formatRupees(amount int) string {
	digits := strconv.Itoa(amount)
	if len(digits) <= 3 {
		return "₹" + digits
	}

	head, lastThree := digits[:len(digits)-3], digits[len(digits)-3:]
	var groups []string
	for len(head) > 2 {
		groups = append([]string{head[len(head)-2:]}, groups...)
		head = head[:len(head)-2]
	}
	if head != "" {
		groups = append([]string{head}, groups...)
	}
	return "₹" + strings.Join(groups, ",") + "," + lastThree
}
