package service

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"gin-admin-api/internal/modules/system/model"
)

type MenuMeta struct {
	Title       string   `json:"title"`
	Icon        string   `json:"icon,omitempty"`
	Hidden      bool     `json:"hidden,omitempty"`
	Affix       bool     `json:"affix,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	Breadcrumb  bool     `json:"breadcrumb,omitempty"`
	NoCache     bool     `json:"noCache,omitempty"`
}

type MenuItem struct {
	ID        uint64     `json:"id"`
	ParentID  uint64     `json:"parentId"`
	Path      string     `json:"path"`
	Name      string     `json:"name"`
	Component string     `json:"component"`
	Redirect  string     `json:"redirect,omitempty"`
	Meta      MenuMeta   `json:"meta"`
	Children  []MenuItem `json:"children,omitempty"`
}

var allowedComponents = map[string]struct{}{
	"ParentView": {}, "DashboardView": {}, "RoleView": {}, "UserView": {}, "MenuView": {},
	"DepartmentView": {}, "JobView": {}, "OnlineView": {}, "OperationLogView": {},
	"DictionaryView": {}, "TaskCenterView": {},
}

func Permissions(nodes []model.PermissionNode, superAdmin bool) []string {
	set := make(map[string]struct{})
	if superAdmin {
		set["*:*:*"] = struct{}{}
	}
	for _, node := range nodes {
		if node.Type == model.PermissionAction && node.PermissionCode != nil && *node.PermissionCode != "" {
			set[*node.PermissionCode] = struct{}{}
		}
	}
	permissions := make([]string, 0, len(set))
	for permission := range set {
		permissions = append(permissions, permission)
	}
	slices.Sort(permissions)
	return permissions
}

func BuildMenus(nodes []model.PermissionNode) ([]MenuItem, error) {
	taskReads := map[string]string{"TasksOverview": "task:overview", "TasksAsync": "task:list", "TasksSchedules": "task:schedule:list", "TasksExecutions": "task:execution:list", "TasksEvents": "task:event:list", "TasksWorkers": "task:worker:list", "TasksSettings": "task:limit:list"}
	granted := Permissions(nodes, false)
	children := make(map[uint64][]model.PermissionNode)
	for _, node := range nodes {
		if node.Type == model.PermissionAction || node.Hidden {
			continue
		}
		if _, ok := allowedComponents[node.ComponentKey]; !ok {
			return nil, fmt.Errorf("unknown component key %q", node.ComponentKey)
		}
		parentID := uint64(0)
		if node.ParentID != nil {
			parentID = *node.ParentID
		}
		children[parentID] = append(children[parentID], node)
	}
	for parentID, items := range children {
		slices.SortStableFunc(items, func(a, b model.PermissionNode) int {
			if a.Sort != b.Sort {
				return a.Sort - b.Sort
			}
			if a.ID < b.ID {
				return -1
			}
			if a.ID > b.ID {
				return 1
			}
			return 0
		})
		children[parentID] = items
	}

	visiting := make(map[uint64]bool)
	var build func(uint64) ([]MenuItem, error)
	build = func(parentID uint64) ([]MenuItem, error) {
		items := make([]MenuItem, 0, len(children[parentID]))
		for _, node := range children[parentID] {
			if visiting[node.ID] {
				return nil, fmt.Errorf("permission tree contains a cycle at node %d", node.ID)
			}
			visiting[node.ID] = true
			nested, err := build(node.ID)
			delete(visiting, node.ID)
			if err != nil {
				return nil, err
			}
			name := ""
			if node.RouteName != nil {
				name = *node.RouteName
			}
			if perm := taskReads[name]; perm != "" && !slices.Contains(granted, perm) {
				continue
			}
			if name == "Tasks" {
				if len(nested) == 0 {
					continue
				}
				node.Redirect = "/tasks/" + nested[0].Path
			}
			parent := uint64(0)
			if node.ParentID != nil {
				parent = *node.ParentID
			}
			if !localRoute(node.Path) || !localRoute(node.Redirect) {
				return nil, ErrValidation
			}
			items = append(items, MenuItem{
				ID: node.ID, ParentID: parent, Path: node.Path, Name: name, Component: node.ComponentKey, Redirect: node.Redirect,
				Meta:     MenuMeta{Title: node.Title, Icon: node.Icon, Hidden: node.Hidden, Breadcrumb: true, NoCache: !node.Cache},
				Children: nested,
			})
		}
		return items, nil
	}
	return build(0)
}

// Check both incoming edits and legacy menu rows before sending navigation
// targets to a browser. Relative child routes and /:parameters are valid.
func localRoute(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && !u.IsAbs() && u.Host == "" && strings.TrimSpace(raw) == raw && !strings.HasPrefix(raw, "//") && !strings.HasPrefix(u.Path, "//") && !strings.ContainsAny(u.Path, "\\\r\n\t")
}
