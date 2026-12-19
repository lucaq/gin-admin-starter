package repository

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/system/model"
)

func TestUpdateRoleInvalidatesAssignedUserSessions(t *testing.T) {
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
		&model.Department{},
		&model.Role{},
		&model.User{},
		&model.UserRole{},
		&model.RoleScopeDepartment{},
		&model.PermissionNode{},
		&model.RolePermission{},
		&model.Session{},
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
	role := model.Role{
		Code: "operator", Name: "Operator", Level: 20,
		DataScope: model.DataScopeAll, Status: model.StatusEnabled,
	}
	if err := db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{
		Username: "operator", PasswordHash: "hash", Nickname: "Operator",
		PrimaryDepartmentID: departments[0].ID, Status: model.UserStatusActive,
		AuthVersion: 7,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	session := model.Session{
		ID: "session-1", FamilyID: "family-1", UserID: user.ID,
		RefreshTokenHash: "refresh-hash", AuthVersion: user.AuthVersion,
		ExpiresAt: time.Now().UTC().Add(time.Hour), LastSeenAt: time.Now().UTC(),
	}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}

	repo := New(db)
	updated, err := repo.UpdateRole(context.Background(), role.ID, RoleWrite{
		Name: role.Name, Code: role.Code, Level: role.Level,
		DataScope: model.DataScopeCustom, Status: role.Status,
		DepartmentIDs: []uint64{departments[1].ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Role.DataScope != model.DataScopeCustom || len(updated.DepartmentIDs) != 1 || updated.DepartmentIDs[0] != departments[1].ID {
		t.Fatalf("updated role = %+v", updated)
	}
	if err := db.First(&user, user.ID).Error; err != nil {
		t.Fatal(err)
	}
	if user.AuthVersion != 8 {
		t.Fatalf("auth version = %d, want 8", user.AuthVersion)
	}
	if err := db.First(&session, "id = ?", session.ID).Error; err != nil {
		t.Fatal(err)
	}
	if session.RevokedAt == nil {
		t.Fatal("assigned user's refresh session was not revoked")
	}
}
