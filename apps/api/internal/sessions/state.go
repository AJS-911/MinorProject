package sessions

import (
	"slices"
	"time"

	"mira-stream/api/internal/events"
)

const (
	StatusActive    = "active"
	StatusConverted = "converted"

	maxViewedProducts = 50
	maxCartProducts   = 50
	comparingViews    = 6
	comparingSearches = 2
)

type State struct {
	SessionID          string    `json:"session_id"`
	SiteID             string    `json:"site_id"`
	AnonymousUserID    string    `json:"anonymous_user_id"`
	AssignedModel      string    `json:"assigned_model"`
	Status             string    `json:"status"`
	StartedAt          time.Time `json:"started_at"`
	LastEventAt        time.Time `json:"last_event_at"`
	LastEventType      string    `json:"last_event_type"`
	LastActivityAt     time.Time `json:"last_activity_at"`
	TotalEvents        int       `json:"total_events"`
	EventCount         int       `json:"event_count"`
	PageViews          int       `json:"page_views"`
	ProductsViewed     int       `json:"products_viewed"`
	ViewedProductIDs   []string  `json:"viewed_product_ids"`
	ClickCount         int       `json:"click_count"`
	SearchCount        int       `json:"search_count"`
	IdleCount          int       `json:"idle_count"`
	ExitIntents        int       `json:"exit_intents"`
	CartItems          int       `json:"cart_items"`
	CartValue          int       `json:"cart_value"`
	CartAdditions      int       `json:"cart_additions"`
	CartRemovals       int       `json:"cart_removals"`
	CartUpdates        int       `json:"cart_updates"`
	CartProductIDs     []string  `json:"cart_product_ids"`
	CheckoutStartedAt  time.Time `json:"checkout_started_at"`
	CheckoutExits      int       `json:"checkout_exits"`
	LastProductViewAt  time.Time `json:"last_product_view_at"`
	LastCartChangeAt   time.Time `json:"last_cart_change_at"`
	RiskScore          float64   `json:"risk_score"`
	ModelVersion       string    `json:"model_version"`
	IsHoldout          bool      `json:"is_holdout"`
	InterventionCount  int       `json:"intervention_count"`
	InterventionTypes  []string  `json:"intervention_types"`
	LastInterventionAt time.Time `json:"last_intervention_at"`
	DismissedTypes     []string  `json:"dismissed_types"`
}

func NewState(sessionID, anonymousUserID string) *State {
	return &State{
		SessionID:         sessionID,
		AnonymousUserID:   anonymousUserID,
		Status:            StatusActive,
		ViewedProductIDs:  []string{},
		CartProductIDs:    []string{},
		InterventionTypes: []string{},
		DismissedTypes:    []string{},
	}
}

func (s *State) Apply(event events.Event) {
	s.TotalEvents++
	if s.StartedAt.IsZero() {
		s.StartedAt = event.Timestamp
	}
	s.LastEventAt = event.Timestamp
	s.LastEventType = event.EventType

	if events.IsActivity(event.EventType) {
		s.EventCount++
		s.LastActivityAt = event.Timestamp
	}

	switch event.EventType {
	case events.PageView:
		s.PageViews++
	case events.ProductView:
		s.ProductsViewed++
		s.rememberProduct(event.ProductID)
		s.LastProductViewAt = event.Timestamp
	case events.ProductClick:
		s.ClickCount++
	case events.Search:
		s.SearchCount++
	case events.AddToCart:
		s.CartAdditions++
		s.changeCart(event)
		s.rememberCartProduct(event.ProductID)
	case events.RemoveFromCart:
		s.CartRemovals++
		s.changeCart(event)
		s.forgetCartProduct(event.ProductID)
	case events.CartUpdate:
		s.CartUpdates++
		s.changeCart(event)
	case events.CheckoutStart:
		if s.CheckoutStartedAt.IsZero() {
			s.CheckoutStartedAt = event.Timestamp
		}
		s.setCartTotals(event)
	case events.CheckoutExit:
		s.CheckoutExits++
	case events.Purchase:
		s.Status = StatusConverted
		s.setCartTotals(event)
	case events.Idle:
		s.IdleCount++
	case events.ExitIntent:
		s.ExitIntents++
	case events.InterventionDismissed:
		s.rememberDismissed(event)
	}
}

func (s *State) rememberDismissed(event events.Event) {
	interventionType, ok := events.MetadataString(event.Metadata, "intervention_type")
	if ok && !slices.Contains(s.DismissedTypes, interventionType) {
		s.DismissedTypes = append(s.DismissedTypes, interventionType)
	}
}

func (s *State) changeCart(event events.Event) {
	s.setCartTotals(event)
	s.LastCartChangeAt = event.Timestamp
}

func (s *State) setCartTotals(event events.Event) {
	if items, ok := events.MetadataInt(event.Metadata, "cart_items"); ok {
		s.CartItems = items
	}
	if value, ok := events.MetadataInt(event.Metadata, "cart_value"); ok {
		s.CartValue = value
	}
}

func (s *State) RecordIntervention(interventionType string) {
	s.InterventionCount++
	s.InterventionTypes = append(s.InterventionTypes, interventionType)
	s.LastInterventionAt = s.LastEventAt
}

func (s *State) Stage() string {
	switch {
	case !s.CheckoutStartedAt.IsZero() && s.CartItems > 0:
		return "checkout"
	case s.CartItems > 0:
		return "cart"
	default:
		return "browse"
	}
}

func (s *State) Behaviour() string {
	switch {
	case s.ProductsViewed >= comparingViews || s.SearchCount >= comparingSearches:
		return "comparing"
	case s.IdleCount > 0 || s.CartRemovals > 0 || s.CheckoutExits > 0:
		return "hesitating"
	default:
		return "direct"
	}
}

func (s *State) rememberCartProduct(productID string) {
	if productID == "" || slices.Contains(s.CartProductIDs, productID) {
		return
	}
	s.CartProductIDs = append(s.CartProductIDs, productID)
	if len(s.CartProductIDs) > maxCartProducts {
		s.CartProductIDs = s.CartProductIDs[1:]
	}
}

func (s *State) forgetCartProduct(productID string) {
	s.CartProductIDs = slices.DeleteFunc(s.CartProductIDs, func(id string) bool {
		return id == productID
	})
}

func (s *State) rememberProduct(productID string) {
	s.ViewedProductIDs = slices.DeleteFunc(s.ViewedProductIDs, func(id string) bool {
		return id == productID
	})
	s.ViewedProductIDs = append(s.ViewedProductIDs, productID)
	if len(s.ViewedProductIDs) > maxViewedProducts {
		s.ViewedProductIDs = s.ViewedProductIDs[1:]
	}
}
