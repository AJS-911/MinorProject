package shop

import (
	"strings"
	"testing"
	"time"
)

func istTime(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, storeZone)
}

func TestDeliveryEstimateBeforeAndAfterTheCutoff(t *testing.T) {
	before := EstimateDelivery(istTime(7, 11, 45))
	if before.OrderWithinMinutes != 135 || before.Earliest != "2026-12-10" || before.Latest != "2026-12-12" {
		t.Fatalf("Monday 11:45: got %+v", before)
	}
	if before.OrderWithin() != "2 hours 15 minutes" || before.Label != "Thu, 10 Dec – Sat, 12 Dec" {
		t.Fatalf("Monday 11:45 wording: got %q and %q", before.OrderWithin(), before.Label)
	}

	after := EstimateDelivery(istTime(7, 15, 0))
	if after.Earliest != "2026-12-11" || after.Latest != "2026-12-14" || after.OrderWithinMinutes != 23*60 {
		t.Fatalf("after the cutoff the order ships the next day and Sundays are skipped, got %+v", after)
	}
}

func TestShippingAndCoupons(t *testing.T) {
	settings := NewStoreSettings(999, 79)
	if settings.Shipping(0) != 0 || settings.Shipping(998) != 79 || settings.Shipping(999) != 0 {
		t.Fatal("shipping is free from the threshold up and nothing is charged for an empty cart")
	}

	coupon := Coupon{Percent: 5, MaxDiscount: 300}
	if coupon.DiscountFor(2000) != 100 || coupon.DiscountFor(10000) != 300 {
		t.Fatal("the discount is a percentage capped at the maximum")
	}
	if code := randomCode(8); len(code) != 8 || strings.ContainsAny(code, "01IO") {
		t.Fatalf("codes avoid look-alike characters, got %q", code)
	}
}

func TestAssistantAnswersFromStoreData(t *testing.T) {
	settings := NewStoreSettings(999, 79)
	now := istTime(7, 11, 45)

	tests := map[string]string{
		"When will my order arrive?": "Thu, 10 Dec – Sat, 12 Dec",
		"Is shipping free?":          "add ₹400 more",
		"Can I return it":            "7 days",
		"do you take COD or UPI":     "cash on delivery",
		"I have a discount code":     "enter its code at checkout",
		"what is my cart total":      "total with shipping is ₹678",
		"tell me a joke":             "Pick a topic below",
	}
	for question, want := range tests {
		reply := Answer(question, 599, settings, now)
		if !strings.Contains(reply.Reply, want) || len(reply.Suggestions) == 0 {
			t.Errorf("%q: got %q", question, reply.Reply)
		}
	}
}

func TestCatalogFacts(t *testing.T) {
	catalog := NewCatalog(nil)
	catalog.products = map[string][]Product{"demo": {
		{ProductID: "101", Name: "Earbuds", Category: "electronics", Price: 1999, Rating: 4.3, Stock: 40},
		{ProductID: "106", Name: "Headphones", Category: "electronics", Price: 7999, Rating: 4.6, Stock: 15},
		{ProductID: "108", Name: "Laptop", Category: "electronics", Price: 54999, Rating: 4.4, Stock: 8},
		{ProductID: "124", Name: "Bottle", Category: "home", Price: 599, Rating: 4.6, Stock: 50},
		{ProductID: "119", Name: "Lamp", Category: "home", Price: 899, Rating: 4.4, Stock: 0},
		{ProductID: "120", Name: "Kettle", Category: "home", Price: 1199, Rating: 4.3, Stock: 30},
	}}
	catalog.carts = map[string]map[string]int{"demo": {"106": 5, "101": 2}}

	addOns := catalog.AddOns("demo", 400, []string{"124"}, 3)
	if len(addOns) != 1 || addOns[0].ProductID != "120" {
		t.Fatalf("add-ons must be in stock, not in the cart and close the gap without costing much more; got %+v", addOns)
	}
	if wider := catalog.AddOns("demo", 900, nil, 3); len(wider) != 2 || wider[0].ProductID != "120" || wider[1].ProductID != "101" {
		t.Fatalf("a bigger gap allows pricier add-ons, cheapest first; got %+v", wider)
	}

	from, to, ok := catalog.CheaperAlternative("demo", []string{"106"})
	if !ok || from.ProductID != "106" || to.ProductID != "101" {
		t.Fatalf("headphones should suggest the cheaper earbuds, got %v %v %v", from, to, ok)
	}
	if _, _, ok := catalog.CheaperAlternative("demo", []string{"124"}); ok {
		t.Fatal("the cheapest product has no cheaper alternative")
	}

	if product, ok := catalog.LowStock("demo", []string{"101", "108"}); !ok || product.ProductID != "108" {
		t.Fatalf("the laptop has only 8 left, got %v %v", product, ok)
	}
	if product, carts, ok := catalog.Popular("demo", []string{"106", "101"}); !ok || product.ProductID != "106" || carts != 5 {
		t.Fatalf("only products added to at least 3 carts count as popular, got %v %d %v", product, carts, ok)
	}
	if _, _, ok := catalog.Popular("demo", []string{"101"}); ok {
		t.Fatal("2 carts is not enough to call a product popular")
	}
}
