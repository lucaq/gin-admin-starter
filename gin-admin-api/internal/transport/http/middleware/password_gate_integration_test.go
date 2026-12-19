package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type passwordGateSessionStub struct{}

func (passwordGateSessionStub) Put(context.Context, string, uint64, time.Duration) error { return nil }
func (passwordGateSessionStub) Exists(context.Context, string, uint64) (bool, error) {
	return true, nil
}
func (passwordGateSessionStub) Delete(context.Context, string) error { return nil }

// Exercise the actual JWT → SQL user → session → middleware path, with only
// the Redis-existence check stubbed. A refreshed token cannot bypass the gate.
func TestAuthenticatedPasswordGateUsesCurrentUserState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	sqlDB.SetMaxOpenConns(1)
	if err = db.AutoMigrate(&model.User{}, &model.Session{}); err != nil {
		t.Fatal(err)
	}
	user := model.User{Username: "admin", PasswordHash: "test-hash", Nickname: "Admin", PrimaryDepartmentID: 1, Status: model.UserStatusActive, AuthVersion: 1, MustChangePassword: true}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	policy := config.AdminAuthConfig{SessionIdleTTL: 30 * time.Minute, SessionMaxTTL: 24 * time.Hour}
	repo := repository.New(db, policy)
	tokens := auth.NewTokenManager(config.JWTConfig{Issuer: "test", Audience: "admin", Secret: "test-admin-gate-secret-123456789", AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour})
	svc := service.NewAdminAuthService(repo, tokens, policy, passwordGateSessionStub{})
	id := "password-gate-test"
	refresh, hash, expires, err := tokens.NewRefreshToken(id)
	if err != nil {
		t.Fatal(err)
	}
	access, _, err := tokens.IssueAccessToken(user.ID, id, user.AuthVersion)
	if err != nil {
		t.Fatal(err)
	}
	row := model.Session{ID: id, FamilyID: id, UserID: user.ID, AuthVersion: user.AuthVersion, RefreshTokenHash: hash, ExpiresAt: expires, LastSeenAt: time.Now().UTC()}
	if err = db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	group := router.Group("/api/admin/v1", AuthenticateAdmin(svc))
	group.GET("/users", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	group.GET("/auth/me", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	group.PUT("/auth/password", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	request := func(method, path, token string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want || (want == 403 && !strings.Contains(res.Body.String(), "MUST_CHANGE_PASSWORD")) {
			t.Fatalf("%s %s status/body = %d %s, want %d", method, path, res.Code, res.Body, want)
		}
	}
	request("GET", "/api/admin/v1/users", access, 403)
	request("GET", "/api/admin/v1/auth/me", access, 204)
	request("PUT", "/api/admin/v1/auth/password", access, 204)
	pair, err := svc.Refresh(context.Background(), refresh)
	if err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/admin/v1/users", pair.AccessToken, 403)
	// The authenticated principal is reloaded from SQL, not a client-side or JWT flag.
	if err = db.Model(&user).Update("must_change_password", false).Error; err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/admin/v1/users", pair.AccessToken, 204)
}
