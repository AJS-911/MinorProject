package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

type Store struct {
	client *redis.Client
	ttl    time.Duration
}

func NewStore(client *redis.Client, ttl time.Duration) *Store {
	return &Store{client: client, ttl: ttl}
}

func stateKey(sessionID string) string {
	return "session:" + sessionID
}

func (s *Store) Get(ctx context.Context, sessionID string) (*State, bool, error) {
	data, err := s.client.Get(ctx, stateKey(sessionID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, false, err
	}
	return &state, true, nil
}

func (s *Store) Save(ctx context.Context, state *State) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, stateKey(state.SessionID), data, s.ttl).Err()
}

func (s *Store) Delete(ctx context.Context, sessionIDs ...string) error {
	keys := make([]string, len(sessionIDs))
	for i, sessionID := range sessionIDs {
		keys[i] = stateKey(sessionID)
	}
	return s.client.Del(ctx, keys...).Err()
}
