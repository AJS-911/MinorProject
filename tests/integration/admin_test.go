package integration

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAdminLogin(t *testing.T) {
	wrong, _ := json.Marshal(map[string]string{"username": "admin", "password": "definitely-wrong"})
	if status, _ := request(t, http.MethodPost, "/api/v1/admin/login", "", wrong, nil); status != http.StatusUnauthorized {
		t.Fatalf("wrong password: status %d, want 401", status)
	}

	if adminToken(t) == "" {
		t.Fatal("expected a token for the correct credentials")
	}
}

func TestAdminRoutesNeedAnAdminToken(t *testing.T) {
	token := adminToken(t)
	session := createSession(t)
	sendEvents(t, session, newEvent(session, "SESSION_START", nil))

	routes := []string{
		"/api/v1/admin/me",
		"/api/v1/admin/overview?range=24h",
		"/api/v1/admin/sessions?limit=5",
		"/api/v1/admin/sessions/" + session.ID,
		"/api/v1/admin/sessions/" + session.ID + "/live",
		"/api/v1/admin/metrics",
		"/api/v1/admin/model",
		"/api/v1/admin/sites",
		"/api/v1/admin/sites/demo/learning",
		"/api/v1/admin/sites/demo/webhooks",
	}

	for _, route := range routes {
		t.Run(route, func(t *testing.T) {
			if status, _ := request(t, http.MethodGet, route, "", nil, nil); status != http.StatusUnauthorized {
				t.Fatalf("without token: status %d, want 401", status)
			}
			if status, _ := request(t, http.MethodGet, route, session.Token, nil, nil); status != http.StatusForbidden {
				t.Fatalf("with a session token: status %d, want 403", status)
			}
			if status, data := request(t, http.MethodGet, route, token, nil, nil); status != http.StatusOK {
				t.Fatalf("with admin token: status %d, body %s", status, data)
			}
		})
	}
}
