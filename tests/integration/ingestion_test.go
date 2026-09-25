package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestValidBatchIsStoredInValkeyAndPostgres(t *testing.T) {
	session := createSession(t)
	status, result := sendEvents(t, session,
		newEvent(session, "SESSION_START", nil),
		newEvent(session, "PAGE_VIEW", nil),
		cartEvent(session, "ADD_TO_CART", "101", 1, 1999),
	)
	if status != http.StatusOK || result["accepted"] != 3.0 {
		t.Fatalf("expected 3 accepted events, got status %d and %v", status, result)
	}

	stateJSON, err := valkey.Get(context.Background(), "session:"+session.ID).Result()
	if err != nil {
		t.Fatalf("session state missing in valkey: %v", err)
	}
	var state struct {
		CartItems  int `json:"cart_items"`
		EventCount int `json:"event_count"`
	}
	json.Unmarshal([]byte(stateJSON), &state)
	if state.CartItems != 1 || state.EventCount != 3 {
		t.Fatalf("unexpected valkey state %+v", state)
	}

	waitFor(t, 5*time.Second, "events in postgres", func() bool {
		return countRows(t, "SELECT count(*) FROM events WHERE session_id = $1", session.ID) == 3
	})
}

func TestDuplicateBatchIsIgnored(t *testing.T) {
	session := createSession(t)
	events := []map[string]any{newEvent(session, "SESSION_START", nil), newEvent(session, "PAGE_VIEW", nil)}

	sendEvents(t, session, events...)
	status, result := sendEvents(t, session, events...)

	if status != http.StatusOK || result["accepted"] != 0.0 || result["duplicates"] != 2.0 {
		t.Fatalf("expected the second batch to be all duplicates, got %d %v", status, result)
	}
}

func TestGzipBatchIsAccepted(t *testing.T) {
	session := createSession(t)
	body := gzipped(t, batchBody(t, newEvent(session, "SESSION_START", nil)))

	status, data := request(t, http.MethodPost, "/api/v1/events", session.Token, body, map[string]string{"Content-Encoding": "gzip"})
	if status != http.StatusOK {
		t.Fatalf("gzip batch: status %d, body %s", status, data)
	}
}

func TestInvalidRequestsAreRejected(t *testing.T) {
	session := createSession(t)
	other := createSession(t)
	admin := adminToken(t)

	tests := []struct {
		name       string
		token      string
		body       []byte
		wantStatus int
	}{
		{"malformed json", session.Token, []byte("{not json"), http.StatusBadRequest},
		{"unknown event type", session.Token, batchBody(t, newEvent(session, "HACKED", nil)), http.StatusBadRequest},
		{"event for another session", session.Token, batchBody(t, newEvent(other, "PAGE_VIEW", nil)), http.StatusBadRequest},
		{"missing token", "", batchBody(t, newEvent(session, "PAGE_VIEW", nil)), http.StatusUnauthorized},
		{"admin token", admin, batchBody(t, newEvent(session, "PAGE_VIEW", nil)), http.StatusForbidden},
		{"body too large", session.Token, bytes.Repeat([]byte("a"), 70*1024), http.StatusRequestEntityTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, data := request(t, http.MethodPost, "/api/v1/events", tt.token, tt.body, nil)
			if status != tt.wantStatus {
				t.Fatalf("status %d, want %d (body %s)", status, tt.wantStatus, data)
			}
		})
	}
}

func TestEventFloodIsRateLimited(t *testing.T) {
	limit, _ := strconv.Atoi(envOr("RATE_LIMIT_EVENTS_PER_MINUTE", "120"))
	if limit > 500 {
		t.Skipf("RATE_LIMIT_EVENTS_PER_MINUTE is %d, start the API with the default limit to run this test", limit)
	}

	session := createSession(t)
	limited := false
	for i := 0; i < limit+10 && !limited; i++ {
		status, _ := sendEvents(t, session, newEvent(session, "PAGE_VIEW", nil))
		limited = status == http.StatusTooManyRequests
	}
	if !limited {
		t.Fatalf("expected a 429 after %d requests", limit)
	}
}

func TestPurchaseClosesTheSession(t *testing.T) {
	session := createSession(t)
	purchase := newEvent(session, "PURCHASE", map[string]any{
		"metadata": map[string]any{"cart_items": 1, "cart_value": 499, "payment_method": "upi"},
	})
	sendEvents(t, session, newEvent(session, "SESSION_START", nil), purchase)

	waitFor(t, 5*time.Second, "converted session", func() bool {
		return sessionStatus(t, session.ID) == "converted"
	})

	status, result := sendEvents(t, session, newEvent(session, "PAGE_VIEW", nil))
	if status != http.StatusConflict || result["error"] != "session_closed" {
		t.Fatalf("expected 409 session_closed, got %d %v", status, result)
	}
}
