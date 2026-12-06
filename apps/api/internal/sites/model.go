package sites

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/money"
)

const (
	DemoSiteID  = "demo"
	DemoSiteKey = "pk_demo_store"

	SelectionRules  = "rules"
	SelectionRandom = "random"
	SelectionBandit = "bandit"

	WebhookInterventionDecided = "intervention.decided"
	WebhookCartSaved           = "cart.saved"
	WebhookSessionAbandoned    = "session.abandoned"
	WebhookTest                = "test"

	maxOrigins = 10
)

var (
	Selections    = []string{SelectionRules, SelectionRandom, SelectionBandit}
	WebhookEvents = []string{WebhookInterventionDecided, WebhookCartSaved, WebhookSessionAbandoned}
	namePattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 .&'-]{1,59}$`)
	nonSlug       = regexp.MustCompile(`[^a-z0-9]+`)
)

type Links struct {
	Cart     string `json:"cart"`
	Checkout string `json:"checkout"`
	Product  string `json:"product"`
	Compare  string `json:"compare"`
}

type CouponSettings struct {
	Percent      int `json:"percent"`
	MinCart      int `json:"min_cart"`
	MaxDiscount  int `json:"max_discount"`
	DailyBudget  int `json:"daily_budget"`
	ValidMinutes int `json:"valid_minutes"`
}

type PayLaterSettings struct {
	MinCart int    `json:"min_cart"`
	Message string `json:"message"`
}

type ModelSettings struct {
	Active            string `json:"active"`
	Challenger        string `json:"challenger"`
	ChallengerPercent int    `json:"challenger_percent"`
}

type Settings struct {
	DemoMode      bool             `json:"demo_mode"`
	Selection     string           `json:"selection"`
	Actions       map[string]bool  `json:"actions"`
	HostActions   []string         `json:"host_actions"`
	Links         Links            `json:"links"`
	Coupon        CouponSettings   `json:"coupon"`
	PayLater      PayLaterSettings `json:"pay_later"`
	TrustMessage  string           `json:"trust_message"`
	WebhookEvents []string         `json:"webhook_events"`
	LearningSince string           `json:"learning_since"`
	Models        ModelSettings    `json:"models"`
}

type Site struct {
	SiteID           string    `json:"site_id"`
	Name             string    `json:"name"`
	SiteKey          string    `json:"site_key"`
	AllowedOrigins   []string  `json:"allowed_origins"`
	Settings         Settings  `json:"settings"`
	WebhookURL       string    `json:"webhook_url"`
	HasWebhookSecret bool      `json:"has_webhook_secret"`
	WebhookSecret    string    `json:"-"`
	CreatedAt        time.Time `json:"created_at"`
}

func DefaultSettings() Settings {
	actions := map[string]bool{}
	for _, interventionType := range events.InterventionTypes {
		actions[interventionType] = true
	}
	for _, needsSetup := range []string{
		events.InterventionCoupon, events.InterventionPayLater, events.InterventionHelpChat, events.InterventionSaveCart,
	} {
		actions[needsSetup] = false
	}

	return Settings{
		Selection:     SelectionRules,
		Actions:       actions,
		HostActions:   []string{},
		Links:         Links{Cart: "/cart", Checkout: "/checkout", Product: "/product/{id}"},
		Coupon:        CouponSettings{Percent: 5, MinCart: 1499, MaxDiscount: 300, DailyBudget: 5000, ValidMinutes: 30},
		PayLater:      PayLaterSettings{},
		WebhookEvents: []string{},
	}
}

func DemoSettings(emiMinCart int) Settings {
	settings := DefaultSettings()
	for interventionType := range settings.Actions {
		settings.Actions[interventionType] = true
	}
	settings.HostActions = []string{events.InterventionHelpChat}
	settings.Links.Compare = "/compare?ids={ids}"
	settings.PayLater = PayLaterSettings{
		MinCart: emiMinCart,
		Message: "No-cost EMI on cards is available for orders of " + money.Rupees(emiMinCart) + " or more.",
	}
	settings.WebhookEvents = []string{WebhookCartSaved, WebhookSessionAbandoned}
	return settings
}

func (s Site) AllowsOrigin(origin string) bool {
	return slices.Contains(s.AllowedOrigins, origin)
}

func (s Site) Subscribes(event string) bool {
	return s.WebhookURL != "" && s.WebhookSecret != "" && (event == WebhookTest || slices.Contains(s.Settings.WebhookEvents, event))
}

func (s Settings) ActionEnabled(interventionType string) bool {
	return s.Actions[interventionType]
}

func (s Settings) Channel(interventionType string) string {
	switch {
	case interventionType == events.InterventionNone:
		return "none"
	case slices.Contains(s.HostActions, interventionType):
		return "host"
	default:
		return "popup"
	}
}

func (s Settings) Validate() []string {
	var problems []string
	if !slices.Contains(Selections, s.Selection) {
		problems = append(problems, "selection must be rules, random or bandit")
	}
	for interventionType := range s.Actions {
		if !events.IsInterventionType(interventionType) {
			problems = append(problems, "unknown action "+interventionType)
		}
	}
	for _, interventionType := range s.HostActions {
		switch {
		case interventionType == events.InterventionNone:
			problems = append(problems, "NONE shows nothing, so it cannot be a host action")
		case !events.IsInterventionType(interventionType):
			problems = append(problems, "unknown host action "+interventionType)
		}
	}
	for _, event := range s.WebhookEvents {
		if !slices.Contains(WebhookEvents, event) {
			problems = append(problems, "unknown webhook event "+event)
		}
	}
	problems = append(problems, s.Links.problems()...)
	problems = append(problems, s.Coupon.problems()...)

	if !between(s.PayLater.MinCart, 0, 10000000) {
		problems = append(problems, "pay_later.min_cart must be between 0 and 10000000")
	}
	if utf8.RuneCountInString(s.PayLater.Message) > 120 {
		problems = append(problems, "pay_later.message must be at most 120 characters")
	}
	if s.Actions[events.InterventionPayLater] && strings.TrimSpace(s.PayLater.Message) == "" {
		problems = append(problems, "pay_later.message is required when PAY_LATER is on")
	}
	if utf8.RuneCountInString(s.TrustMessage) > 160 {
		problems = append(problems, "trust_message must be at most 160 characters")
	}
	if _, err := s.LearningStart(); err != nil {
		problems = append(problems, "learning_since must be an RFC 3339 time or empty")
	}
	return append(problems, s.Models.problems()...)
}

func (m ModelSettings) problems() []string {
	var problems []string
	if !between(m.ChallengerPercent, 0, 50) {
		problems = append(problems, "models.challenger_percent must be between 0 and 50")
	}
	if m.Challenger != "" && m.ChallengerPercent == 0 {
		problems = append(problems, "a challenger model needs a challenger_percent above 0")
	}
	if m.Challenger != "" && m.Challenger == m.Active {
		problems = append(problems, "the challenger must be a different model than the active one")
	}
	return problems
}

func (s Settings) LearningStart() (time.Time, error) {
	if s.LearningSince == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, s.LearningSince)
}

func (l Links) problems() []string {
	var problems []string
	checks := []struct {
		name, value, placeholder string
	}{
		{"cart", l.Cart, ""}, {"checkout", l.Checkout, ""}, {"product", l.Product, "{id}"}, {"compare", l.Compare, "{ids}"},
	}
	for _, check := range checks {
		if check.value == "" {
			continue
		}
		if !validLink(check.value) {
			problems = append(problems, "links."+check.name+" must start with / or https://")
		}
		if check.placeholder != "" && !strings.Contains(check.value, check.placeholder) {
			problems = append(problems, "links."+check.name+" must contain "+check.placeholder)
		}
	}
	return problems
}

func (c CouponSettings) problems() []string {
	var problems []string
	if !between(c.Percent, 1, 50) {
		problems = append(problems, "coupon.percent must be between 1 and 50")
	}
	if !between(c.MinCart, 0, 10000000) {
		problems = append(problems, "coupon.min_cart must be between 0 and 10000000")
	}
	if !between(c.MaxDiscount, 1, 100000) {
		problems = append(problems, "coupon.max_discount must be between 1 and 100000")
	}
	if !between(c.DailyBudget, 0, 10000000) {
		problems = append(problems, "coupon.daily_budget must be between 0 and 10000000")
	}
	if !between(c.ValidMinutes, 5, 1440) {
		problems = append(problems, "coupon.valid_minutes must be between 5 and 1440")
	}
	return problems
}

func ValidateName(name string) error {
	if !namePattern.MatchString(name) {
		return errors.New("name must be 2 to 60 letters, digits, spaces or . & ' -")
	}
	return nil
}

func SlugFor(name string) string {
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(slug) > 30 {
		slug = strings.Trim(slug[:30], "-")
	}
	return slug
}

func ValidateOrigins(origins []string, allowHTTP bool) error {
	if len(origins) > maxOrigins {
		return errors.New("at most 10 allowed origins")
	}
	for _, origin := range origins {
		parsed, err := url.Parse(origin)
		secure := parsed != nil && (parsed.Scheme == "https" || allowHTTP && parsed.Scheme == "http")
		if err != nil || !secure || parsed.Host == "" || parsed.Path != "" || parsed.RawQuery != "" {
			return errors.New("each allowed origin must look like https://shop.example.com")
		}
	}
	return nil
}

func ValidateWebhookURL(raw string, allowHTTP bool) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	secure := parsed != nil && (parsed.Scheme == "https" || allowHTTP && parsed.Scheme == "http")
	if err != nil || !secure || parsed.Host == "" || len(raw) > 300 {
		return errors.New("webhook_url must be an https:// URL of at most 300 characters")
	}
	return nil
}

func validLink(link string) bool {
	return strings.HasPrefix(link, "/") || strings.HasPrefix(link, "https://")
}

func between(value, low, high int) bool {
	return value >= low && value <= high
}
