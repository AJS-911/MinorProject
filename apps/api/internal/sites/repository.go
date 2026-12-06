package sites

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/ids"
)

var (
	ErrSiteNotFound = errors.New("site not found")
	ErrSiteExists   = errors.New("a site with this name already exists")
)

const siteColumns = "site_id, name, site_key, allowed_origins, settings, webhook_url, webhook_secret, created_at"

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context) ([]Site, error) {
	rows, err := r.db.Query(ctx, "SELECT "+siteColumns+" FROM sites ORDER BY created_at, site_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Site
	for rows.Next() {
		site, err := scanSite(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, site)
	}
	return list, rows.Err()
}

func (r *Repository) EnsureDemo(ctx context.Context, settings Settings, origins []string, webhookURL, webhookSecret string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO sites (site_id, name, site_key, allowed_origins, settings, webhook_url, webhook_secret)
		VALUES ($1, 'MIRA Store', $2, $3, $4, $5, $6)
		ON CONFLICT (site_id) DO UPDATE SET
			allowed_origins = EXCLUDED.allowed_origins,
			settings = CASE WHEN sites.settings = '{}'::jsonb THEN EXCLUDED.settings ELSE sites.settings END,
			webhook_url = CASE WHEN EXCLUDED.webhook_url <> '' THEN EXCLUDED.webhook_url ELSE sites.webhook_url END,
			webhook_secret = CASE WHEN EXCLUDED.webhook_secret <> '' THEN EXCLUDED.webhook_secret ELSE sites.webhook_secret END`,
		DemoSiteID, DemoSiteKey, origins, settings, webhookURL, webhookSecret)
	return err
}

func (r *Repository) Create(ctx context.Context, name string, origins []string) (Site, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO sites (site_id, name, site_key, allowed_origins, settings)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+siteColumns,
		SlugFor(name), name, ids.New("pk_"), origins, DefaultSettings())
	site, err := scanSite(row)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return site, ErrSiteExists
	}
	return site, err
}

func (r *Repository) Update(ctx context.Context, siteID, name string, origins []string, settings Settings, webhookURL string) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE sites SET name = $2, allowed_origins = $3, settings = $4, webhook_url = $5
		WHERE site_id = $1`,
		siteID, name, origins, settings, webhookURL)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSiteNotFound
	}
	return err
}

func (r *Repository) RestartLearning(ctx context.Context, siteID string, now time.Time) error {
	tag, err := r.db.Exec(ctx, "UPDATE sites SET settings = jsonb_set(settings, '{learning_since}', to_jsonb($2::text)) WHERE site_id = $1",
		siteID, now.UTC().Format(time.RFC3339))
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSiteNotFound
	}
	return err
}

func (r *Repository) SetModels(ctx context.Context, siteID string, models ModelSettings) error {
	tag, err := r.db.Exec(ctx, "UPDATE sites SET settings = jsonb_set(settings, '{models}', $2::jsonb) WHERE site_id = $1",
		siteID, models)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSiteNotFound
	}
	return err
}

func (r *Repository) RotateWebhookSecret(ctx context.Context, siteID string) (string, error) {
	secret := ids.NewSecret("whsec_")
	tag, err := r.db.Exec(ctx, "UPDATE sites SET webhook_secret = $2 WHERE site_id = $1", siteID, secret)
	if err == nil && tag.RowsAffected() == 0 {
		return "", ErrSiteNotFound
	}
	return secret, err
}

func scanSite(row pgx.Row) (Site, error) {
	var site Site
	var settings []byte
	err := row.Scan(&site.SiteID, &site.Name, &site.SiteKey, &site.AllowedOrigins, &settings,
		&site.WebhookURL, &site.WebhookSecret, &site.CreatedAt)
	if err != nil {
		return site, err
	}

	site.Settings = DefaultSettings()
	if err := json.Unmarshal(settings, &site.Settings); err != nil {
		return site, err
	}
	site.HasWebhookSecret = site.WebhookSecret != ""
	return site, nil
}
