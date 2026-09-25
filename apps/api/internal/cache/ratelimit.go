package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

func Allow(ctx context.Context, client *redis.Client, key string, limit int) (bool, error) {
	window := time.Now().Unix() / 60
	counterKey := fmt.Sprintf("rl:%s:%d", key, window)

	pipe := client.Pipeline()
	count := pipe.Incr(ctx, counterKey)
	pipe.Expire(ctx, counterKey, time.Minute)
	if _, err := pipe.Exec(ctx); err != nil {
		return true, err
	}

	return count.Val() <= int64(limit), nil
}
