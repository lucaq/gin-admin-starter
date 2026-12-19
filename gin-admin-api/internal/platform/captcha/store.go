package captcha

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrUnavailable = errors.New("captcha cache unavailable")

var takeScript = redis.NewScript(`
local value = redis.call("GET", KEYS[1])
if value then
  redis.call("DEL", KEYS[1])
end
return value
`)

type Store struct {
	client *redis.Client
	prefix string
}

func NewStore(client *redis.Client, prefix string) *Store {
	return &Store{client: client, prefix: prefix}
}

func (s *Store) Put(ctx context.Context, id, digest string, ttl time.Duration) error {
	if s == nil || s.client == nil {
		return ErrUnavailable
	}
	if id == "" || digest == "" || ttl <= 0 {
		return errors.New("invalid captcha cache input")
	}
	if err := s.client.Set(ctx, s.key(id), digest, ttl).Err(); err != nil {
		return fmt.Errorf("store captcha: %w", err)
	}
	return nil
}

func (s *Store) Take(ctx context.Context, id string) (string, error) {
	if s == nil || s.client == nil {
		return "", ErrUnavailable
	}
	value, err := takeScript.Run(ctx, s.client, []string{s.key(id)}).Text()
	if errors.Is(err, redis.Nil) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("take captcha: %w", err)
	}
	return value, nil
}

func (s *Store) key(id string) string {
	return s.prefix + "captcha:" + id
}
