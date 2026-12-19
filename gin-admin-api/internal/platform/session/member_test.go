package session

import (
	"context"
	"github.com/redis/go-redis/v9"
	"os"
	"sync"
	"testing"
	"time"
)

func TestMemberStoreAtomicRotationAndExpiry(t *testing.T) {
	addr := os.Getenv("AUTH_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set AUTH_TEST_REDIS_ADDR to isolated Redis")
	}
	ctx := context.Background()
	c := redis.NewClient(&redis.Options{Addr: addr})
	defer c.Close()
	s := NewMemberStore(c, "test:member-store:"+t.Name()+":")
	defer s.DeleteAll(ctx, 1)
	put := func(id string, ttl time.Duration) {
		t.Helper()
		ok, e := s.Put(ctx, 1, id, "old", ttl)
		if e != nil || !ok {
			t.Fatalf("put %s %v %v", id, ok, e)
		}
	}
	exists := func(id string, want bool) {
		t.Helper()
		ok, e := s.Exists(ctx, 1, id)
		if e != nil || ok != want {
			t.Fatalf("exists %s=%v,%v want %v", id, ok, e, want)
		}
	}
	put("a", time.Second)
	put("b", 2*time.Second)
	ok, e := s.Rotate(ctx, 1, "a", "old", "new", 3*time.Second)
	if e != nil || !ok {
		t.Fatalf("rotate=%v,%v", ok, e)
	}
	if ttl := c.PTTL(ctx, s.keys(1, "a")[0]).Val(); ttl < 2*time.Second {
		t.Fatalf("TTL not renewed: %v", ttl)
	}
	if e = s.Delete(ctx, 1, "a"); e != nil {
		t.Fatal(e)
	}
	ok, e = s.Rotate(ctx, 1, "a", "new", "resurrection", time.Second)
	if ok || e != nil {
		t.Fatalf("deleted session rotated: %v,%v", ok, e)
	}
	exists("a", false)
	exists("b", true)
	put("short", 100*time.Millisecond)
	time.Sleep(180 * time.Millisecond)
	exists("short", false)
	put("race", time.Second)
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, e := s.Rotate(ctx, 1, "race", "old", "new", time.Second)
			if e != nil {
				t.Error(e)
			}
			if ok {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("concurrent successful rotations=%d", successes)
	}
	exists("race", false)
	if e = s.DeleteAll(ctx, 1); e != nil {
		t.Fatal(e)
	}
	exists("b", false)
	// Losing the index (eviction) must never make orphaned token keys valid again.
	put("orphan", time.Second)
	if e = c.Del(ctx, s.keys(1, "orphan")[1]).Err(); e != nil {
		t.Fatal(e)
	}
	exists("orphan", false)
	put("fresh", time.Second)
	exists("orphan", false)
	exists("fresh", true)
	_ = c.Del(ctx, s.keys(1, "orphan")[0]).Err()
}
