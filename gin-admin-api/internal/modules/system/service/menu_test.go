package service

import (
	"testing"

	"gin-admin-api/internal/modules/system/model"
)

func pointer[T any](value T) *T { return &value }

func TestBuildMenusSupportsThreeLevels(t *testing.T) {
	nodes := []model.PermissionNode{
		{ID: 1, Type: model.PermissionDirectory, Title: "系统管理", RouteName: pointer("System"), Path: "/system", ComponentKey: "ParentView", Status: model.StatusEnabled},
		{ID: 2, ParentID: pointer(uint64(1)), Type: model.PermissionDirectory, Title: "账户", RouteName: pointer("Accounts"), Path: "accounts", ComponentKey: "ParentView", Status: model.StatusEnabled},
		{ID: 3, ParentID: pointer(uint64(2)), Type: model.PermissionMenu, Title: "用户", RouteName: pointer("Users"), Path: "users", ComponentKey: "UserView", Status: model.StatusEnabled},
		{ID: 4, ParentID: pointer(uint64(3)), Type: model.PermissionAction, Title: "新增", PermissionCode: pointer("user:add"), Status: model.StatusEnabled},
	}
	menus, err := BuildMenus(nodes)
	if err != nil {
		t.Fatalf("BuildMenus() error = %v", err)
	}
	if len(menus) != 1 || len(menus[0].Children) != 1 || len(menus[0].Children[0].Children) != 1 {
		t.Fatalf("menus = %+v", menus)
	}
	permissions := Permissions(nodes, false)
	if len(permissions) != 1 || permissions[0] != "user:add" {
		t.Fatalf("permissions = %v", permissions)
	}
}

func TestBuildMenusRejectsUnknownComponent(t *testing.T) {
	nodes := []model.PermissionNode{{
		ID: 1, Type: model.PermissionMenu, Title: "危险组件", RouteName: pointer("Unknown"), Path: "/unknown", ComponentKey: "../../evil",
	}}
	if _, err := BuildMenus(nodes); err == nil {
		t.Fatal("BuildMenus() expected an error")
	}
}

func TestInternalNavigationOnly(t *testing.T) {
	for _, path := range []string{"//external", "https://external", "javascript:alert(1)", "/\\external", "/%2fexternal"} {
		if localRoute(path) {
			t.Error(path)
		}
	}
	for _, path := range []string{"", "users", "/users/:id", "/tasks?name=request"} {
		if !localRoute(path) {
			t.Error(path)
		}
	}
}
