package health

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"gin-admin-api/internal/platform/database"
)

type Checker struct {
	database *gorm.DB
	redis    *redis.Client
	closing  atomic.Bool
}

func New(databaseConnection *gorm.DB, redisClient *redis.Client) *Checker {
	return &Checker{database: databaseConnection, redis: redisClient}
}

func (c *Checker) MarkClosing() {
	c.closing.Store(true)
}

func (c *Checker) Ready() bool {
	if c == nil || c.closing.Load() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := database.Ping(ctx, c.database); err != nil {
		return false
	}
	if c.redis == nil || c.redis.Ping(ctx).Err() != nil {
		return false
	}
	return true
}
