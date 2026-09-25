package auth

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const testSecret = "test-secret-that-is-long-enough-123456"

func TestSessionTokenRoundTrip(t *testing.T) {
	manager := NewManager(testSecret)
	token, expiresAt, err := manager.IssueSessionToken("sess_abc")
	if err != nil {
		t.Fatal(err)
	}

	claims, err := manager.Parse(token)
	if err != nil {
		t.Fatalf("expected a valid token, got %v", err)
	}
	if claims.Subject != "sess_abc" || claims.Role != RoleSession {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if time.Until(expiresAt) < 3*time.Hour {
		t.Fatalf("session token should last about 4 hours, expires at %v", expiresAt)
	}
}

func TestAdminTokenHasAdminRole(t *testing.T) {
	manager := NewManager(testSecret)
	token, _, _ := manager.IssueAdminToken("admin")

	claims, err := manager.Parse(token)
	if err != nil || claims.Role != RoleAdmin {
		t.Fatalf("expected admin role, got %+v (err %v)", claims, err)
	}
}

func TestParseRejectsBadTokens(t *testing.T) {
	manager := NewManager(testSecret)
	otherToken, _, _ := NewManager("some-other-secret-that-is-long-enough").IssueSessionToken("sess_abc")

	expiredClaims := Claims{Role: RoleSession, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   "sess_abc",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
	}}
	expiredToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, expiredClaims).SignedString([]byte(testSecret))

	wrongAlgorithmToken, _ := jwt.NewWithClaims(jwt.SigningMethodHS512, expiredClaims).SignedString([]byte(testSecret))

	tests := map[string]string{
		"garbage":         "not-a-token",
		"wrong secret":    otherToken,
		"expired":         expiredToken,
		"wrong algorithm": wrongAlgorithmToken,
	}
	for name, token := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := manager.Parse(token); err == nil {
				t.Fatal("expected the token to be rejected")
			}
		})
	}
}
