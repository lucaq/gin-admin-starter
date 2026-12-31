package cache

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"gin-admin-api/internal/config"
)

func clientOptions(cfg config.RedisConfig) *redis.Options {
	return &redis.Options{
		Addr:            cfg.Addr,
		Username:        cfg.Username,
		Password:        cfg.Password,
		DB:              cfg.DB,
		DialTimeout:     5 * time.Second,
		ReadTimeout:     3 * time.Second,
		WriteTimeout:    3 * time.Second,
		ConnMaxIdleTime: 5 * time.Minute,
	}
}

// WorkerClient is usable during an outage. Keep retries outside the election
// and notification time budgets, and retain the client for automatic recovery.
func WorkerClient(cfg config.RedisConfig) *redis.Client {
	o := clientOptions(cfg)
	o.ContextTimeoutEnabled = true
	o.DialTimeout = 150 * time.Millisecond
	o.MaxRetries = -1
	o.DialerRetries = 1
	return redis.NewClient(o)
}

func Open(ctx context.Context, cfg config.RedisConfig, log *slog.Logger) (*redis.Client, error) {
	client := redis.NewClient(clientOptions(cfg))
	pingContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingContext).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping Redis: %w", err)
	}
	log.InfoContext(ctx, "connected to Redis")
	return client, nil
}
