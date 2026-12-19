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

func TestUserServiceAppliesDepartmentAndChildrenScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, dbErr := db.DB(); dbErr != nil {
		t.Fatal(dbErr)
	} else {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.Department{}, &model.Job{}, &model.Role{}, &model.User{},
		&model.UserRole{}, &model.UserJob{}, &model.RoleScopeDepartment{},
	); err != nil {
		t.Fatal(err)
	}

	root := model.Department{Code: "root", Name: "Root", Status: model.StatusEnabled}
	if err := db.Create(&root).Error; err != nil {
		t.Fatal(err)
	}
	actorDepartment := model.Department{ParentID: &root.ID, Code: "ops", Name: "Operations", Status: model.StatusEnabled}
	if err := db.Create(&actorDepartment).Error; err != nil {
		t.Fatal(err)
	}
	childDepartment := model.Department{ParentID: &actorDepartment.ID, Code: "ops-child", Name: "Operations child", Status: model.StatusEnabled}
	otherDepartment := model.Department{ParentID: &root.ID, Code: "sales", Name: "Sales", Status: model.StatusEnabled}
	if err := db.Create(&childDepartment).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&otherDepartment).Error; err != nil {
		t.Fatal(err)
	}

	role := model.Role{
		Code: "department-manager", Name: "Department manager", Level: 20,
		DataScope: model.DataScopeDepartmentChild, Status: model.StatusEnabled,
	}
	if err := db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	actor := model.User{Username: "manager", PasswordHash: "hash", Nickname: "Manager", PrimaryDepartmentID: actorDepartment.ID, Status: model.UserStatusActive}
	sameDepartment := model.User{Username: "same", PasswordHash: "hash", Nickname: "Same", PrimaryDepartmentID: actorDepartment.ID, Status: model.UserStatusActive}
	childUser := model.User{Username: "child", PasswordHash: "hash", Nickname: "Child", PrimaryDepartmentID: childDepartment.ID, Status: model.UserStatusActive}
	otherUser := model.User{Username: "other", PasswordHash: "hash", Nickname: "Other", PrimaryDepartmentID: otherDepartment.ID, Status: model.UserStatusActive}
	if err := db.Create(&[]model.User{actor, sameDepartment, childUser, otherUser}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("username = ?", actor.Username).First(&actor).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.UserRole{UserID: actor.ID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}

	userService := NewUserService(repository.New(db), 10, authorizationProjectionStub{})
	result, err := userService.List(context.Background(), actor, ListUsersInput{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if result.Total != 3 {
		t.Fatalf("List() total = %d, want actor department and child users only", result.Total)
	}
	for _, item := range result.Items {
		if item.Username == otherUser.Username {
			t.Fatal("user outside the actor's department subtree leaked into the list")
		}
	}

	if err := db.Where("username = ?", otherUser.Username).First(&otherUser).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := userService.Detail(context.Background(), actor, otherUser.ID); !errors.Is(err, ErrUserDataScope) {
		t.Fatalf("Detail() error = %v, want ErrUserDataScope", err)
	}
	actor.IsSuperAdmin = true
	allUsers, err := userService.List(context.Background(), actor, ListUsersInput{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("super administrator List() error = %v", err)
	}
	if allUsers.Total != 4 {
		t.Fatalf("super administrator List() total = %d, want 4", allUsers.Total)
	}
}

func TestUserServiceCombinesSelfAndCustomDepartmentScopes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, dbErr := db.DB(); dbErr != nil {
		t.Fatal(dbErr)
	} else {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.Department{}, &model.Job{}, &model.Role{}, &model.User{},
		&model.UserRole{}, &model.UserJob{}, &model.RoleScopeDepartment{},
	); err != nil {
		t.Fatal(err)
	}

	actorDepartment := model.Department{Code: "actor", Name: "Actor", Status: model.StatusEnabled}
	customDepartment := model.Department{Code: "custom", Name: "Custom", Status: model.StatusEnabled}
	otherDepartment := model.Department{Code: "other", Name: "Other", Status: model.StatusEnabled}
	if err := db.Create(&[]model.Department{actorDepartment, customDepartment, otherDepartment}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("code = ?", actorDepartment.Code).First(&actorDepartment).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("code = ?", customDepartment.Code).First(&customDepartment).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("code = ?", otherDepartment.Code).First(&otherDepartment).Error; err != nil {
		t.Fatal(err)
	}

	selfRole := model.Role{Code: "self", Name: "Self", Level: 30, DataScope: model.DataScopeSelf, Status: model.StatusEnabled}
	customRole := model.Role{Code: "custom", Name: "Custom", Level: 30, DataScope: model.DataScopeCustom, Status: model.StatusEnabled}
	if err := db.Create(&selfRole).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&customRole).Error; err != nil {
		t.Fatal(err)
	}
	actor := model.User{Username: "actor", PasswordHash: "hash", Nickname: "Actor", PrimaryDepartmentID: actorDepartment.ID, Status: model.UserStatusActive}
	customUser := model.User{Username: "custom", PasswordHash: "hash", Nickname: "Custom", PrimaryDepartmentID: customDepartment.ID, Status: model.UserStatusActive}
	otherUser := model.User{Username: "other", PasswordHash: "hash", Nickname: "Other", PrimaryDepartmentID: otherDepartment.ID, Status: model.UserStatusActive}
	if err := db.Create(&actor).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&customUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&otherUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]model.UserRole{{UserID: actor.ID, RoleID: selfRole.ID}, {UserID: actor.ID, RoleID: customRole.ID}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.RoleScopeDepartment{RoleID: customRole.ID, DepartmentID: customDepartment.ID}).Error; err != nil {
		t.Fatal(err)
	}

	userService := NewUserService(repository.New(db), 10, authorizationProjectionStub{})
	result, err := userService.List(context.Background(), actor, ListUsersInput{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if result.Total != 2 {
		t.Fatalf("List() total = %d, want self plus custom department", result.Total)
	}
}
