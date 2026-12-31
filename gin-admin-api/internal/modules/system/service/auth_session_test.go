package service

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/platform/auth"
	"gin-admin-api/internal/platform/session"
)

func TestAdminSessionPolicyAndCache(t *testing.T) {
	addr := os.Getenv("AUTH_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set AUTH_TEST_REDIS_ADDR to isolated Redis")
	}
	ctx := context.Background()
	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	if e = db.AutoMigrate(&model.User{}, &model.Session{}); e != nil {
		t.Fatal(e)
	}
	u := model.User{Username: "admin", PasswordHash: "hash", Nickname: "Admin", PrimaryDepartmentID: 1, Status: model.UserStatusActive, AuthVersion: 1}
	if e = db.Create(&u).Error; e != nil {
		t.Fatal(e)
	}
	cfg := config.AdminAuthConfig{SessionIdleTTL: 30 * time.Minute, SessionMaxTTL: 24 * time.Hour}
	repo := repository.New(db, cfg)
	manager := auth.NewTokenManager(config.JWTConfig{Issuer: "test", Audience: "admin", Secret: "test-admin-secret-12345678901234567", AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour})
	store := session.NewStore(client, "test:admin:"+t.Name()+":")
	svc := NewAdminAuthService(repo, manager, cfg, store)
	create := func(id string, seen, created time.Time) (string, string) {
		t.Helper()
		access, _, e := manager.IssueAccessToken(u.ID, id, u.AuthVersion)
		if e != nil {
			t.Fatal(e)
		}
		refresh, hash, exp, e := manager.NewRefreshToken(id)
		if e != nil {
			t.Fatal(e)
		}
		row := model.Session{ID: id, FamilyID: id, UserID: u.ID, AuthVersion: u.AuthVersion, RefreshTokenHash: hash, ExpiresAt: exp, LastSeenAt: seen, CreatedAt: created}
		if e = db.Create(&row).Error; e != nil {
			t.Fatal(e)
		}
		if e = store.Put(ctx, id, u.ID, time.Hour); e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = store.Delete(context.Background(), id) })
		return access, refresh
	}
	expect := func(got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("error=%v want %v", got, want)
		}
	}
	now := time.Now().UTC()
	access, refresh := create("boundary", now, now)
	at := now.Add(20 * time.Minute)
	svc.now = func() time.Time { return at }
	_, e = svc.Authenticate(ctx, access)
	expect(e, nil)
	at = now.Add(50*time.Minute - time.Nanosecond)
	_, e = svc.Authenticate(ctx, access, true)
	expect(e, nil)
	at = now.Add(50 * time.Minute)
	_, e = svc.Authenticate(ctx, access, true)
	expect(e, ErrSessionInvalid)
	_, e = svc.Refresh(ctx, refresh)
	expect(e, ErrSessionInvalid)
	access, refresh = create("absolute-boundary", now.Add(24*time.Hour-time.Minute), now)
	at = now.Add(24 * time.Hour)
	_, e = svc.Authenticate(ctx, access, true)
	expect(e, ErrSessionInvalid)
	_, e = svc.Refresh(ctx, refresh)
	expect(e, ErrSessionInvalid)
	svc.now = time.Now
	a, r := create("a", now.Add(-time.Minute), now.Add(-time.Hour))
	b, br := create("b", now, now)
	_, e = svc.Authenticate(ctx, a)
	expect(e, nil)
	before, e := repo.SessionByID(ctx, "a")
	if e != nil {
		t.Fatal(e)
	}
	pair, e := svc.Refresh(ctx, r)
	expect(e, nil)
	after, e := repo.SessionByID(ctx, "a")
	if e != nil {
		t.Fatal(e)
	}
	if !after.ExpiresAt.Equal(before.ExpiresAt) || !after.LastSeenAt.Equal(before.LastSeenAt) {
		t.Fatal("refresh modified absolute deadline or last seen")
	}
	if pair.RefreshToken == r {
		t.Fatal("refresh not rotated")
	}
	_, e = svc.Authenticate(ctx, a)
	expect(e, nil)
	// Logout is limited to the current session and keeps its audit row.
	if e = svc.Logout(ctx, "a"); e != nil {
		t.Fatal(e)
	}
	revoked, e := repo.SessionByID(ctx, "a")
	if e != nil || revoked.RevokedAt == nil {
		t.Fatal("logout did not retain a revoked audit row")
	}
	if present, e := store.Exists(ctx, "a", u.ID); e != nil || present {
		t.Fatal("logout did not delete Redis key")
	}
	_, e = svc.Authenticate(ctx, a)
	expect(e, ErrSessionInvalid)
	_, e = svc.Refresh(ctx, pair.RefreshToken)
	expect(e, ErrSessionInvalid)
	_, e = svc.Authenticate(ctx, b)
	expect(e, nil)
	idle, ir := create("idle", now.Add(-31*time.Minute), now.Add(-time.Hour))
	_, e = svc.Authenticate(ctx, idle)
	expect(e, ErrSessionInvalid)
	_, e = svc.Refresh(ctx, ir)
	expect(e, ErrSessionInvalid)
	absolute, ar := create("absolute", now, now.Add(-25*time.Hour))
	_, e = svc.Authenticate(ctx, absolute)
	expect(e, ErrSessionInvalid)
	_, e = svc.Refresh(ctx, ar)
	expect(e, ErrSessionInvalid)
	rows, e := repo.ListUserSessions(ctx, u.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		if row.ID == "idle" || row.ID == "absolute" {
			t.Fatal("expired session listed as active")
		}
	}
	closed := redis.NewClient(&redis.Options{Addr: addr})
	_ = closed.Close()
	svc.sessions = session.NewStore(closed, "test:admin:"+t.Name()+":")
	_, e = svc.Authenticate(ctx, b)
	expect(e, ErrSessionUnavailable)
	_, e = svc.Refresh(ctx, br)
	expect(e, ErrSessionUnavailable)
	svc.sessions = store
	newPair, e := svc.Refresh(ctx, br)
	expect(e, nil)
	_, e = svc.Refresh(ctx, br)
	expect(e, ErrSessionInvalid)
	_, e = svc.Authenticate(ctx, newPair.AccessToken)
	expect(e, ErrSessionInvalid)
}
