package sites

import (
	"strings"
	"testing"

	"mira-stream/api/internal/events"
)

func TestDefaultSettingsAreValidAndSafe(t *testing.T) {
	settings := DefaultSettings()
	if problems := settings.Validate(); len(problems) > 0 {
		t.Fatalf("default settings should be valid, got %v", problems)
	}
	for _, needsSetup := range []string{events.InterventionCoupon, events.InterventionPayLater, events.InterventionHelpChat} {
		if settings.ActionEnabled(needsSetup) {
			t.Errorf("%s must start switched off for a new site", needsSetup)
		}
	}
	if settings.ActionEnabled("UNKNOWN") {
		t.Error("unknown actions must never be enabled")
	}
}

func TestDemoSettingsTurnEverythingOn(t *testing.T) {
	settings := DemoSettings(3000)
	if problems := settings.Validate(); len(problems) > 0 {
		t.Fatalf("demo settings should be valid, got %v", problems)
	}
	for _, interventionType := range events.InterventionTypes {
		if !settings.ActionEnabled(interventionType) {
			t.Errorf("%s should be on for the demo store", interventionType)
		}
	}
	if settings.Channel(events.InterventionHelpChat) != "host" || settings.Channel(events.InterventionCoupon) != "popup" {
		t.Error("the demo store opens its own chat and shows every other action in the popup")
	}
	if !strings.Contains(settings.PayLater.Message, "₹3,000") {
		t.Errorf("pay later message should name the minimum cart, got %q", settings.PayLater.Message)
	}
}

func TestValidateRejectsBadSettings(t *testing.T) {
	settings := DefaultSettings()
	settings.Selection = "greedy"
	settings.Actions["FREE_GIFT"] = true
	settings.HostActions = []string{"POPUP"}
	settings.WebhookEvents = []string{"order.created"}
	settings.Links.Product = "/item"
	settings.Links.Cart = "javascript:alert(1)"
	settings.Coupon.Percent = 90
	settings.Actions[events.InterventionPayLater] = true

	problems := strings.Join(settings.Validate(), "; ")
	for _, want := range []string{
		"selection", "unknown action FREE_GIFT", "unknown host action POPUP", "unknown webhook event",
		"links.product must contain {id}", "links.cart must start with", "coupon.percent", "pay_later.message is required",
	} {
		if !strings.Contains(problems, want) {
			t.Errorf("expected a problem about %q, got %s", want, problems)
		}
	}
}

func TestOriginsAndWebhookURLs(t *testing.T) {
	if err := ValidateOrigins([]string{"https://shop.example.com", "https://shop.example.com:8443"}, false); err != nil {
		t.Fatalf("valid origins rejected: %v", err)
	}
	for _, bad := range []string{"http://shop.example.com", "https://shop.example.com/path", "shop.example.com", "https://"} {
		if ValidateOrigins([]string{bad}, false) == nil {
			t.Errorf("origin %q should be rejected in production", bad)
		}
	}
	if ValidateOrigins([]string{"http://localhost:3000"}, true) != nil {
		t.Error("http origins are allowed outside production")
	}
	if ValidateWebhookURL("http://localhost:3000/api/mira", false) == nil || ValidateWebhookURL("https://shop.example.com/hooks/mira", false) != nil {
		t.Error("webhook URLs must be https in production")
	}
}

func TestSlugAndName(t *testing.T) {
	if got := SlugFor("Campus Books & Co."); got != "campus-books-co" {
		t.Errorf("slug: got %q", got)
	}
	if ValidateName("A") == nil || ValidateName("<script>") == nil || ValidateName("Campus Books") != nil {
		t.Error("name validation is wrong")
	}
}

func TestSubscribesNeedsURLSecretAndEvent(t *testing.T) {
	site := Site{Settings: DefaultSettings()}
	site.Settings.WebhookEvents = []string{WebhookCartSaved}
	if site.Subscribes(WebhookCartSaved) {
		t.Fatal("a site without a webhook URL and secret cannot receive webhooks")
	}
	site.WebhookURL, site.WebhookSecret = "https://shop.example.com/hooks", "whsec_test"
	if !site.Subscribes(WebhookCartSaved) || site.Subscribes(WebhookSessionAbandoned) || !site.Subscribes(WebhookTest) {
		t.Fatal("only subscribed events and test events should be sent")
	}
}
