package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/system/model"
)

func monitoringTestRepository(t *testing.T) *Repository {
	t.Helper()
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open() error = %v", err)
	}
	if err := database.AutoMigrate(&model.Department{}, &model.User{}, &model.Session{}, &model.OperationLog{}); err != nil {
		t.Fatalf("AutoMigrate() error = %v", err)
	}
	return New(database)
}

func TestListOnlineSessionsFiltersRevokedExpiredAndKeyword(t *testing.T) {
	repo := monitoringTestRepository(t)
	ctx := context.Background()
	now := time.Now().UTC()
	department := model.Department{Code: "ops", Name: "运营中心", Status: model.StatusEnabled}
	if err := repo.db.WithContext(ctx).Create(&department).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	users := []model.User{
		{Username: "operator", PasswordHash: "hash", Nickname: "运营专员", PrimaryDepartmentID: department.ID, Status: model.UserStatusActive},
		{Username: "service", PasswordHash: "hash", Nickname: "客服专员", PrimaryDepartmentID: department.ID, Status: model.UserStatusActive},
	}
	if err := repo.db.WithContext(ctx).Create(&users).Error; err != nil {
		t.Fatalf("create users: %v", err)
	}
	revokedAt := now.Add(-time.Minute)
	sessions := []model.Session{
		{ID: "online", FamilyID: "family-1", UserID: users[0].ID, RefreshTokenHash: "hash-1", IPAddress: "192.0.2.10", ExpiresAt: now.Add(time.Hour), LastSeenAt: now, CreatedAt: now.Add(-time.Hour)},
		{ID: "revoked", FamilyID: "family-2", UserID: users[0].ID, RefreshTokenHash: "hash-2", IPAddress: "192.0.2.11", ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt, LastSeenAt: now},
		{ID: "expired", FamilyID: "family-3", UserID: users[1].ID, RefreshTokenHash: "hash-3", IPAddress: "192.0.2.12", ExpiresAt: now.Add(-time.Hour), LastSeenAt: now},
	}
	if err := repo.db.WithContext(ctx).Create(&sessions).Error; err != nil {
		t.Fatalf("create sessions: %v", err)
	}

	rows, total, err := repo.ListOnlineSessions(ctx, OnlineSessionFilter{Keyword: "192.0.2.10", Limit: 20})
	if err != nil {
		t.Fatalf("ListOnlineSessions() error = %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].Session.ID != "online" || rows[0].Username != "operator" || rows[0].DepartmentName != "运营中心" || rows[0].DepartmentCode != "ops" {
		t.Fatalf("total = %d, rows = %+v", total, rows)
	}
}

func TestRevokeOnlineSessionIsSingleUse(t *testing.T) {
	repo := monitoringTestRepository(t)
	ctx := context.Background()
	now := time.Now().UTC()
	department := model.Department{Code: "ops", Name: "运营中心", Status: model.StatusEnabled}
	if err := repo.db.WithContext(ctx).Create(&department).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{Username: "operator", PasswordHash: "hash", Nickname: "运营专员", PrimaryDepartmentID: department.ID, Status: model.UserStatusActive}
	if err := repo.db.WithContext(ctx).Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	session := model.Session{ID: "online", FamilyID: "family", UserID: user.ID, RefreshTokenHash: "hash", ExpiresAt: now.Add(time.Hour), LastSeenAt: now}
	if err := repo.db.WithContext(ctx).Create(&session).Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.RevokeOnlineSession(ctx, session.ID); err != nil {
		t.Fatalf("first revoke error = %v", err)
	}
	if err := repo.RevokeOnlineSession(ctx, session.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second revoke error = %v, want ErrNotFound", err)
	}
}

func TestListUserSessionsFiltersRevokedAndExpired(t *testing.T) {
	repo := monitoringTestRepository(t)
	ctx := context.Background()
	now := time.Now().UTC()
	department := model.Department{Code: "security", Name: "安全中心", Status: model.StatusEnabled}
	if err := repo.db.WithContext(ctx).Create(&department).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{Username: "security-user", PasswordHash: "hash", Nickname: "安全用户", PrimaryDepartmentID: department.ID, Status: model.UserStatusActive}
	if err := repo.db.WithContext(ctx).Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	revokedAt := now.Add(-time.Minute)
	sessions := []model.Session{
		{ID: "active-own", FamilyID: "own-family-1", UserID: user.ID, RefreshTokenHash: "own-hash-1", ExpiresAt: now.Add(time.Hour), LastSeenAt: now},
		{ID: "expired-own", FamilyID: "own-family-2", UserID: user.ID, RefreshTokenHash: "own-hash-2", ExpiresAt: now.Add(-time.Hour), LastSeenAt: now},
		{ID: "revoked-own", FamilyID: "own-family-3", UserID: user.ID, RefreshTokenHash: "own-hash-3", ExpiresAt: now.Add(time.Hour), LastSeenAt: now, RevokedAt: &revokedAt},
	}
	if err := repo.db.WithContext(ctx).Create(&sessions).Error; err != nil {
		t.Fatal(err)
	}

	items, err := repo.ListUserSessions(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListUserSessions() error = %v", err)
	}
	if len(items) != 1 || items[0].ID != "active-own" {
		t.Fatalf("sessions = %+v", items)
	}
}

func TestListFilteredOperationLogsAppliesResultAndTime(t *testing.T) {
	repo := monitoringTestRepository(t)
	ctx := context.Background()
	now := time.Now().UTC()
	logs := []model.OperationLog{
		{RequestID: "request-1", OperatorName: "admin", Action: "user:update", Method: "PUT", Route: "/users/:id", IPAddress: "192.0.2.1", Result: "SUCCESS", CreatedAt: now},
		{RequestID: "request-2", OperatorName: "operator", Action: "user:list", Method: "GET", Route: "/users", IPAddress: "192.0.2.2", Result: "FAILED", CreatedAt: now.Add(-2 * time.Hour)},
	}
	if err := repo.db.WithContext(ctx).Create(&logs).Error; err != nil {
		t.Fatalf("create logs: %v", err)
	}
	from := now.Add(-time.Hour)
	rows, total, err := repo.ListFilteredOperationLogs(ctx, OperationLogFilter{
		Keyword: "admin", Result: "SUCCESS", From: &from, Limit: 20,
	})
	if err != nil {
		t.Fatalf("ListFilteredOperationLogs() error = %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].RequestID != "request-1" {
		t.Fatalf("total = %d, rows = %+v", total, rows)
	}
}
