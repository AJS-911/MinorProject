package sessions

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestStoreSaveGetAndDelete(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()

	store := NewStore(client, 30*time.Minute)
	ctx := context.Background()

	state := NewState("sess_1", "anon_1")
	state.Apply(productView("101", 5))
	if err := store.Save(ctx, state); err != nil {
		t.Fatal(err)
	}
	if server.TTL("session:sess_1") != 30*time.Minute {
		t.Fatal("saved session state should have the configured ttl")
	}

	loaded, found, err := store.Get(ctx, "sess_1")
	if err != nil || !found {
		t.Fatalf("expected to find the session, found=%v err=%v", found, err)
	}
	if loaded.ProductsViewed != 1 || loaded.LastProductViewAt != at(5) {
		t.Fatalf("loaded state does not match what was saved: %+v", loaded)
	}

	if err := store.Delete(ctx, "sess_1"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Get(ctx, "sess_1"); found {
		t.Fatal("session should be gone after delete")
	}
}
