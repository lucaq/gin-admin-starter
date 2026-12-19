package captcha

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestStoreWithRedis(t *testing.T) {
	address := os.Getenv("CAPTCHA_TEST_REDIS_ADDR")
	if address == "" {
		t.Skip("set CAPTCHA_TEST_REDIS_ADDR to run the Redis integration test")
	}

	client := redis.NewClient(&redis.Options{Addr: address})
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatalf("ping Redis: %v", err)
	}

	randomID := make([]byte, 16)
	if _, err := rand.Read(randomID); err != nil {
		t.Fatal(err)
	}
	id := hex.EncodeToString(randomID)
	store := NewStore(client, "test:admin:")
	defer func() { _ = client.Del(ctx, store.key(id)).Err() }()

	if err := store.Put(ctx, id, "digest", 30*time.Second); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	value, err := store.Take(ctx, id)
	if err != nil || value != "digest" {
		t.Fatalf("first Take() = %q, %v", value, err)
	}
	value, err = store.Take(ctx, id)
	if err != nil || value != "" {
		t.Fatalf("second Take() = %q, %v", value, err)
	}
}
