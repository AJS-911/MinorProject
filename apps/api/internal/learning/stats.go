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

const (
	riskBands         = 10
	expectedDecisions = 20
)

const comparisonsQuery = `
	WITH decisions AS (
		SELECT s.site_id, i.segment, i.eligible, i.type, i.selection, i.propensity::float8 AS propensity,
			(s.status = 'converted')::int::float8 AS purchased,
			least(floor(i.risk_score * $4::int)::int, $4::int - 1) AS band, i.trigger_event
		FROM interventions i
		JOIN sessions s ON s.session_id = i.session_id
		JOIN sites st ON st.site_id = s.site_id
		WHERE NOT i.holdout AND (i.shown OR i.type = $2) AND i.segment <> ''
		  AND s.status IN ('converted', 'abandoned')
		  AND i.created_at < now() - make_interval(secs => $1)
		  AND i.created_at >= coalesce(nullif(st.settings->>'learning_since', '')::timestamptz, '-infinity'::timestamptz)
	), expected AS (
		SELECT site_id, band, trigger_event,
			(sum(purchased) + $5::float8 * sum(sum(purchased)) OVER site / sum(count(*)) OVER site) / (count(*) + $5::float8) AS rate
		FROM decisions
		GROUP BY site_id, band, trigger_event
		WINDOW site AS (PARTITION BY site_id)
	)
	SELECT d.site_id, d.segment, d.eligible->>0, d.type, other, d.selection, d.propensity > 0.5, count(*)::int,
		sum(1 / d.propensity), sum(1 / (d.propensity * d.propensity)), sum(d.purchased / d.propensity),
		sum(e.rate / d.propensity), sum((d.purchased - e.rate) * (d.purchased - e.rate) / d.propensity)
	FROM decisions d
	JOIN expected e USING (site_id, band, trigger_event)
	CROSS JOIN LATERAL jsonb_array_elements_text(d.eligible) AS other
	WHERE d.selection <> $3 AND d.propensity > 0 AND other <> d.type
	GROUP BY 1, 2, 3, 4, 5, 6, 7`

type Stats struct {
	db          *pgxpool.Pool
	delay       time.Duration
	mu          sync.RWMutex
	comparisons map[string]policy.Comparisons
}

type group struct {
	siteID    string
	segment   string
	chosen    string
	other     string
	selection string
	main      bool
}

type situation struct {
	siteID string
	pair   policy.Pair
}

func NewStats(db *pgxpool.Pool, delay time.Duration) *Stats {
	return &Stats{db: db, delay: delay, comparisons: map[string]policy.Comparisons{}}
}

func (s *Stats) Refresh(ctx context.Context) error {
	rows, err := s.db.Query(ctx, comparisonsQuery, s.delay.Seconds(), events.InterventionNone, sites.SelectionRules, riskBands, float64(expectedDecisions))
	if err != nil {
		return err
	}

	groups := map[group]policy.Sums{}
	rulesChoices := map[situation]bool{}
	var key group
	var rules string
	var sums policy.Sums
	scan := []any{&key.siteID, &key.segment, &rules, &key.chosen, &key.other, &key.selection, &key.main,
		&sums.Decisions, &sums.Weight, &sums.WeightSquares, &sums.Purchases, &sums.Expected, &sums.Squares}
	_, err = pgx.ForEachRow(rows, scan, func() error {
		groups[key] = groups[key].Plus(sums)
		for _, alternative := range []string{key.chosen, key.other} {
			if alternative != rules {
				rulesChoices[situation{siteID: key.siteID, pair: policy.Pair{Segment: key.segment, Rules: rules, Alternative: alternative}}] = true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	comparisons := map[string]policy.Comparisons{}
	for key, sums := range groups {
		if comparisons[key.siteID] == nil {
			comparisons[key.siteID] = policy.Comparisons{}
		}
		evidence := sums.Evidence()
		chosenFirst := policy.Pair{Segment: key.segment, Rules: key.chosen, Alternative: key.other}
		comparison := comparisons[key.siteID][chosenFirst]
		comparison.Rules = comparison.Rules.Plus(evidence)
		comparisons[key.siteID][chosenFirst] = comparison

		otherFirst := policy.Pair{Segment: key.segment, Rules: key.other, Alternative: key.chosen}
		comparison = comparisons[key.siteID][otherFirst]
		comparison.Alternative = comparison.Alternative.Plus(evidence)
		comparisons[key.siteID][otherFirst] = comparison
	}
	for choice := range rulesChoices {
		comparison := comparisons[choice.siteID][choice.pair]
		comparison.RulesChoice = true
		comparisons[choice.siteID][choice.pair] = comparison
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
