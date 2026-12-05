package shop

import (
	"strings"
	"time"

	"mira-stream/api/internal/money"
)

var assistantTopics = []string{"Delivery time", "Shipping cost", "Returns", "Payment options", "Coupons"}

type AssistantReply struct {
	Reply       string   `json:"reply"`
	Suggestions []string `json:"suggestions"`
}

type assistantIntent struct {
	keywords []string
	answer   func(cartValue int, settings StoreSettings, now time.Time) string
}

var assistantIntents = []assistantIntent{
	{[]string{"deliver", "arrive", "dispatch", "how long", "when will", "delivery"}, deliveryAnswer},
	{[]string{"shipping", "ship", "postage", "free"}, shippingAnswer},
	{[]string{"return", "refund", "exchange", "replace"}, returnsAnswer},
	{[]string{"coupon", "discount", "offer", "promo", "code", "deal"}, couponAnswer},
	{[]string{"pay", "cod", "cash", "upi", "card", "emi", "instal"}, paymentAnswer},
	{[]string{"cart", "total", "basket"}, cartAnswer},
	{[]string{"hello", "hi", "hey", "help"}, greetingAnswer},
}

func Answer(message string, cartValue int, settings StoreSettings, now time.Time) AssistantReply {
	text := strings.ToLower(message)
	for _, intent := range assistantIntents {
		for _, keyword := range intent.keywords {
			if mentions(text, keyword) {
				return AssistantReply{Reply: intent.answer(cartValue, settings, now), Suggestions: assistantTopics}
			}
		}
	}
	return AssistantReply{
		Reply:       "I can help with delivery times, shipping costs, returns, payment options and coupons. Pick a topic below.",
		Suggestions: assistantTopics,
	}
}

func mentions(text, keyword string) bool {
	if strings.Contains(keyword, " ") {
		return strings.Contains(text, keyword)
	}
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return r < 'a' || r > 'z' }) {
		if strings.HasPrefix(word, keyword) {
			return true
		}
	}
	return false
}

func deliveryAnswer(_ int, _ StoreSettings, now time.Time) string {
	estimate := EstimateDelivery(now)
	return "Order in the next " + estimate.OrderWithin() + " and it should arrive between " + estimate.Label +
		". We dispatch every day and deliver Monday to Saturday."
}

func shippingAnswer(cartValue int, settings StoreSettings, _ time.Time) string {
	answer := "Shipping is free on orders of " + money.Rupees(settings.FreeShippingThreshold) + " or more. Below that it costs " +
		money.Rupees(settings.ShippingFee) + "."
	if gap := settings.FreeShippingThreshold - cartValue; cartValue > 0 && gap > 0 {
		answer += " Your cart is " + money.Rupees(cartValue) + ", so add " + money.Rupees(gap) + " more to get free shipping."
	}
	return answer
}

func returnsAnswer(_ int, settings StoreSettings, _ time.Time) string {
	return "You can return any item within " + pluralize(settings.ReturnDays, "day") +
		" of delivery for a full refund. Refunds go back to the original payment method."
}

func paymentAnswer(_ int, settings StoreSettings, _ time.Time) string {
	return "You can pay with cash on delivery, UPI or a card. No-cost EMI on cards is available for orders of " +
		money.Rupees(settings.EMIMinCart) + " or more. All prices already include GST."
}

func couponAnswer(_ int, _ StoreSettings, _ time.Time) string {
	return "If we sent you a coupon, enter its code at checkout before you place the order. Each coupon works once and only until it expires."
}

func cartAnswer(cartValue int, settings StoreSettings, now time.Time) string {
	if cartValue == 0 {
		return "Your cart is empty right now. Add something you like and I can tell you about shipping and delivery."
	}
	total := cartValue + settings.Shipping(cartValue)
	return "Your cart is " + money.Rupees(cartValue) + " and the total with shipping is " + money.Rupees(total) + ". " +
		deliveryAnswer(cartValue, settings, now)
}

func greetingAnswer(_ int, _ StoreSettings, _ time.Time) string {
	return "Hi! I can answer questions about delivery, shipping, returns, payments and coupons."
}
