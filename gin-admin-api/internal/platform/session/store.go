package session

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrUnavailable = errors.New("session cache unavailable")

type Store struct {
	client *redis.Client
	prefix string
}

func NewStore(client *redis.Client, prefix string) *Store {
	return &Store{client: client, prefix: prefix}
}

func (s *Store) Put(ctx context.Context, sessionID string, userID uint64, ttl time.Duration) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	if ttl <= 0 {
		return errors.New("session TTL must be positive")
	}
	return s.client.Set(ctx, s.key(sessionID), strconv.FormatUint(userID, 10), ttl).Err()
}

func (s *Store) Exists(ctx context.Context, sessionID string, expectedUserID uint64) (bool, error) {
	if s == nil || s.client == nil {
		return false, ErrUnavailable
	}
	value, err := s.client.Get(ctx, s.key(sessionID)).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read cached session: %w", err)
	}
	return value == strconv.FormatUint(expectedUserID, 10), nil
}

func (s *Store) Delete(ctx context.Context, sessionID string) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	return s.client.Del(ctx, s.key(sessionID)).Err()
}

func (s *Store) key(sessionID string) string {
	return s.prefix + "session:" + sessionID
}
