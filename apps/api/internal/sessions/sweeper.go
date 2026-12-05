package sessions

import (
	"context"
	"log/slog"
	"time"

	"mira-stream/api/internal/sites"
)

type Sweeper struct {
	Repo          *Repository
	Store         *Store
	InactiveAfter time.Duration
	EndGrace      time.Duration
	Notify        func(ctx context.Context, siteID, event string, data any)
	Cleanup       func(ctx context.Context, now time.Time) (int64, error)
}

func (s Sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.closeInactiveSessions(ctx)
			if removed, err := s.Cleanup(ctx, time.Now()); err != nil {
				slog.Warn("could not delete expired saved carts", "error", err)
			} else if removed > 0 {
				slog.Info("deleted expired saved carts", "count", removed)
			}
		}
	}
}

func (s Sweeper) closeInactiveSessions(ctx context.Context) {
	closed, err := s.Repo.CloseInactive(ctx, s.InactiveAfter, s.EndGrace)
	if err != nil {
		slog.Error("could not close inactive sessions", "error", err)
		return
	}
	if len(closed) == 0 {
		return
	}

	slog.Info("closed inactive sessions", "count", len(closed))
	sessionIDs := make([]string, len(closed))
	for i, session := range closed {
		sessionIDs[i] = session.SessionID
		if session.CartValue > 0 {
			s.Notify(ctx, session.SiteID, sites.WebhookSessionAbandoned, abandonedPayload(session))
		}
	}
	if err := s.Store.Delete(ctx, sessionIDs...); err != nil {
		slog.Warn("could not remove closed sessions from valkey", "error", err)
	}
}

func abandonedPayload(session ClosedSession) map[string]any {
	payload := map[string]any{
		"session_id":   session.SessionID,
		"cart_value":   session.CartValue,
		"abandoned_at": session.EndedAt,
	}
	if session.SavedCartToken != "" {
		savedCart := map[string]any{"restore_path": "/cart/restore/" + session.SavedCartToken}
		if session.SavedCartEmail != "" {
			savedCart["email"] = session.SavedCartEmail
		}
		payload["saved_cart"] = savedCart
	}
	return payload
}
