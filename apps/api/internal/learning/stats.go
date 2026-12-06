package learning

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/events"
	"mira-stream/api/internal/policy"
	"mira-stream/api/internal/sites"
)

const comparisonsQuery = `
	SELECT s.site_id, i.segment, i.eligible->>0, alternative, i.type = alternative, count(*)::int,
		sum(1 / i.propensity::float8),
		coalesce(sum(1 / i.propensity::float8) FILTER (WHERE s.status = 'converted'), 0),
		sum(1 / (i.propensity::float8 * i.propensity::float8))
	FROM interventions i
	JOIN sessions s ON s.session_id = i.session_id
	JOIN sites st ON st.site_id = s.site_id
	CROSS JOIN LATERAL jsonb_array_elements_text(i.eligible) AS alternative
	WHERE NOT i.holdout AND (i.shown OR i.type = $2) AND i.segment <> '' AND i.selection <> $3 AND i.propensity > 0
	  AND alternative <> i.eligible->>0 AND i.type IN (i.eligible->>0, alternative)
	  AND s.status IN ('converted', 'abandoned')
	  AND i.created_at < now() - make_interval(secs => $1)
	  AND i.created_at >= coalesce(nullif(st.settings->>'learning_since', '')::timestamptz, '-infinity'::timestamptz)
	GROUP BY 1, 2, 3, 4, 5, i.selection, i.propensity > 0.5`

type Stats struct {
	db          *pgxpool.Pool
	delay       time.Duration
	mu          sync.RWMutex
	comparisons map[string]policy.Comparisons
}

func NewStats(db *pgxpool.Pool, delay time.Duration) *Stats {
	return &Stats{db: db, delay: delay, comparisons: map[string]policy.Comparisons{}}
}

func (s *Stats) Refresh(ctx context.Context) error {
	rows, err := s.db.Query(ctx, comparisonsQuery, s.delay.Seconds(), events.InterventionNone, sites.SelectionRules)
	if err != nil {
		return err
	}

	comparisons := map[string]policy.Comparisons{}
	var siteID string
	var pair policy.Pair
	var chosenAlternative bool
	var decisions int
	var weight, converted, squares float64
	scan := []any{&siteID, &pair.Segment, &pair.Rules, &pair.Alternative, &chosenAlternative, &decisions, &weight, &converted, &squares}
	_, err = pgx.ForEachRow(rows, scan, func() error {
		if comparisons[siteID] == nil {
			comparisons[siteID] = policy.Comparisons{}
		}
		comparison, evidence := comparisons[siteID][pair], policy.Weighted(decisions, weight, converted, squares)
		if chosenAlternative {
			comparison.Alternative = comparison.Alternative.Plus(evidence)
		} else {
			comparison.Rules = comparison.Rules.Plus(evidence)
		}
		comparisons[siteID][pair] = comparison
		return nil
	})
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.comparisons = comparisons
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

func (s *Stats) Comparisons(siteID string) policy.Comparisons {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.comparisons[siteID]
}
