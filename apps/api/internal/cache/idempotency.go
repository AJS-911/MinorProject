package cache

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const processedEventTTL = 24 * time.Hour

func MarkNew(ctx context.Context, client *redis.Client, eventIDs []string) ([]bool, error) {
	pipe := client.Pipeline()
	commands := make([]*redis.BoolCmd, len(eventIDs))
	for i, eventID := range eventIDs {
		commands[i] = pipe.SetNX(ctx, "event:"+eventID, 1, processedEventTTL)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	isNew := make([]bool, len(eventIDs))
	for i, command := range commands {
		isNew[i] = command.Val()
	}
	return isNew, nil
}
