package cache

import (
	"context"
	"slices"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestClient(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	return client, server
}

func TestMarkNewDetectsDuplicates(t *testing.T) {
	client, server := newTestClient(t)
	ctx := context.Background()

	first, err := MarkNew(ctx, client, []string{"evt_1", "evt_2"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := MarkNew(ctx, client, []string{"evt_2", "evt_3"})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(first, []bool{true, true}) || !slices.Equal(second, []bool{false, true}) {
		t.Fatalf("unexpected results: first=%v second=%v", first, second)
	}
	if server.TTL("event:evt_1") != processedEventTTL {
		t.Fatalf("processed events should expire after %v", processedEventTTL)
	}
}

func TestMarkNewReturnsErrorWhenValkeyIsDown(t *testing.T) {
	client, server := newTestClient(t)
	server.Close()

	if _, err := MarkNew(context.Background(), client, []string{"evt_1"}); err == nil {
		t.Fatal("expected an error when valkey is unavailable")
	}
}
