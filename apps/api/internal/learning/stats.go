package learning

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/policy"
)

const outcomesQuery = `
	SELECT s.site_id, i.segment, i.type, count(*)::int, (count(*) FILTER (WHERE s.status = 'converted'))::int
	FROM interventions i JOIN sessions s ON s.session_id = i.session_id
	WHERE NOT i.holdout AND i.shown AND i.segment <> '' AND s.status IN ('converted', 'abandoned')
	GROUP BY 1, 2, 3`

type Stats struct {
	db   *pgxpool.Pool
	mu   sync.RWMutex
	arms map[string]policy.Arms
}

func NewStats(db *pgxpool.Pool) *Stats {
	return &Stats{db: db, arms: map[string]policy.Arms{}}
}

func (s *Stats) Refresh(ctx context.Context) error {
	rows, err := s.db.Query(ctx, outcomesQuery)
	if err != nil {
		return err
	}

	arms := map[string]policy.Arms{}
	var siteID, segment, interventionType string
	var arm policy.Arm
	_, err = pgx.ForEachRow(rows, []any{&siteID, &segment, &interventionType, &arm.Decisions, &arm.Conversions}, func() error {
		if arms[siteID] == nil {
			arms[siteID] = policy.Arms{}
		}
		arms[siteID][policy.ArmKey(segment, interventionType)] = arm
		return nil
	})
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.arms = arms
	s.mu.Unlock()
	return nil
}

func (s *Stats) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Refresh(ctx); err != nil {
				slog.Warn("could not refresh intervention outcomes", "error", err)
			}
		}
	}
}

func (s *Stats) Arms(siteID string) policy.Arms {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.arms[siteID]
}
