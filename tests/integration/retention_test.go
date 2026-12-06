package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"testing"
	"time"
)

func TestSiteKeyAndOriginAreChecked(t *testing.T) {
	body := []byte(`{"anonymous_user_id":"anon_integration-site","site_key":"pk_unknown"}`)
	if status, _ := request(t, http.MethodPost, "/api/v1/sessions", "", body, nil); status != http.StatusBadRequest {
		t.Fatalf("unknown site key: status %d, want 400", status)
	}

	body = []byte(`{"anonymous_user_id":"anon_integration-site","site_key":"pk_demo_store"}`)
	if status, _ := request(t, http.MethodPost, "/api/v1/sessions", "", body, map[string]string{"Origin": "https://evil.example"}); status != http.StatusForbidden {
		t.Fatalf("foreign origin: status %d, want 403", status)
	}

	session := createSiteSession(t, "pk_demo_store", nil)
	if siteOf(t, session.ID) != "demo" {
		t.Fatal("a session without an origin belongs to the demo site")
	}
}

func TestExitIntentLogsTheDecision(t *testing.T) {
	session := createSession(t)
	status, result := sendEvents(t, session,
		newEvent(session, "SESSION_START", nil),
		newEvent(session, "PAGE_VIEW", nil),
		newEvent(session, "PRODUCT_VIEW", map[string]any{"product_id": "122", "page": "/product/122"}),
		cartEvent(session, "ADD_TO_CART", "122", 1, 5499),
		newEvent(session, "PAGE_VIEW", map[string]any{"page": "/cart"}),
		newEvent(session, "EXIT_INTENT", map[string]any{"page": "/cart", "metadata": map[string]any{"signal": "pointer"}}),
	)
	if status != http.StatusOK {
		t.Fatalf("status %d, result %v", status, result)
	}
	intervention, ok := result["intervention"].(map[string]any)
	if !ok {
		t.Skip("no intervention was returned; the demo site may be in demo mode or the API is not in test mode")
	}
	if intervention["priority"] != "high" {
		t.Fatalf("exit intent with a cart should be high priority, got %v", intervention)
	}

	var trigger, selection, segment string
	var eligible []string
	var propensity float64
	waitFor(t, 5*time.Second, "the logged decision", func() bool {
		err := database.QueryRow(context.Background(), `
			SELECT trigger_event, eligible, propensity, selection, segment FROM interventions WHERE intervention_id = $1`,
			intervention["intervention_id"]).Scan(&trigger, &eligible, &propensity, &selection, &segment)
		return err == nil
	})
	if trigger != "EXIT_INTENT" || segment != "cart/direct" || !slices.Contains(eligible, intervention["type"].(string)) {
		t.Fatalf("decision log: trigger %s, segment %s, eligible %v, type %v", trigger, segment, eligible, intervention["type"])
	}
	if propensity <= 0 || propensity > 1 || selection == "" {
		t.Fatalf("decision log: propensity %v, selection %q", propensity, selection)
	}
}

func TestRandomTestCanChooseToShowNothing(t *testing.T) {
	token := adminToken(t)
	name := fmt.Sprintf("IT Nothing %d", time.Now().UnixNano()%1000000)
	origin := "http://nothing.localhost:4000"
	status, site := postJSON(t, "/api/v1/admin/sites", token, map[string]any{"name": name, "allowed_origins": []string{origin}})
	if status != http.StatusCreated {
		t.Fatalf("create site: status %d, %v", status, site)
	}
	siteID, siteKey := site["site_id"].(string), site["site_key"].(string)
	t.Cleanup(func() { deleteSite(t, siteID) })

	settings := site["settings"].(map[string]any)
	actions := settings["actions"].(map[string]any)
	for action := range actions {
		actions[action] = action == "REMINDER" || action == "NONE"
	}
	settings["selection"] = "random"
	update := map[string]any{"name": name, "allowed_origins": []string{origin}, "settings": settings}
	if status, updated := sendJSON(t, http.MethodPut, "/api/v1/admin/sites/"+siteID, token, update); status != http.StatusOK {
		t.Fatalf("update site: status %d, %v", status, updated)
	}

	reminders, nothing := 0, 0
	for attempt := 0; attempt < 12 && (reminders == 0 || nothing == 0); attempt++ {
		session := createSiteSession(t, siteKey, map[string]string{"Origin": origin})
		status, result := sendEvents(t, session,
			newEvent(session, "SESSION_START", nil),
			newEvent(session, "PAGE_VIEW", nil),
			newEvent(session, "PRODUCT_VIEW", map[string]any{"product_id": "p1", "page": "/product/p1"}),
			cartEvent(session, "ADD_TO_CART", "p1", 1, 900),
			newEvent(session, "PAGE_VIEW", map[string]any{"page": "/cart"}),
			newEvent(session, "EXIT_INTENT", map[string]any{"page": "/cart", "metadata": map[string]any{"signal": "pointer"}}),
		)
		if status != http.StatusOK {
			t.Fatalf("status %d, result %v", status, result)
		}
		if intervention, ok := result["intervention"].(map[string]any); ok {
			if intervention["type"] != "REMINDER" {
				t.Fatalf("only the reminder can reach the page, got %v", intervention)
			}
			reminders++
			continue
		}

		var interventionType, channel, selection string
		var eligible []string
		var propensity float64
		var holdout bool
		waitFor(t, 5*time.Second, "the logged decision", func() bool {
			err := database.QueryRow(context.Background(), `
				SELECT type, channel, selection, eligible, propensity, holdout FROM interventions WHERE session_id = $1`,
				session.ID).Scan(&interventionType, &channel, &selection, &eligible, &propensity, &holdout)
			return err == nil
		})
		if holdout {
			continue
		}
		if interventionType != "NONE" || channel != "none" || selection != "random" || propensity != 0.5 ||
			!slices.Equal(eligible, []string{"REMINDER", "NONE"}) {
			t.Fatalf("decision log: type %s, channel %s, selection %s, eligible %v, p %v", interventionType, channel, selection, eligible, propensity)
		}
		nothing++
	}
	if reminders == 0 || nothing == 0 {
		t.Fatalf("a random test should both show the reminder and show nothing, got %d and %d", reminders, nothing)
	}
}

func TestLearningModeStartsFromTheRules(t *testing.T) {
	token := adminToken(t)
	name := fmt.Sprintf("IT Learning %d", time.Now().UnixNano()%1000000)
	origin := "http://learning.localhost:4000"
	status, site := postJSON(t, "/api/v1/admin/sites", token, map[string]any{"name": name, "allowed_origins": []string{origin}})
	if status != http.StatusCreated {
		t.Fatalf("create site: status %d, %v", status, site)
	}
	siteID, siteKey := site["site_id"].(string), site["site_key"].(string)
	t.Cleanup(func() { deleteSite(t, siteID) })

	settings := site["settings"].(map[string]any)
	actions := settings["actions"].(map[string]any)
	for action := range actions {
		actions[action] = action == "REMINDER" || action == "NONE"
	}
	settings["selection"] = "bandit"
	update := map[string]any{"name": name, "allowed_origins": []string{origin}, "settings": settings}
	if status, updated := sendJSON(t, http.MethodPut, "/api/v1/admin/sites/"+siteID, token, update); status != http.StatusOK {
		t.Fatalf("update site: status %d, %v", status, updated)
	}

	followed := 0
	for range 4 {
		session := createSiteSession(t, siteKey, map[string]string{"Origin": origin})
		status, result := sendEvents(t, session,
			newEvent(session, "SESSION_START", nil),
			newEvent(session, "PAGE_VIEW", nil),
			newEvent(session, "PRODUCT_VIEW", map[string]any{"product_id": "p1", "page": "/product/p1"}),
			cartEvent(session, "ADD_TO_CART", "p1", 1, 900),
			newEvent(session, "PAGE_VIEW", map[string]any{"page": "/cart"}),
			newEvent(session, "EXIT_INTENT", map[string]any{"page": "/cart", "metadata": map[string]any{"signal": "pointer"}}),
		)
		if status != http.StatusOK {
			t.Fatalf("status %d, result %v", status, result)
		}

		var interventionType, selection string
		var propensity float64
		var holdout bool
		waitFor(t, 5*time.Second, "the logged decision", func() bool {
			err := database.QueryRow(context.Background(), `
				SELECT type, selection, propensity, holdout FROM interventions WHERE session_id = $1`,
				session.ID).Scan(&interventionType, &selection, &propensity, &holdout)
			return err == nil
		})
		if holdout {
			continue
		}
		want := 0.05 / 2
		if interventionType == "REMINDER" {
			followed++
			want = 0.95 + 0.05/2
		}
		if selection != "bandit" || math.Abs(propensity-want) > 1e-6 {
			t.Fatalf("decision log: type %s, selection %s, p %v, want p %v", interventionType, selection, propensity, want)
		}
	}
	if followed == 0 {
		t.Fatal("without evidence the learning mode should show the rules' choice")
	}
	if status, restarted := postJSON(t, "/api/v1/admin/sites/"+siteID+"/learning/restart", token, nil); status != http.StatusOK {
		t.Fatalf("restarting learning refreshes the comparisons: status %d, %v", status, restarted)
	}

	status, body := request(t, http.MethodGet, "/api/v1/admin/sites/"+siteID+"/learning", token, nil, nil)
	var report struct {
		Selection  string           `json:"selection"`
		Situations []map[string]any `json:"situations"`
	}
	if err := json.Unmarshal(body, &report); status != http.StatusOK || err != nil || report.Selection != "bandit" || report.Situations == nil {
		t.Fatalf("learning report: status %d, error %v, body %s", status, err, body)
	}
}

func TestOrderUsesServerPricesStockAndCoupon(t *testing.T) {
	session := createSession(t)
	sendEvents(t, session, newEvent(session, "SESSION_START", nil))
	stockBefore := productStock(t, "124")
	defer restoreStock(t, "124", stockBefore)

	code := "SAVE5-IT" + time.Now().Format("0405")
	_, err := database.Exec(context.Background(), `
		INSERT INTO coupons (code, site_id, session_id, anonymous_user_id, intervention_id, percent, max_discount, min_cart,
			created_at, expires_at)
		SELECT $1, 'demo', session_id, anonymous_user_id, 'int_integration', 5, 300, 1000, now(), now() + interval '30 minutes'
		FROM sessions WHERE session_id = $2`, code, session.ID)
	if err != nil {
		t.Fatal(err)
	}

	status, check := postJSON(t, "/api/v1/coupons/check", session.Token, map[string]any{"code": code, "subtotal": 1797})
	if status != http.StatusOK || check["discount"] != float64(89) {
		t.Fatalf("coupon check: status %d, %v", status, check)
	}

	order := map[string]any{
		"items":          []map[string]any{{"product_id": "124", "quantity": 3}},
		"payment_method": "upi",
		"coupon_code":    code,
	}
	status, placed := postJSON(t, "/api/v1/orders", session.Token, order)
	if status != http.StatusCreated {
		t.Fatalf("order: status %d, %v", status, placed)
	}
	if placed["subtotal"] != float64(1797) || placed["shipping"] != float64(0) || placed["discount"] != float64(89) || placed["total"] != float64(1708) {
		t.Fatalf("order totals: %v", placed)
	}
	if productStock(t, "124") != stockBefore-3 {
		t.Fatal("the order should reduce the stock")
	}

	if status, again := postJSON(t, "/api/v1/orders", session.Token, order); status != http.StatusUnprocessableEntity || again["error"] != "This coupon has already been used" {
		t.Fatalf("reused coupon: status %d, %v", status, again)
	}
	small := map[string]any{"items": []map[string]any{{"product_id": "124", "quantity": 1}}, "payment_method": "emi"}
	if status, rejected := postJSON(t, "/api/v1/orders", session.Token, small); status != http.StatusUnprocessableEntity {
		t.Fatalf("EMI below the minimum: status %d, %v", status, rejected)
	}
	if status, _ := postJSON(t, "/api/v1/orders", "", order); status != http.StatusUnauthorized {
		t.Fatalf("an order needs a session token, got %d", status)
	}
}

func TestSavedCartRoundTrip(t *testing.T) {
	session := createSession(t)
	sendEvents(t, session, newEvent(session, "SESSION_START", nil))

	cart := map[string]any{
		"items":   []map[string]any{{"product_id": "124", "quantity": 2}, {"product_id": "135", "quantity": 1}},
		"email":   "not-an-email",
		"consent": true,
	}
	if status, _ := postJSON(t, "/api/v1/saved-carts", session.Token, cart); status != http.StatusBadRequest {
		t.Fatalf("invalid email: status %d, want 400", status)
	}

	cart["email"], cart["consent"] = "", false
	status, saved := postJSON(t, "/api/v1/saved-carts", session.Token, cart)
	if status != http.StatusCreated || saved["cart_value"] != float64(1997) {
		t.Fatalf("save cart: status %d, %v", status, saved)
	}

	status, data := request(t, http.MethodGet, "/api/v1/saved-carts/"+saved["token"].(string), "", nil, nil)
	if status != http.StatusOK {
		t.Fatalf("restore cart: status %d, %s", status, data)
	}
	if status, _ := request(t, http.MethodGet, "/api/v1/saved-carts/cart_000000000000000000000000", "", nil, nil); status != http.StatusNotFound {
		t.Fatalf("unknown saved cart: status %d, want 404", status)
	}
}

func TestAssistantAndDeliveryEstimate(t *testing.T) {
	status, reply := postJSON(t, "/api/v1/store/assistant", "", map[string]any{"message": "Can I return it?", "cart_value": 0})
	if status != http.StatusOK || reply["reply"] == "" {
		t.Fatalf("assistant: status %d, %v", status, reply)
	}
	if status, _ := postJSON(t, "/api/v1/store/assistant", "", map[string]any{"message": ""}); status != http.StatusBadRequest {
		t.Fatalf("empty question: status %d, want 400", status)
	}

	status, data := request(t, http.MethodGet, "/api/v1/store/delivery-estimate", "", nil, nil)
	var estimate struct {
		Earliest string `json:"earliest"`
		Label    string `json:"label"`
	}
	decode(t, data, &estimate)
	if status != http.StatusOK || estimate.Earliest == "" || estimate.Label == "" {
		t.Fatalf("delivery estimate: status %d, %s", status, data)
	}
}

func siteOf(t *testing.T, sessionID string) string {
	t.Helper()
	var siteID string
	if err := database.QueryRow(context.Background(), "SELECT site_id FROM sessions WHERE session_id = $1", sessionID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	return siteID
}

func productStock(t *testing.T, productID string) int {
	t.Helper()
	var stock int
	err := database.QueryRow(context.Background(),
		"SELECT stock FROM products WHERE site_id = 'demo' AND product_id = $1", productID).Scan(&stock)
	if err != nil {
		t.Fatal(err)
	}
	return stock
}

func restoreStock(t *testing.T, productID string, stock int) {
	t.Helper()
	_, err := database.Exec(context.Background(),
		"UPDATE products SET stock = $2 WHERE site_id = 'demo' AND product_id = $1", productID, stock)
	if err != nil {
		t.Fatal(err)
	}
}
