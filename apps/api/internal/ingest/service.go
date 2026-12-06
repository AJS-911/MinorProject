package ingest

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"

	"mira-stream/api/internal/auth"
	"mira-stream/api/internal/cache"
	"mira-stream/api/internal/events"
	"mira-stream/api/internal/features"
	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/inference"
	"mira-stream/api/internal/learning"
	"mira-stream/api/internal/messaging"
	"mira-stream/api/internal/metrics"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/sessions"
	"mira-stream/api/internal/shop"
	"mira-stream/api/internal/sites"
)

var (
	ErrSessionClosed    = errors.New("session is closed")
	ErrUnknownSite      = errors.New("unknown site key")
	ErrOriginNotAllowed = errors.New("this origin is not allowed for the site")
)

type SessionInfo struct {
	SessionID string    `json:"session_id"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type BatchResult struct {
	Accepted     int                  `json:"accepted"`
	Duplicates   int                  `json:"duplicates"`
	Intervention *InterventionPayload `json:"intervention"`
}

type Service struct {
	store          *sessions.Store
	repo           *sessions.Repository
	valkey         *redis.Client
	nats           *nats.Conn
	tokens         *auth.Manager
	models         *inference.Models
	policy         policy.Config
	holdoutPercent int
	sites          *sites.Registry
	catalog        *shop.Catalog
	shop           *shop.Repository
	storeSettings  shop.StoreSettings
	learning       *learning.Stats
}

type Dependencies struct {
	Store          *sessions.Store
	Repo           *sessions.Repository
	Valkey         *redis.Client
	NATS           *nats.Conn
	Tokens         *auth.Manager
	Models         *inference.Models
	Policy         policy.Config
	HoldoutPercent int
	Sites          *sites.Registry
	Catalog        *shop.Catalog
	Shop           *shop.Repository
	StoreSettings  shop.StoreSettings
	Learning       *learning.Stats
}

func NewService(deps Dependencies) *Service {
	return &Service{
		store:          deps.Store,
		repo:           deps.Repo,
		valkey:         deps.Valkey,
		nats:           deps.NATS,
		tokens:         deps.Tokens,
		models:         deps.Models,
		policy:         deps.Policy,
		holdoutPercent: deps.HoldoutPercent,
		sites:          deps.Sites,
		catalog:        deps.Catalog,
		shop:           deps.Shop,
		storeSettings:  deps.StoreSettings,
		learning:       deps.Learning,
	}
}

func (s *Service) CreateSession(ctx context.Context, anonymousUserID, siteKey, origin string) (SessionInfo, error) {
	site, err := s.siteFor(siteKey, origin)
	if err != nil {
		return SessionInfo{}, err
	}

	holdoutPercent := s.holdoutPercent
	if site.Settings.DemoMode {
		holdoutPercent = 0
	}
	state := sessions.NewState(ids.New("sess_"), anonymousUserID)
	state.SiteID = site.SiteID
	state.IsHoldout = rand.IntN(100) < holdoutPercent
	state.AssignedModel = s.assignModel(site)

	if err := s.repo.Create(ctx, state, time.Now()); err != nil {
		return SessionInfo{}, err
	}
	if err := s.store.Save(ctx, state); err != nil {
		slog.Warn("could not cache the new session", "session_id", state.SessionID, "error", err)
	}

	token, expiresAt, err := s.tokens.IssueSessionToken(state.SessionID)
	if err != nil {
		return SessionInfo{}, err
	}
	return SessionInfo{SessionID: state.SessionID, Token: token, ExpiresAt: expiresAt}, nil
}

func (s *Service) ProcessBatch(ctx context.Context, sessionID string, batch events.Batch) (BatchResult, error) {
	state, err := s.loadState(ctx, sessionID)
	if err != nil {
		return BatchResult{}, err
	}
	if state.Status != sessions.StatusActive {
		return BatchResult{}, ErrSessionClosed
	}

	newEvents := s.filterNewEvents(ctx, batch.Events)
	result := BatchResult{Accepted: len(newEvents), Duplicates: len(batch.Events) - len(newEvents)}
	if len(newEvents) == 0 {
		return result, nil
	}

	slices.SortFunc(newEvents, func(a, b events.Event) int {
		return a.Timestamp.Compare(b.Timestamp)
	})
	for _, event := range newEvents {
		state.Apply(event)
	}

	now := time.Now()
	messaging.Publish(s.nats, messaging.SubjectRawEvents, messaging.RawEvents{ReceivedAt: now, Events: newEvents})
	s.publishOutcomes(newEvents, now)

	if trigger, found := lastModelEvent(newEvents); found && state.Status == sessions.StatusActive {
		prediction := s.predictRisk(state, trigger, now)
		if !pageIsClosing(newEvents) {
			result.Intervention = s.decideIntervention(ctx, state, prediction, trigger.EventType, now)
		}
	}

	if err := s.store.Save(ctx, state); err != nil {
		slog.Warn("could not save session state", "session_id", sessionID, "error", err)
	}

	messaging.Publish(s.nats, messaging.SubjectSessions, messaging.SessionSnapshot{
		SessionID:     sessionID,
		Status:        state.Status,
		TotalEvents:   state.TotalEvents,
		CartValue:     state.CartValue,
		LastEventType: state.LastEventType,
		LastSeenAt:    now,
	})

	return result, nil
}

func (s *Service) assignModel(site sites.Site) string {
	models := site.Settings.Models
	if owner, ok := s.models.SiteOf(models.Challenger); ok && owner == site.SiteID && rand.IntN(100) < models.ChallengerPercent {
		return models.Challenger
	}
	if owner, ok := s.models.SiteOf(models.Active); ok && owner == site.SiteID {
		return models.Active
	}
	return ""
}

func (s *Service) predictRisk(state *sessions.State, trigger events.Event, now time.Time) inference.Prediction {
	prediction := s.models.For(state.AssignedModel).Predict(features.Extract(state))
	state.RiskScore = prediction.Score
	state.ModelVersion = prediction.ModelVersion

	messaging.Publish(s.nats, messaging.SubjectPredictions, messaging.Prediction{
		PredictionID: ids.New("pred_"),
		SessionID:    state.SessionID,
		CreatedAt:    now,
		TriggerTime:  state.LastEventAt,
		TriggerEvent: trigger.EventType,
		RiskScore:    prediction.Score,
		ModelVersion: prediction.ModelVersion,
		UsedFallback: prediction.UsedFallback,
		LatencyMs:    prediction.LatencyMs,
	})
	return prediction
}

func lastModelEvent(batch []events.Event) (events.Event, bool) {
	for i := len(batch) - 1; i >= 0; i-- {
		if events.IsModelEvent(batch[i].EventType) {
			return batch[i], true
		}
	}
	return events.Event{}, false
}

func pageIsClosing(batch []events.Event) bool {
	return slices.ContainsFunc(batch, func(event events.Event) bool {
		return event.EventType == events.SessionEnd
	})
}

func (s *Service) loadState(ctx context.Context, sessionID string) (*sessions.State, error) {
	state, found, err := s.store.Get(ctx, sessionID)
	if err != nil {
		slog.Warn("could not read session from valkey, rebuilding it from postgres", "session_id", sessionID, "error", err)
	}
	if found {
		metrics.CacheHits.Add(1)
		return state, nil
	}
	metrics.CacheMisses.Add(1)
	return s.rebuildState(ctx, sessionID)
}

func (s *Service) rebuildState(ctx context.Context, sessionID string) (*sessions.State, error) {
	row, err := s.repo.Find(ctx, sessionID)
	if errors.Is(err, sessions.ErrSessionNotFound) {
		return nil, ErrSessionClosed
	}
	if err != nil {
		return nil, err
	}
	if row.Status != sessions.StatusActive {
		return nil, ErrSessionClosed
	}

	history, err := s.repo.Events(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	interventionTypes, err := s.repo.InterventionTypes(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	state := sessions.NewState(sessionID, row.AnonymousUserID)
	state.SiteID = row.SiteID
	state.IsHoldout = row.IsHoldout
	state.AssignedModel = row.ModelVersion
	for _, event := range history {
		state.Apply(event)
	}
	state.InterventionTypes = append(state.InterventionTypes, interventionTypes...)
	state.InterventionCount = len(interventionTypes)
	return state, nil
}

func (s *Service) siteFor(siteKey, origin string) (sites.Site, error) {
	if siteKey == "" {
		siteKey = sites.DemoSiteKey
	}
	site, ok := s.sites.ByKey(siteKey)
	if !ok {
		return site, ErrUnknownSite
	}
	if origin != "" && !site.AllowsOrigin(origin) {
		return site, ErrOriginNotAllowed
	}
	return site, nil
}

func (s *Service) filterNewEvents(ctx context.Context, batch []events.Event) []events.Event {
	eventIDs := make([]string, len(batch))
	for i, event := range batch {
		eventIDs[i] = event.EventID
	}

	isNew, err := cache.MarkNew(ctx, s.valkey, eventIDs)
	if err != nil {
		slog.Warn("duplicate check is unavailable, accepting all events", "error", err)
		return batch
	}

	var newEvents []events.Event
	for i, event := range batch {
		if isNew[i] {
			newEvents = append(newEvents, event)
		}
	}
	return newEvents
}
