package ingest

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"slices"
	"time"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/messaging"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/shop"
	"mira-stream/api/internal/sites"
)

const addOnSuggestions = 3

type InterventionPayload struct {
	InterventionID string `json:"intervention_id"`
	Type           string `json:"type"`
	Priority       string `json:"priority"`
	Channel        string `json:"channel"`
	policy.Message
	Products []policy.ProductCard `json:"products"`
	Coupon   *policy.CouponOffer  `json:"coupon"`
}

func (s *Service) decideIntervention(ctx context.Context, state *sessions.State, prediction inference.Prediction, trigger string, now time.Time) *InterventionPayload {
	site, ok := s.sites.Get(state.SiteID)
	if !ok {
		return nil
	}
	priority, reason, ok := policy.Screen(state, prediction, trigger, s.policyConfig(site, state, prediction))
	if !ok {
		return nil
	}
	input := policy.Input{
		State:       state,
		Prediction:  prediction,
		Trigger:     trigger,
		Settings:    site.Settings,
		Facts:       s.facts(ctx, site, state, now),
		Comparisons: s.learning.Comparisons(site.SiteID),
	}
	decision := policy.Choose(input, priority, reason, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	if !decision.Intervene {
		return nil
	}

	interventionID := ids.New("int_")
	var coupon *policy.CouponOffer
	if decision.Type == events.InterventionCoupon && !state.IsHoldout {
		issued, err := s.shop.IssueCoupon(ctx, shopperOf(state), interventionID, site.Settings.Coupon, now)
		if err != nil {
			slog.Error("could not issue a coupon", "session_id", state.SessionID, "error", err)
			return nil
		}
		offer := policy.CouponOffer(issued)
		coupon = &offer
	}

	metrics.Interventions.Add(1)
	state.RecordIntervention(decision.Type)
	channel := site.Settings.Channel(decision.Type)
	s.publishDecision(interventionID, input, decision, channel, now)

	if state.IsHoldout || decision.Type == events.InterventionNone {
		return nil
	}
	message, products := policy.BuildMessage(decision.Type, input, coupon)
	if products == nil {
		products = []policy.ProductCard{}
	}
	return &InterventionPayload{
		InterventionID: interventionID,
		Type:           decision.Type,
		Priority:       decision.Priority,
		Channel:        channel,
		Message:        message,
		Products:       products,
		Coupon:         coupon,
	}
}

func (s *Service) policyConfig(site sites.Site, state *sessions.State, prediction inference.Prediction) policy.Config {
	if site.Settings.DemoMode {
		return policy.DemoConfig()
	}
	cfg := s.policy
	if thresholds := s.models.For(state.AssignedModel).Thresholds(); thresholds != nil && !prediction.UsedFallback {
		cfg.LowThreshold, cfg.MediumThreshold, cfg.HighThreshold = thresholds.Low, thresholds.Medium, thresholds.High
	}
	return cfg
}

func (s *Service) publishDecision(interventionID string, input policy.Input, decision policy.Decision, channel string, now time.Time) {
	messaging.Publish(s.nats, messaging.SubjectInterventions, messaging.Intervention{
		Kind:           messaging.InterventionCreated,
		InterventionID: interventionID,
		SessionID:      input.State.SessionID,
		SiteID:         input.State.SiteID,
		At:             now,
		Type:           decision.Type,
		Priority:       decision.Priority,
		Reason:         decision.Reason,
		RiskScore:      input.Prediction.Score,
		ModelVersion:   input.Prediction.ModelVersion,
		Holdout:        input.State.IsHoldout,
		TriggerEvent:   input.Trigger,
		Eligible:       decision.Eligible,
		Propensity:     decision.Propensity,
		Selection:      decision.Selection,
		Segment:        decision.Segment,
		Channel:        channel,
		CartValue:      input.State.CartValue,
	})
}

func (s *Service) facts(ctx context.Context, site sites.Site, state *sessions.State, now time.Time) policy.Facts {
	var facts policy.Facts
	if site.SiteID == sites.DemoSiteID {
		estimate := shop.EstimateDelivery(now)
		facts.FreeShippingThreshold = s.storeSettings.FreeShippingThreshold
		facts.Delivery = &policy.Delivery{Label: estimate.Label, OrderWithin: estimate.OrderWithin()}
		facts.StoreTrust = s.storeSettings.TrustLine()
	}

	if gap := facts.FreeShippingThreshold - state.CartValue; state.CartItems > 0 && gap > 0 {
		facts.AddOns = cards(s.catalog.AddOns(site.SiteID, gap, state.CartProductIDs, addOnSuggestions))
	}
	focus := append(slices.Clone(state.ViewedProductIDs), state.CartProductIDs...)
	if from, to, ok := s.catalog.CheaperAlternative(site.SiteID, focus); ok && !slices.Contains(state.CartProductIDs, to.ProductID) {
		facts.Cheaper = &policy.Swap{From: card(from), To: card(to)}
	}
	if product, ok := s.catalog.LowStock(site.SiteID, focus); ok {
		lowStock := card(product)
		facts.LowStock = &lowStock
	}
	if product, carts, ok := s.catalog.Popular(site.SiteID, focus); ok {
		facts.Popular = &policy.Popularity{Product: card(product), Carts: carts}
	}

	coupon := site.Settings.Coupon
	if site.Settings.ActionEnabled(events.InterventionCoupon) && state.CartValue >= coupon.MinCart {
		ready, err := s.shop.CouponReady(ctx, shopperOf(state), coupon, now)
		if err != nil {
			slog.Warn("could not check the coupon budget", "session_id", state.SessionID, "error", err)
		}
		facts.CouponReady = ready && err == nil
	}
	return facts
}

func shopperOf(state *sessions.State) shop.Shopper {
	return shop.Shopper{SiteID: state.SiteID, SessionID: state.SessionID, AnonymousUserID: state.AnonymousUserID}
}

func card(product shop.Product) policy.ProductCard {
	return policy.ProductCard{
		ProductID: product.ProductID,
		Name:      product.Name,
		Category:  product.Category,
		Price:     product.Price,
		Stock:     product.Stock,
	}
}

func cards(products []shop.Product) []policy.ProductCard {
	list := make([]policy.ProductCard, len(products))
	for i, product := range products {
		list[i] = card(product)
	}
	return list
}

func (s *Service) publishOutcomes(batch []events.Event, now time.Time) {
	for _, event := range batch {
		outcome, isOutcome := events.InterventionOutcome(event.EventType)
		if !isOutcome {
			continue
		}
		interventionID, _ := events.MetadataString(event.Metadata, "intervention_id")
		messaging.Publish(s.nats, messaging.SubjectInterventions, messaging.Intervention{
			Kind:           messaging.InterventionOutcome,
			InterventionID: interventionID,
			At:             now,
			Outcome:        outcome,
		})
	}
}
