package events

import (
	"math"
	"slices"
	"time"
)

const (
	SessionStart          = "SESSION_START"
	PageView              = "PAGE_VIEW"
	ProductView           = "PRODUCT_VIEW"
	Search                = "SEARCH"
	ProductClick          = "PRODUCT_CLICK"
	AddToCart             = "ADD_TO_CART"
	RemoveFromCart        = "REMOVE_FROM_CART"
	CartUpdate            = "CART_UPDATE"
	CheckoutStart         = "CHECKOUT_START"
	CheckoutExit          = "CHECKOUT_EXIT"
	Purchase              = "PURCHASE"
	Idle                  = "IDLE"
	SessionEnd            = "SESSION_END"
	ExitIntent            = "EXIT_INTENT"
	InterventionShown     = "INTERVENTION_SHOWN"
	InterventionClicked   = "INTERVENTION_CLICKED"
	InterventionDismissed = "INTERVENTION_DISMISSED"
)

const (
	InterventionReminder       = "REMINDER"
	InterventionShippingInfo   = "SHIPPING_INFO"
	InterventionRecommendation = "RECOMMENDATION"
	InterventionAssistance     = "ASSISTANCE"
	InterventionFreeShipping   = "FREE_SHIPPING_PROGRESS"
	InterventionCoupon         = "COUPON"
	InterventionTrust          = "TRUST"
	InterventionDelivery       = "DELIVERY_ESTIMATE"
	InterventionLowStock       = "LOW_STOCK"
	InterventionSocialProof    = "SOCIAL_PROOF"
	InterventionCheaper        = "CHEAPER_ALTERNATIVE"
	InterventionHelpChat       = "HELP_CHAT"
	InterventionSaveCart       = "SAVE_CART"
	InterventionPayLater       = "PAY_LATER"
	InterventionNone           = "NONE"
)

var InterventionTypes = []string{
	InterventionHelpChat, InterventionCoupon, InterventionSaveCart, InterventionAssistance, InterventionTrust,
	InterventionCheaper, InterventionLowStock, InterventionPayLater, InterventionFreeShipping,
	InterventionShippingInfo, InterventionDelivery, InterventionSocialProof, InterventionRecommendation,
	InterventionReminder, InterventionNone,
}

type Event struct {
	EventID   string         `json:"event_id"`
	SessionID string         `json:"session_id"`
	EventType string         `json:"event_type"`
	Timestamp time.Time      `json:"timestamp"`
	Page      string         `json:"page,omitempty"`
	ProductID string         `json:"product_id,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type Batch struct {
	Events []Event `json:"events"`
}

var knownTypes = map[string]bool{
	SessionStart: true, PageView: true, ProductView: true, Search: true,
	ProductClick: true, AddToCart: true, RemoveFromCart: true, CartUpdate: true,
	CheckoutStart: true, CheckoutExit: true, Purchase: true, Idle: true,
	SessionEnd: true, InterventionShown: true, InterventionClicked: true, InterventionDismissed: true,
	ExitIntent: true,
}

var activityTypes = map[string]bool{
	SessionStart: true, PageView: true, ProductView: true, Search: true,
	ProductClick: true, AddToCart: true, RemoveFromCart: true, CartUpdate: true,
	CheckoutStart: true, CheckoutExit: true, Purchase: true,
}

var modelTypes = map[string]bool{
	PageView: true, ProductView: true, Search: true, ProductClick: true,
	AddToCart: true, RemoveFromCart: true, CartUpdate: true,
	CheckoutStart: true, CheckoutExit: true, Idle: true, ExitIntent: true,
}

var interventionOutcomes = map[string]string{
	InterventionShown:     "shown",
	InterventionClicked:   "clicked",
	InterventionDismissed: "dismissed",
}

func InterventionOutcome(eventType string) (string, bool) {
	outcome, ok := interventionOutcomes[eventType]
	return outcome, ok
}

func IsInterventionType(interventionType string) bool {
	return slices.Contains(InterventionTypes, interventionType)
}

func IsActivity(eventType string) bool {
	return activityTypes[eventType]
}

func IsModelEvent(eventType string) bool {
	return modelTypes[eventType]
}

func MetadataInt(metadata map[string]any, key string) (int, bool) {
	number, ok := metadata[key].(float64)
	if !ok || number != math.Trunc(number) {
		return 0, false
	}
	return int(number), true
}

func MetadataString(metadata map[string]any, key string) (string, bool) {
	text, ok := metadata[key].(string)
	return text, ok
}
