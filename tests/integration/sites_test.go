package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

type receivedWebhook struct {
	event     string
	signature string
	body      []byte
}

func startWebhookReceiver(t *testing.T) (string, chan receivedWebhook) {
	t.Helper()
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	received := make(chan receivedWebhook, 10)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- receivedWebhook{event: r.Header.Get("X-Mira-Event"), signature: r.Header.Get("X-Mira-Signature"), body: body}
		w.WriteHeader(http.StatusNoContent)
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })

	port := listener.Addr().(*net.TCPAddr).Port
	return fmt.Sprintf("http://%s:%d/hooks/mira", envOr("MIRA_WEBHOOK_HOST", "127.0.0.1"), port), received
}

func validSignature(secret string, received receivedWebhook) bool {
	parts := strings.Split(received.signature, ",")
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "t=") || !strings.HasPrefix(parts[1], "v1=") {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.TrimPrefix(parts[0], "t=") + "."))
	mac.Write(received.body)
	return hmac.Equal([]byte(strings.TrimPrefix(parts[1], "v1=")), []byte(hex.EncodeToString(mac.Sum(nil))))
}

func TestPartnerSiteWithFeedSessionsAndSignedWebhooks(t *testing.T) {
	token := adminToken(t)
	name := fmt.Sprintf("IT Partner %d", time.Now().UnixNano()%1000000)
	status, site := postJSON(t, "/api/v1/admin/sites", token, map[string]any{
		"name": name, "allowed_origins": []string{"http://partner.localhost:4000"},
	})
	if status != http.StatusCreated {
		t.Fatalf("create site: status %d, %v", status, site)
	}
	siteID, siteKey := site["site_id"].(string), site["site_key"].(string)
	t.Cleanup(func() { deleteSite(t, siteID) })

	if status, again := postJSON(t, "/api/v1/admin/sites", token, map[string]any{"name": name, "allowed_origins": []string{}}); status != http.StatusConflict {
		t.Fatalf("duplicate site: status %d, %v", status, again)
	}

	feed := []map[string]any{{"product_id": "b1", "name": "Physics Volume 1", "category": "books", "price": 450, "rating": 4.5, "stock": 3}}
	if status, saved := sendJSON(t, http.MethodPut, "/api/v1/admin/sites/"+siteID+"/products", token, feed); status != http.StatusOK {
		t.Fatalf("product feed: status %d, %v", status, saved)
	}

	session := createSiteSession(t, siteKey, map[string]string{"Origin": "http://partner.localhost:4000"})
	if siteOf(t, session.ID) != siteID {
		t.Fatal("the session should belong to the partner site")
	}
	body := []byte(fmt.Sprintf(`{"anonymous_user_id":"anon_integration-partner","site_key":%q}`, siteKey))
	if status, _ := request(t, http.MethodPost, "/api/v1/sessions", "", body, map[string]string{"Origin": "http://localhost:3000"}); status != http.StatusForbidden {
		t.Fatalf("the demo store origin must not use the partner key, got %d", status)
	}

	url, received := startWebhookReceiver(t)
	settings := site["settings"].(map[string]any)
	settings["webhook_events"] = []string{"cart.saved"}
	update := map[string]any{"name": name, "allowed_origins": []string{"http://partner.localhost:4000"}, "settings": settings, "webhook_url": url}
	if status, updated := sendJSON(t, http.MethodPut, "/api/v1/admin/sites/"+siteID, token, update); status != http.StatusOK {
		t.Fatalf("update site: status %d, %v", status, updated)
	}
	status, rotated := postJSON(t, "/api/v1/admin/sites/"+siteID+"/webhook-secret", token, nil)
	secret, _ := rotated["webhook_secret"].(string)
	if status != http.StatusOK || !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("rotate secret: status %d", status)
	}

	if status, _ := postJSON(t, "/api/v1/admin/sites/"+siteID+"/webhook-test", token, nil); status != http.StatusAccepted {
		t.Fatalf("test webhook: status %d", status)
	}
	select {
	case webhook := <-received:
		if webhook.event != "test" || !validSignature(secret, webhook) || !strings.Contains(string(webhook.body), siteID) {
			t.Fatalf("bad webhook: event %q, signature %q, body %s", webhook.event, webhook.signature, webhook.body)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the test webhook did not arrive; set MIRA_WEBHOOK_HOST if the API runs in a container")
	}

	waitFor(t, 5*time.Second, "a delivered webhook in the log", func() bool {
		status, data := request(t, http.MethodGet, "/api/v1/admin/sites/"+siteID+"/webhooks", token, nil, nil)
		return status == http.StatusOK && strings.Contains(string(data), `"status":"delivered"`)
	})
}

func deleteSite(t *testing.T, siteID string) {
	t.Helper()
	var failure error
	for attempt := 0; attempt < 10; attempt++ {
		if failure = deleteSiteRows(siteID); failure == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Errorf("cleanup of site %s: %v", siteID, failure)
}

func deleteSiteRows(siteID string) error {
	ctx := context.Background()
	for _, query := range []string{
		"DELETE FROM webhook_deliveries WHERE site_id = $1",
		"DELETE FROM events WHERE session_id IN (SELECT session_id FROM sessions WHERE site_id = $1)",
		"DELETE FROM predictions WHERE session_id IN (SELECT session_id FROM sessions WHERE site_id = $1)",
		"DELETE FROM interventions WHERE session_id IN (SELECT session_id FROM sessions WHERE site_id = $1)",
		"DELETE FROM sessions WHERE site_id = $1",
		"DELETE FROM products WHERE site_id = $1",
		"DELETE FROM model_versions WHERE site_id = $1",
		"DELETE FROM sites WHERE site_id = $1",
	} {
		if _, err := database.Exec(ctx, query, siteID); err != nil {
			return fmt.Errorf("%q: %w", query, err)
		}
	}
	return nil
}
