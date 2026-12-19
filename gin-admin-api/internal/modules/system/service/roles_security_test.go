package service

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

type authorizationProjectionStub struct{}

func (authorizationProjectionStub) Rebuild(context.Context) error { return nil }

type roleSecurityFixture struct {
	service    *RoleService
	db         *gorm.DB
	actor      AdminPrincipal
	actorRole  model.Role
	targetRole model.Role
	ownedIDs   []uint64
	unownedID  uint64
}

func newRoleSecurityFixture(t *testing.T) roleSecurityFixture {
	t.Helper()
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
		&model.Department{}, &model.Job{}, &model.Role{}, &model.PermissionNode{}, &model.User{},
		&model.UserRole{}, &model.UserJob{}, &model.RolePermission{}, &model.RoleScopeDepartment{}, &model.Session{},
	); err != nil {
		t.Fatal(err)
	}
	department := model.Department{Code: "ops", Name: "Operations", Status: model.StatusEnabled}
	if err := db.Create(&department).Error; err != nil {
		t.Fatal(err)
	}
	actorRole := model.Role{Code: "role_admin", Name: "Role admin", Level: 10, DataScope: model.DataScopeDepartment, Status: model.StatusEnabled}
	targetRole := model.Role{Code: "operator", Name: "Operator", Level: 20, DataScope: model.DataScopeDepartment, Status: model.StatusEnabled}
	if err := db.Create(&actorRole).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&targetRole).Error; err != nil {
		t.Fatal(err)
	}
	actorUser := model.User{Username: "role-admin", PasswordHash: "hash", Nickname: "Role admin", PrimaryDepartmentID: department.ID, Status: model.UserStatusActive}
	if err := db.Create(&actorUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.UserRole{UserID: actorUser.ID, RoleID: actorRole.ID}).Error; err != nil {
		t.Fatal(err)
	}
	directory := model.PermissionNode{Type: model.PermissionDirectory, Title: "System", RouteName: stringPointer("System"), Path: "/system", ComponentKey: "ParentView", Status: model.StatusEnabled}
	if err := db.Create(&directory).Error; err != nil {
		t.Fatal(err)
	}
	menu := model.PermissionNode{ParentID: &directory.ID, Type: model.PermissionMenu, Title: "Roles", RouteName: stringPointer("Roles"), Path: "roles", ComponentKey: "RoleView", Status: model.StatusEnabled}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	ownedCode, unownedCode := "roles:edit", "user:del"
	ownedAction := model.PermissionNode{ParentID: &menu.ID, Type: model.PermissionAction, Title: "Edit roles", PermissionCode: &ownedCode, Status: model.StatusEnabled}
	unownedAction := model.PermissionNode{ParentID: &menu.ID, Type: model.PermissionAction, Title: "Delete users", PermissionCode: &unownedCode, Status: model.StatusEnabled}
	if err := db.Create(&ownedAction).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&unownedAction).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []uint64{directory.ID, menu.ID, ownedAction.ID} {
		if err := db.Create(&model.RolePermission{RoleID: actorRole.ID, PermissionNodeID: id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return roleSecurityFixture{
		service: NewRoleService(repository.New(db), authorizationProjectionStub{}),
		db:      db,
		actor:   AdminPrincipal{User: actorUser}, actorRole: actorRole, targetRole: targetRole,
		ownedIDs: []uint64{directory.ID, menu.ID, ownedAction.ID}, unownedID: unownedAction.ID,
	}
}

func TestNonSuperAdminCannotManageOwnRole(t *testing.T) {
	fixture := newRoleSecurityFixture(t)
	ctx := context.Background()
	enabled := true
	input := RoleInput{Name: fixture.actorRole.Name, Code: fixture.actorRole.Code, Level: fixture.actorRole.Level, DataScope: fixture.actorRole.DataScope, Enabled: &enabled}
	tests := []struct {
		name string
		run  func() error
	}{
		{"update", func() error {
			_, err := fixture.service.Update(ctx, fixture.actor, fixture.actorRole.ID, input)
			return err
		}},
		{"status", func() error {
			_, err := fixture.service.SetStatus(ctx, fixture.actor, fixture.actorRole.ID, true)
			return err
		}},
		{"delete", func() error { _, err := fixture.service.Delete(ctx, fixture.actor, fixture.actorRole.ID); return err }},
		{"permissions", func() error {
			_, err := fixture.service.ReplacePermissions(ctx, fixture.actor, fixture.actorRole.ID, fixture.ownedIDs)
			return err
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.run(); !errors.Is(err, ErrForbidden) {
				t.Fatalf("error = %v, want ErrForbidden", err)
			}
		})
	}
}

func TestNonSuperAdminCanOnlyGrantOwnEffectivePermissionNodes(t *testing.T) {
	fixture := newRoleSecurityFixture(t)
	ctx := context.Background()
	if err := fixture.service.ensurePermissionGrantAuthority(ctx, fixture.actor, fixture.ownedIDs); err != nil {
		t.Fatalf("owned permission subset rejected: %v", err)
	}
	if err := fixture.service.ensurePermissionGrantAuthority(ctx, fixture.actor, append(fixture.ownedIDs, fixture.unownedID)); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unowned permission error = %v, want ErrForbidden", err)
	}
	if _, err := fixture.service.ReplacePermissions(ctx, fixture.actor, fixture.targetRole.ID, []uint64{fixture.unownedID}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ReplacePermissions() error = %v, want ErrForbidden", err)
	}
	super := fixture.actor
	super.User.IsSuperAdmin = true
	if err := fixture.service.ensurePermissionGrantAuthority(ctx, super, []uint64{fixture.unownedID}); err != nil {
		t.Fatalf("super administrator permission grant rejected: %v", err)
	}
}

func TestSystemRoleIsNeverAssignableOrManageable(t *testing.T) {
	fixture := newRoleSecurityFixture(t)
	ctx := context.Background()
	systemRole := model.Role{
		Code: "super_admin", Name: "Super administrator", Level: 1,
		DataScope: model.DataScopeAll, Status: model.StatusEnabled, IsSystem: true,
	}
	if err := fixture.db.Create(&systemRole).Error; err != nil {
		t.Fatal(err)
	}
	aggregate, err := fixture.service.repository.RoleAggregateByID(ctx, systemRole.ID)
	if err != nil {
		t.Fatal(err)
	}
	super := fixture.actor
	super.User.IsSuperAdmin = true
	if err := fixture.service.ensureAssignableRole(ctx, super, aggregate); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ensureAssignableRole() error = %v, want ErrForbidden", err)
	}
	if err := fixture.service.ensureManageableRole(ctx, super, aggregate); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ensureManageableRole() error = %v, want ErrForbidden", err)
	}
	dto, err := fixture.service.Get(ctx, super, systemRole.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if dto.Assignable || dto.Manageable {
		t.Fatalf("system role flags = assignable:%t manageable:%t, want both false", dto.Assignable, dto.Manageable)
	}
	userService := NewUserService(fixture.service.repository, 10, authorizationProjectionStub{})
	if err := userService.authorizeRoles(ctx, super.User, []uint64{systemRole.ID}); !errors.Is(err, ErrRoleLevel) {
		t.Fatalf("authorizeRoles() error = %v, want ErrRoleLevel", err)
	}
}
