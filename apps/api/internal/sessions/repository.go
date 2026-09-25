package sessions

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/events"
)

var ErrSessionNotFound = errors.New("session not found")

type SessionRow struct {
	Status          string
	AnonymousUserID string
	IsHoldout       bool
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, state *State, now time.Time) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sessions (session_id, anonymous_user_id, started_at, last_seen_at, status, is_holdout)
		VALUES ($1, $2, $3, $3, 'active', $4)`,
		state.SessionID, state.AnonymousUserID, now, state.IsHoldout)
	return err
}

func (r *Repository) Find(ctx context.Context, sessionID string) (SessionRow, error) {
	var row SessionRow
	err := r.db.QueryRow(ctx,
		"SELECT status, anonymous_user_id, is_holdout FROM sessions WHERE session_id = $1",
		sessionID).Scan(&row.Status, &row.AnonymousUserID, &row.IsHoldout)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrSessionNotFound
	}
	return row, err
}

func (r *Repository) InterventionCount(ctx context.Context, sessionID string) (int, error) {
	var count int
	err := r.db.QueryRow(ctx,
		"SELECT count(*) FROM interventions WHERE session_id = $1", sessionID).Scan(&count)
	return count, err
}

func (r *Repository) Events(ctx context.Context, sessionID string) ([]events.Event, error) {
	rows, err := r.db.Query(ctx, `
		SELECT event_id, session_id, event_type, event_time, page, product_id, metadata
		FROM events WHERE session_id = $1
		ORDER BY event_time, received_at`, sessionID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[events.Event])
}

func (r *Repository) CloseInactive(ctx context.Context, inactiveAfter, endGrace time.Duration) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		UPDATE sessions SET status = 'abandoned', ended_at = last_seen_at
		WHERE status = 'active'
		  AND (last_seen_at < now() - make_interval(secs => $1)
		   OR (last_event_type = 'SESSION_END' AND last_seen_at < now() - make_interval(secs => $2)))
		RETURNING session_id`,
		inactiveAfter.Seconds(), endGrace.Seconds())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
