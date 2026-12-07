package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mira-stream/api/internal/ids"
	"mira-stream/api/internal/sites"
)

const (
	SignatureHeader = "X-Mira-Signature"
	EventHeader     = "X-Mira-Event"
	maxAttempts     = 5
	batchSize       = 20
	requestTimeout  = 5 * time.Second
)

var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

type Envelope struct {
	DeliveryID string    `json:"delivery_id"`
	Event      string    `json:"event"`
	SiteID     string    `json:"site_id"`
	CreatedAt  time.Time `json:"created_at"`
	Data       any       `json:"data"`
}

type Delivery struct {
	DeliveryID     string     `json:"delivery_id"`
	Event          string     `json:"event"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	ResponseStatus int        `json:"response_status"`
	LastError      string     `json:"last_error"`
	CreatedAt      time.Time  `json:"created_at"`
	DeliveredAt    *time.Time `json:"delivered_at"`
}

type Outbox struct {
	db     *pgxpool.Pool
	sites  *sites.Registry
	client *http.Client
}

func NewOutbox(db *pgxpool.Pool, registry *sites.Registry) *Outbox {
	return &Outbox{db: db, sites: registry, client: &http.Client{Timeout: requestTimeout}}
}

func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(body)
	return "t=" + strconv.FormatInt(timestamp, 10) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func (o *Outbox) Enqueue(ctx context.Context, siteID, event string, data any) {
	site, ok := o.sites.Get(siteID)
	if !ok || !site.Subscribes(event) {
		return
	}

	envelope := Envelope{DeliveryID: ids.New("whd_"), Event: event, SiteID: siteID, CreatedAt: time.Now().UTC(), Data: data}
	_, err := o.db.Exec(ctx, `
		INSERT INTO webhook_deliveries (delivery_id, site_id, event, payload) VALUES ($1, $2, $3, $4)`,
		envelope.DeliveryID, siteID, event, envelope)
	if err != nil {
		slog.Error("could not queue a webhook", "site_id", siteID, "event", event, "error", err)
	}
}

func (o *Outbox) Recent(ctx context.Context, siteID string, limit int) ([]Delivery, error) {
	rows, err := o.db.Query(ctx, `
		SELECT delivery_id, event, status, attempts, response_status, last_error, created_at, delivered_at
		FROM webhook_deliveries WHERE site_id = $1
		ORDER BY created_at DESC LIMIT $2`, siteID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Delivery])
}

func (o *Outbox) Run(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := o.deliverDue(ctx); err != nil {
				slog.Warn("could not deliver webhooks", "error", err)
			}
		}
	}
}

func (o *Outbox) deliverDue(ctx context.Context) error {
	rows, err := o.db.Query(ctx, `
		UPDATE webhook_deliveries SET next_attempt_at = now() + interval '5 minutes'
		WHERE delivery_id IN (
			SELECT delivery_id FROM webhook_deliveries
			WHERE status = 'pending' AND next_attempt_at <= now()
			ORDER BY next_attempt_at LIMIT $1
			FOR UPDATE SKIP LOCKED)
		RETURNING delivery_id, site_id, event, payload::text, attempts`, batchSize)
	if err != nil {
		return err
	}

	type pending struct {
		id, siteID, event, payload string
		attempts                   int
	}
	var due []pending
	var item pending
	_, err = pgx.ForEachRow(rows, []any{&item.id, &item.siteID, &item.event, &item.payload, &item.attempts}, func() error {
		due = append(due, item)
		return nil
	})
	if err != nil {
		return err
	}

	for _, delivery := range due {
		status, sendErr := o.send(ctx, delivery.siteID, delivery.event, []byte(delivery.payload))
		if err := o.recordAttempt(ctx, delivery.id, delivery.attempts+1, status, sendErr); err != nil {
			return err
		}
	}
	return nil
}

func (o *Outbox) send(ctx context.Context, siteID, event string, body []byte) (int, error) {
	site, ok := o.sites.Get(siteID)
	if !ok || site.WebhookURL == "" || site.WebhookSecret == "" {
		return 0, errors.New("the site has no webhook URL or secret")
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, site.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "MIRA-Stream-Webhooks/1.0")
	request.Header.Set(EventHeader, event)
	request.Header.Set(SignatureHeader, Sign(site.WebhookSecret, time.Now().Unix(), body))

	response, err := o.client.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	io.Copy(io.Discard, io.LimitReader(response.Body, 64*1024))

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return response.StatusCode, errors.New("the endpoint answered " + response.Status)
	}
	return response.StatusCode, nil
}

func (o *Outbox) recordAttempt(ctx context.Context, deliveryID string, attempts, status int, sendErr error) error {
	if sendErr == nil {
		_, err := o.db.Exec(ctx, `
			UPDATE webhook_deliveries SET status = 'delivered', attempts = $2, response_status = $3, last_error = '',
				delivered_at = now()
			WHERE delivery_id = $1`, deliveryID, attempts, status)
		return err
	}

	nextStatus, delay := "failed", time.Duration(0)
	if attempts < maxAttempts {
		nextStatus, delay = "pending", retryDelays[attempts-1]
	}
	_, err := o.db.Exec(ctx, `
		UPDATE webhook_deliveries SET status = $2, attempts = $3, response_status = $4, last_error = $5,
			next_attempt_at = now() + make_interval(secs => $6)
		WHERE delivery_id = $1`, deliveryID, nextStatus, attempts, status, truncate(sendErr.Error(), 300), delay.Seconds())
	return err
}

func truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "")
}
