package integration

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

var (
	apiURL     = envOr("API_URL", "http://localhost:8080")
	httpClient = &http.Client{Timeout: 10 * time.Second}
	database   *pgxpool.Pool
	valkey     *redis.Client
	eventCount int

	cachedAdminToken string
)

type testSession struct {
	ID    string `json:"session_id"`
	Token string `json:"token"`
}

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" || os.Getenv("ADMIN_USERNAME") == "" || os.Getenv("ADMIN_PASSWORD") == "" {
		fmt.Println("DATABASE_URL, ADMIN_USERNAME and ADMIN_PASSWORD must be set to run the integration tests")
		os.Exit(1)
	}

	var err error
	database, err = pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		fmt.Println("could not connect to postgres:", err)
		os.Exit(1)
	}
	options, err := redis.ParseURL(envOr("VALKEY_URL", "redis://localhost:6379/0"))
	if err != nil {
		fmt.Println("invalid VALKEY_URL:", err)
		os.Exit(1)
	}
	valkey = redis.NewClient(options)

	code := m.Run()
	database.Close()
	valkey.Close()
	os.Exit(code)
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func request(t *testing.T, method, path, token string, body []byte, headers map[string]string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, apiURL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func decode(t *testing.T, data []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatalf("could not decode %s: %v", data, err)
	}
}

func createSession(t *testing.T) testSession {
	t.Helper()
	return createSiteSession(t, "", nil)
}

func createSiteSession(t *testing.T, siteKey string, headers map[string]string) testSession {
	t.Helper()
	body := fmt.Sprintf(`{"anonymous_user_id":"anon_integration-%d","site_key":%q}`, time.Now().UnixNano(), siteKey)
	status, data := request(t, http.MethodPost, "/api/v1/sessions", "", []byte(body), headers)
	for attempt := 0; status == http.StatusTooManyRequests && attempt < 15; attempt++ {
		time.Sleep(5 * time.Second)
		status, data = request(t, http.MethodPost, "/api/v1/sessions", "", []byte(body), headers)
	}
	if status != http.StatusCreated {
		t.Fatalf("create session: status %d, body %s", status, data)
	}

	var session testSession
	decode(t, data, &session)
	return session
}

func postJSON(t *testing.T, path, token string, payload any) (int, map[string]any) {
	t.Helper()
	return sendJSON(t, http.MethodPost, path, token, payload)
}

func sendJSON(t *testing.T, method, path, token string, payload any) (int, map[string]any) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	status, data := request(t, method, path, token, body, nil)
	result := map[string]any{}
	json.Unmarshal(data, &result)
	return status, result
}

func newEvent(session testSession, eventType string, fields map[string]any) map[string]any {
	eventCount++
	event := map[string]any{
		"event_id":   fmt.Sprintf("evt_it-%d-%d", time.Now().UnixNano(), eventCount),
		"session_id": session.ID,
		"event_type": eventType,
		"timestamp":  time.Now().UTC().Format(time.RFC3339Nano),
		"page":       "/",
	}
	for key, value := range fields {
		event[key] = value
	}
	return event
}

func cartEvent(session testSession, eventType, productID string, items, value int) map[string]any {
	return newEvent(session, eventType, map[string]any{
		"product_id": productID,
		"metadata":   map[string]any{"quantity": 1, "cart_items": items, "cart_value": value},
	})
}

func batchBody(t *testing.T, events ...map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{"events": events})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func sendEvents(t *testing.T, session testSession, events ...map[string]any) (int, map[string]any) {
	t.Helper()
	status, data := request(t, http.MethodPost, "/api/v1/events", session.Token, batchBody(t, events...), nil)
	result := map[string]any{}
	json.Unmarshal(data, &result)
	return status, result
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	writer.Write(data)
	writer.Close()
	return buffer.Bytes()
}

func adminToken(t *testing.T) string {
	t.Helper()
	if cachedAdminToken == "" {
		cachedAdminToken = login(t)
	}
	return cachedAdminToken
}

func login(t *testing.T) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": os.Getenv("ADMIN_USERNAME"), "password": os.Getenv("ADMIN_PASSWORD")})
	status, data := request(t, http.MethodPost, "/api/v1/admin/login", "", body, nil)
	if status != http.StatusOK {
		t.Fatalf("admin login: status %d, body %s", status, data)
	}
	var login struct {
		Token string `json:"token"`
	}
	decode(t, data, &login)
	return login.Token
}

func waitFor(t *testing.T, timeout time.Duration, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", description)
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var count int
	if err := database.QueryRow(context.Background(), query, args...).Scan(&count); err != nil {
		t.Fatalf("query failed: %v", err)
	}
	return count
}

func sessionStatus(t *testing.T, sessionID string) string {
	t.Helper()
	var status string
	err := database.QueryRow(context.Background(), "SELECT status FROM sessions WHERE session_id = $1", sessionID).Scan(&status)
	if err != nil {
		t.Fatalf("session status: %v", err)
	}
	return status
}
