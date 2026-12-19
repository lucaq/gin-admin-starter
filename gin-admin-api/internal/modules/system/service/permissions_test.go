package service

import (
	"errors"
	"reflect"
	"testing"

	"gin-admin-api/internal/modules/system/model"
)

func TestNormalizePermissionSelectionAddsAncestors(t *testing.T) {
	nodes := []model.PermissionNode{
		{ID: 1, Type: model.PermissionDirectory, Status: model.StatusEnabled},
		{ID: 2, ParentID: pointer(uint64(1)), Type: model.PermissionMenu, Status: model.StatusEnabled},
		{ID: 3, ParentID: pointer(uint64(2)), Type: model.PermissionAction, Status: model.StatusEnabled},
	}

	got, err := NormalizePermissionSelection(nodes, []uint64{3})
	if err != nil {
		t.Fatalf("NormalizePermissionSelection() error = %v", err)
	}
	if want := []uint64{1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizePermissionSelection() = %v, want %v", got, want)
	}
}

func TestNormalizePermissionSelectionExpandsSelectedBranch(t *testing.T) {
	nodes := []model.PermissionNode{
		{ID: 1, Type: model.PermissionDirectory, Status: model.StatusEnabled},
		{ID: 2, ParentID: pointer(uint64(1)), Type: model.PermissionMenu, Status: model.StatusEnabled},
		{ID: 3, ParentID: pointer(uint64(2)), Type: model.PermissionAction, Status: model.StatusEnabled},
		{ID: 4, ParentID: pointer(uint64(2)), Type: model.PermissionAction, Status: model.StatusDisabled},
	}

	got, err := NormalizePermissionSelection(nodes, []uint64{2})
	if err != nil {
		t.Fatalf("NormalizePermissionSelection() error = %v", err)
	}
	if want := []uint64{1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("NormalizePermissionSelection() = %v, want %v", got, want)
	}
}

func TestNormalizePermissionSelectionRejectsDisabledAndUnknownNodes(t *testing.T) {
	nodes := []model.PermissionNode{{ID: 1, Type: model.PermissionMenu, Status: model.StatusDisabled}}
	for _, selected := range [][]uint64{{1}, {99}} {
		if _, err := NormalizePermissionSelection(nodes, selected); !errors.Is(err, ErrValidation) {
			t.Fatalf("NormalizePermissionSelection(%v) error = %v, want validation error", selected, err)
		}
	}
}

func TestBuildPermissionTreeRejectsCycleAndOrphan(t *testing.T) {
	tests := []struct {
		name  string
		nodes []PermissionNodeDTO
	}{
		{name: "cycle", nodes: []PermissionNodeDTO{{ID: 1, ParentID: 2}, {ID: 2, ParentID: 1}}},
		{name: "orphan", nodes: []PermissionNodeDTO{{ID: 1, ParentID: 99}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := BuildPermissionTree(test.nodes); !errors.Is(err, ErrValidation) {
				t.Fatalf("BuildPermissionTree() error = %v, want validation error", err)
			}
		})
	}
}

func TestBuildPermissionTreeSortsAndNests(t *testing.T) {
	nodes := []PermissionNodeDTO{
		{ID: 2, ParentID: 1, Sort: 2, Title: "child"},
		{ID: 3, Sort: 1, Title: "first"},
		{ID: 1, Sort: 2, Title: "second"},
	}
	tree, err := BuildPermissionTree(nodes)
	if err != nil {
		t.Fatalf("BuildPermissionTree() error = %v", err)
	}
	if len(tree) != 2 || tree[0].ID != 3 || tree[1].ID != 1 || len(tree[1].Children) != 1 || tree[1].Children[0].ID != 2 {
		t.Fatalf("BuildPermissionTree() = %+v", tree)
	}
}

func TestAllowedComponentUsesSameMenuRegistry(t *testing.T) {
	if !AllowedComponent("UserView") {
		t.Fatal("UserView should be allowed")
	}
	if AllowedComponent("TableView") {
		t.Fatal("frontend-only example components must not be exposed as server menus")
	}
	if AllowedComponent("../../arbitrary-file") {
		t.Fatal("arbitrary file path must not be allowed")
	}
}

func TestDashboardPermissionNodeIsProtected(t *testing.T) {
	for _, routeName := range []string{"Dashboard", "System", "SystemUsers", "SystemRoles", "SystemMenus", "SystemDepartments", "SystemJobs", "SystemDictionaries", "Monitor", "OnlineUsers", "OperationLogs"} {
		if !protectedPermissionNode(model.PermissionNode{RouteName: pointer(routeName)}) {
			t.Fatalf("%s must be protected", routeName)
		}
	}
	for _, permission := range []string{"user:list", "roles:edit", "menu:del", "dept:add", "job:edit", "dict:edit", "online:kick", "log:list"} {
		if !protectedPermissionNode(model.PermissionNode{PermissionCode: pointer(permission)}) {
			t.Fatalf("%s must be protected", permission)
		}
	}
	if protectedPermissionNode(model.PermissionNode{RouteName: pointer("BusinessPage")}) {
		t.Fatal("ordinary business pages must remain manageable")
	}
	if protectedPermissionNode(model.PermissionNode{PermissionCode: pointer("orders:list")}) {
		t.Fatal("ordinary business permissions must remain manageable")
	}
}
