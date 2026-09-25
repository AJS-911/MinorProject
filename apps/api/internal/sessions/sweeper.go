package sessions

import (
	"context"
	"log/slog"
	"time"
)

func RunSweeper(ctx context.Context, repo *Repository, store *Store, inactiveAfter, endGrace time.Duration) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			closeInactiveSessions(ctx, repo, store, inactiveAfter, endGrace)
		}
	}
}

func closeInactiveSessions(ctx context.Context, repo *Repository, store *Store, inactiveAfter, endGrace time.Duration) {
	closedIDs, err := repo.CloseInactive(ctx, inactiveAfter, endGrace)
	if err != nil {
		slog.Error("could not close inactive sessions", "error", err)
		return
	}
	if len(closedIDs) == 0 {
		return
	}

	slog.Info("closed inactive sessions", "count", len(closedIDs))
	if err := store.Delete(ctx, closedIDs...); err != nil {
		slog.Warn("could not remove closed sessions from valkey", "error", err)
	}
}
