package policy

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/money"
	"mira-stream/api/internal/sites"
)

const (
	ActionLink     = "link"
	ActionOpenChat = "open_chat"
	ActionSaveCart = "save_cart"
)

type Message struct {
	Title     string `json:"title"`
	Message   string `json:"message"`
	CTALabel  string `json:"cta_label"`
	CTAURL    string `json:"cta_url"`
	CTAAction string `json:"cta_action"`
}

type CouponOffer struct {
	Code        string    `json:"code"`
	Percent     int       `json:"percent"`
	MaxDiscount int       `json:"max_discount"`
	MinCart     int       `json:"min_cart"`
	ExpiresAt   time.Time `json:"expires_at"`
}

func link(title, message, label, url string) Message {
	return Message{Title: title, Message: message, CTALabel: label, CTAURL: url, CTAAction: ActionLink}
}

func BuildMessage(interventionType string, in Input, coupon *CouponOffer) (Message, []ProductCard) {
	state, facts, links := in.State, in.Facts, in.Settings.Links

	switch interventionType {
	case events.InterventionHelpChat:
		return Message{
			Title:     "Questions before you order?",
			Message:   "Ask us about delivery, returns or payment and get an answer right away.",
			CTALabel:  "Chat with us",
			CTAAction: ActionOpenChat,
		}, nil
	case events.InterventionCoupon:
		return link(
			strconv.Itoa(coupon.Percent)+"% off this order",
			"Use code "+coupon.Code+" at checkout to save up to "+money.Rupees(coupon.MaxDiscount)+
				". It works once and expires in "+strconv.Itoa(int(time.Until(coupon.ExpiresAt).Round(time.Minute).Minutes()))+" minutes.",
			"Apply at checkout",
			withQuery(links.Checkout, "coupon", coupon.Code),
		), nil
	case events.InterventionSaveCart:
		return Message{
			Title:     "Not ready to buy yet?",
			Message:   "Save your cart and get a link to come back to it later. We can email it to you if you like.",
			CTALabel:  "Save my cart",
			CTAAction: ActionSaveCart,
		}, nil
	case events.InterventionAssistance:
		if inCheckout(state) {
			return link(
				"Need help finishing your order?",
				"Your cart total is "+money.Rupees(state.CartValue)+". Review your items and place the order in one step.",
				"Review order",
				links.Checkout,
			), nil
		}
		return link(
			"Need help deciding?",
			"Compare the products you looked at side by side.",
			"Compare products",
			strings.ReplaceAll(links.Compare, "{ids}", lastViewed(state.ViewedProductIDs, 3)),
		), nil
	case events.InterventionTrust:
		return link("Shop with confidence", trustMessage(in), "Continue to checkout", links.Checkout), nil
	case events.InterventionCheaper:
		swap := facts.Cheaper
		return link(
			"A similar option for less",
			swap.To.Name+" costs "+money.Rupees(swap.To.Price)+", which is "+money.Rupees(swap.From.Price-swap.To.Price)+
				" less than "+swap.From.Name+".",
			"View this product",
			productLink(links, swap.To.ProductID),
		), []ProductCard{swap.To}
	case events.InterventionLowStock:
		product := *facts.LowStock
		message := link(
			"Only "+strconv.Itoa(product.Stock)+" left in stock",
			product.Name+" has only "+strconv.Itoa(product.Stock)+" left right now.",
			"View product",
			productLink(links, product.ProductID),
		)
		if slices.Contains(state.CartProductIDs, product.ProductID) {
			message.Message = "The " + product.Name + " in your cart has only " + strconv.Itoa(product.Stock) + " left right now."
			message.CTALabel, message.CTAURL = "Checkout now", links.Checkout
		}
		return message, []ProductCard{product}
	case events.InterventionPayLater:
		return link("Pay in easy instalments", in.Settings.PayLater.Message, "Go to checkout", links.Checkout), nil
	case events.InterventionFreeShipping:
		gap := facts.FreeShippingThreshold - state.CartValue
		return link(
			"You are "+money.Rupees(gap)+" away from free shipping",
			"Add one of these to your cart and shipping on this order becomes free.",
			"View cart",
			links.Cart,
		), facts.AddOns
	case events.InterventionShippingInfo:
		return link("Free shipping unlocked", "Free shipping is available on this order.", "Checkout now", links.Checkout), nil
	case events.InterventionDelivery:
		return link(
			"Order now for quick delivery",
			"Order in the next "+facts.Delivery.OrderWithin+" and it should arrive between "+facts.Delivery.Label+".",
			"Checkout now",
			links.Checkout,
		), nil
	case events.InterventionSocialProof:
		popular := facts.Popular
		return link(
			"A popular pick",
			popular.Product.Name+" was added to "+strconv.Itoa(popular.Carts)+" carts in the last 7 days.",
			"View product",
			productLink(links, popular.Product.ProductID),
		), []ProductCard{popular.Product}
	case events.InterventionRecommendation:
		return link(
			"You might also like",
			"Customers who viewed this product also looked at similar items.",
			"See similar products",
			productLink(links, lastViewed(state.ViewedProductIDs, 1))+"#related",
		), nil
	default:
		return link("Your items are waiting", "Your selected items are still in your cart.", "Go to cart", links.Cart), nil
	}
}

func productLink(links sites.Links, productID string) string {
	return strings.ReplaceAll(links.Product, "{id}", productID)
}

func withQuery(url, key, value string) string {
	separator := "?"
	if strings.Contains(url, "?") {
		separator = "&"
	}
	return url + separator + key + "=" + value
}

func lastViewed(viewed []string, count int) string {
	if len(viewed) > count {
		viewed = viewed[len(viewed)-count:]
	}
	return strings.Join(viewed, ",")
}
