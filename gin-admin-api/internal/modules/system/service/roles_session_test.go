package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	platformauth "gin-admin-api/internal/platform/auth"
)

type availableTestSessionStore struct{}

func (availableTestSessionStore) Put(context.Context, string, uint64, time.Duration) error {
	return nil
}
func (availableTestSessionStore) Exists(context.Context, string, uint64) (bool, error) {
	return true, nil
}
func (availableTestSessionStore) Delete(context.Context, string) error { return nil }

func TestRoleScopeChangeRejectsExistingAccessAndRefreshTokens(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err != nil {
		t.Fatal(err)
	} else {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.Department{}, &model.Role{}, &model.User{}, &model.UserRole{},
		&model.RoleScopeDepartment{}, &model.PermissionNode{}, &model.RolePermission{}, &model.Session{},
	); err != nil {
		t.Fatal(err)
	}
	departments := []model.Department{
		{Code: "ops", Name: "Operations", Status: model.StatusEnabled},
		{Code: "warehouse", Name: "Warehouse", Status: model.StatusEnabled},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatal(err)
	}
	role := model.Role{Code: "operator", Name: "Operator", Level: 20, DataScope: model.DataScopeAll, Status: model.StatusEnabled}
	if err := db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{
		Username: "operator", PasswordHash: "hash", Nickname: "Operator",
		PrimaryDepartmentID: departments[0].ID, Status: model.UserStatusActive, AuthVersion: 7,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	tokens := platformauth.NewTokenManager(config.JWTConfig{
		Issuer: "admin-test", Audience: "admin-web", Secret: "admin-secret-12345678901234567890",
		AccessTTL: time.Minute, RefreshTTL: time.Hour,
	})
	accessToken, _, err := tokens.IssueAccessToken(user.ID, "session-1", user.AuthVersion)
	if err != nil {
		t.Fatal(err)
	}
	refreshToken, refreshHash, refreshExpiry, err := tokens.NewRefreshToken("session-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Session{
		ID: "session-1", FamilyID: "family-1", UserID: user.ID,
		RefreshTokenHash: refreshHash, AuthVersion: user.AuthVersion,
		ExpiresAt: refreshExpiry, LastSeenAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	repo := repository.New(db)
	authService := NewAdminAuthService(repo, tokens, config.AdminAuthConfig{}, availableTestSessionStore{})
	if _, err := authService.Authenticate(context.Background(), accessToken); err != nil {
		t.Fatalf("existing access token should be valid before role change: %v", err)
	}
	if _, err := repo.UpdateRole(context.Background(), role.ID, repository.RoleWrite{
		Name: role.Name, Code: role.Code, Level: role.Level,
		DataScope: model.DataScopeCustom, Status: role.Status,
		DepartmentIDs: []uint64{departments[1].ID},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := authService.Authenticate(context.Background(), accessToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Authenticate() error = %v, want ErrSessionInvalid", err)
	}
	if _, err := authService.Refresh(context.Background(), refreshToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("Refresh() error = %v, want ErrSessionInvalid", err)
	}
}
