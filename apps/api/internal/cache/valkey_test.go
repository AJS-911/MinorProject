package cache

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestClientDialsOnlyOnceWhenValkeyIsDown(t *testing.T) {
	options, err := clientOptions("redis://valkey:6379/0")
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	options.Dialer = func(context.Context, string, string) (net.Conn, error) {
		attempts.Add(1)
		return nil, errors.New("valkey is down")
	}
	client := redis.NewClient(options)
	t.Cleanup(func() { client.Close() })

	if err := client.Get(context.Background(), "session:sess_1").Err(); err == nil {
		t.Fatal("expected an error while valkey is down")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("dial attempts = %d, want 1", got)
	}
}
