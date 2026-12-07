package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestSignMatchesTheDocumentedScheme(t *testing.T) {
	body := []byte(`{"event":"test"}`)
	signature := Sign("whsec_secret", 1765000000, body)

	mac := hmac.New(sha256.New, []byte("whsec_secret"))
	mac.Write([]byte("1765000000." + string(body)))
	want := "t=1765000000,v1=" + hex.EncodeToString(mac.Sum(nil))
	if signature != want {
		t.Fatalf("got %s, want %s", signature, want)
	}
	if Sign("other_secret", 1765000000, body) == signature || !strings.HasPrefix(signature, "t=1765000000,v1=") {
		t.Fatal("the signature must depend on the secret")
	}
}

func TestTruncate(t *testing.T) {
	if truncate("short", 10) != "short" || truncate("abcdefghij", 4) != "abcd" {
		t.Fatal("truncate is wrong")
	}
	if got := truncate("abcé", 4); got != "abc" {
		t.Fatalf("truncate must not cut a character in half, got %q", got)
	}
}
