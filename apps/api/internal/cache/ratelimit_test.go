package cache

import (
	"context"
	"testing"
	"time"
)

func TestAllowStopsAfterLimit(t *testing.T) {
	client, server := newTestClient(t)
	ctx := context.Background()

	var results []bool
	for i := 0; i < 3; i++ {
		allowed, err := Allow(ctx, client, "events:sess_1", 2)
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, allowed)
	}
	if !results[0] || !results[1] || results[2] {
		t.Fatalf("expected [true true false], got %v", results)
	}

	otherKeyAllowed, _ := Allow(ctx, client, "events:sess_2", 2)
	if !otherKeyAllowed {
		t.Fatal("a different key should have its own limit")
	}

	server.FastForward(61 * time.Second)
	allowedAgain, _ := Allow(ctx, client, "events:sess_1", 2)
	if !allowedAgain {
		t.Fatal("the counter should reset after the window expires")
	}
}

func TestAllowFailsOpenWhenValkeyIsDown(t *testing.T) {
	client, server := newTestClient(t)
	server.Close()

	allowed, err := Allow(context.Background(), client, "events:sess_1", 1)
	if err == nil || !allowed {
		t.Fatalf("expected the request to be allowed with an error, got allowed=%v err=%v", allowed, err)
	}
}
