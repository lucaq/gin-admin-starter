package member

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/platform/auth"
	"gin-admin-api/internal/platform/session"
	approutes "gin-admin-api/internal/transport/http/app"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type brokenStore struct{ Sessions }

func (b brokenStore) DeleteAll(context.Context, uint64) error { return errors.New("redis offline") }
func (b brokenStore) Exists(context.Context, uint64, string) (bool, error) {
	return false, errors.New("redis offline")
}
func (b brokenStore) Rotate(context.Context, uint64, string, string, string, time.Duration) (bool, error) {
	return false, errors.New("redis offline")
}

func TestMemberAuthHTTPAndSessionLifecycle(t *testing.T) {
	addr := os.Getenv("AUTH_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set AUTH_TEST_REDIS_ADDR to isolated Redis")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	if e := client.Ping(ctx).Err(); e != nil {
		t.Fatal(e)
	}
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if e = db.AutoMigrate(&Account{}); e != nil {
		t.Fatal(e)
	}
	user, e := CreateAccount(ctx, db, "member", "test-member-password")
	if e != nil {
		t.Fatal(e)
	}
	cfg := config.JWTConfig{Issuer: "test", Audience: "member", Secret: "member-test-secret-1234567890123456", AccessTTL: time.Hour, RefreshTTL: 90 * 24 * time.Hour}
	// Each test invocation owns a unique Redis namespace. The login rate
	// limiter has a 60-second TTL and would otherwise leak between repeated
	// test runs even after DeleteAll removes the user's active sessions.
	prefix := "test:member:" + t.Name() + ":" + rand.Text() + ":"
	store := session.NewMemberStore(client, prefix)
	t.Cleanup(func() {
		iter := client.Scan(ctx, 0, prefix+"*", 100).Iterator()
		for iter.Next(ctx) {
			if err := client.Del(ctx, iter.Val()).Err(); err != nil {
				t.Errorf("delete test Redis key: %v", err)
			}
		}
		if err := iter.Err(); err != nil {
			t.Errorf("scan test Redis namespace: %v", err)
		}
	})
	t.Cleanup(func() { _ = store.DeleteAll(ctx, user.ID) })
	s, e := NewService(db, auth.NewTokenManager(cfg), store, cfg)
	if e != nil {
		t.Fatal(e)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	approutes.Register(router, approutes.Dependencies{PublicModules: []approutes.RouteRegistrar{s.RegisterPublic}, AuthenticatedModules: []approutes.RouteRegistrar{s.RegisterAuthenticated}, AuthenticateMember: s.AuthenticateMember})
	call := func(method, path, body, token string, expected int) TokenPair {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, approutes.Prefix+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		router.ServeHTTP(w, r)
		if w.Code != expected {
			t.Fatalf("%s %s status=%d expected=%d: %s", method, path, w.Code, expected, w.Body.String())
		}
		var result struct{ Data TokenPair }
		if expected == 200 {
			if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil {
				t.Fatal(e)
			}
		}
		return result.Data
	}
	login := func() TokenPair {
		return call(http.MethodPost, "/auth/login", `{"username":"member","password":"test-member-password"}`, "", 200)
	}
	refresh := func(raw string, expected int) TokenPair {
		return call(http.MethodPost, "/auth/refresh", `{"refresh_token":"`+raw+`"}`, "", expected)
	}
	access := func(raw string, expected int) { call(http.MethodGet, "/auth/me", "", raw, expected) }
	a, b := login(), login()
	access(a.AccessToken, 200)
	access(b.AccessToken, 200)
	rotated := refresh(a.RefreshToken, 200)
	if rotated.RefreshToken == a.RefreshToken {
		t.Fatal("refresh token not rotated")
	}
	access(a.AccessToken, 200)
	access(rotated.AccessToken, 200)
	call(http.MethodDelete, "/auth/logout", "", rotated.AccessToken, 204)
	access(a.AccessToken, 401)
	access(rotated.AccessToken, 401)
	refresh(rotated.RefreshToken, 401)
	access(b.AccessToken, 200)
	// Replay of the previous refresh token invalidates only that device.
	c := login()
	c2 := refresh(c.RefreshToken, 200)
	refresh(c.RefreshToken, 401)
	access(c2.AccessToken, 401)
	access(b.AccessToken, 200)
	// A Redis outage must be 503, and the original refresh must still work.
	s.sessions = brokenStore{store}
	access(b.AccessToken, 503)
	refresh(b.RefreshToken, 503)
	// Failed cleanup commits disabled and prevents enabling until Redis is back.
	if e = s.SetStatus(ctx, user.ID, Disabled); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("disable cleanup error=%v", e)
	}
	access(b.AccessToken, 401)
	refresh(b.RefreshToken, 401)
	if e = s.SetStatus(ctx, user.ID, Active); !errors.Is(e, ErrUnavailable) {
		t.Fatalf("enable during outage error=%v", e)
	}
	s.sessions = store
	if e = s.SetStatus(ctx, user.ID, Active); e != nil {
		t.Fatal(e)
	}
	access(b.AccessToken, 401)
	refresh(b.RefreshToken, 401)
	d, f := login(), login()
	if e = s.SetStatus(ctx, user.ID, Disabled); e != nil {
		t.Fatal(e)
	}
	access(d.AccessToken, 401)
	access(f.AccessToken, 401)
	refresh(f.RefreshToken, 401)
	call(http.MethodPost, "/auth/login", `{"username":"member","password":"test-member-password"}`, "", 401)
	if e = s.SetStatus(ctx, user.ID, Active); e != nil {
		t.Fatal(e)
	}
	access(d.AccessToken, 401)
	access(login().AccessToken, 200)
	admin := auth.NewTokenManager(config.JWTConfig{Issuer: "test", Audience: "admin", Secret: "admin-test-secret-12345678901234567", AccessTTL: time.Hour, RefreshTTL: time.Hour * 24})
	adminToken, _, e := admin.IssueAccessToken(user.ID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 0)
	if e != nil {
		t.Fatal(e)
	}
	access(adminToken, 401)
}
