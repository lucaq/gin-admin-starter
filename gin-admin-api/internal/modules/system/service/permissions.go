package service

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

var (
	routeNamePattern      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,99}$`)
	permissionCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*(?::[a-z][a-z0-9_-]*)+$`)
)

type PermissionNodeDTO struct {
	ID         uint64              `json:"id"`
	ParentID   uint64              `json:"parentId"`
	Type       string              `json:"type"`
	Title      string              `json:"title"`
	Name       string              `json:"name,omitempty"`
	Path       string              `json:"path,omitempty"`
	Component  string              `json:"component,omitempty"`
	Redirect   string              `json:"redirect,omitempty"`
	Icon       string              `json:"icon,omitempty"`
	Permission string              `json:"permission,omitempty"`
	Sort       int                 `json:"sort"`
	Hidden     bool                `json:"hidden"`
	Cache      bool                `json:"cache"`
	Enabled    bool                `json:"enabled"`
	CreatedAt  time.Time           `json:"createdAt"`
	Children   []PermissionNodeDTO `json:"children,omitempty"`
}

type PermissionNodeInput struct {
	ParentID   uint64               `json:"parentId"`
	Type       model.PermissionType `json:"type"`
	Title      string               `json:"title"`
	Name       string               `json:"name"`
	Path       string               `json:"path"`
	Component  string               `json:"component"`
	Redirect   string               `json:"redirect"`
	Icon       string               `json:"icon"`
	Permission string               `json:"permission"`
	Sort       int                  `json:"sort"`
	Hidden     bool                 `json:"hidden"`
	Cache      bool                 `json:"cache"`
	Enabled    *bool                `json:"enabled"`
}

type PermissionService struct {
	repository *repository.Repository
	projection AuthorizationProjection
}

func NewPermissionService(repo *repository.Repository, projection AuthorizationProjection) *PermissionService {
	return &PermissionService{repository: repo, projection: projection}
}

func (s *PermissionService) List(ctx context.Context, includeDisabled bool) ([]PermissionNodeDTO, error) {
	nodes, err := s.repository.ListPermissionNodes(ctx, includeDisabled)
	if err != nil {
		return nil, err
	}
	result := make([]PermissionNodeDTO, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, permissionDTO(node))
	}
	return result, nil
}

func (s *PermissionService) ListForActor(ctx context.Context, actor AdminPrincipal, includeDisabled bool) ([]PermissionNodeDTO, error) {
	if actor.User.IsSuperAdmin {
		return s.List(ctx, includeDisabled)
	}
	nodes, err := s.repository.PermissionNodesForUser(ctx, actor.User.ID, false)
	if err != nil {
		return nil, err
	}
	result := make([]PermissionNodeDTO, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, permissionDTO(node))
	}
	return result, nil
}

func (s *PermissionService) Tree(ctx context.Context, includeDisabled bool) ([]PermissionNodeDTO, error) {
	nodes, err := s.List(ctx, includeDisabled)
	if err != nil {
		return nil, err
	}
	return BuildPermissionTree(nodes)
}

func (s *PermissionService) TreeForActor(ctx context.Context, actor AdminPrincipal, includeDisabled bool) ([]PermissionNodeDTO, error) {
	nodes, err := s.ListForActor(ctx, actor, includeDisabled)
	if err != nil {
		return nil, err
	}
	return BuildPermissionTree(nodes)
}

func (s *PermissionService) Create(ctx context.Context, input PermissionNodeInput) (ChangeResult[PermissionNodeDTO], error) {
	node, err := s.validatedNode(ctx, 0, input)
	if err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	if err := s.repository.CreatePermissionNode(ctx, &node); err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	return s.changedNode(ctx, node.ID)
}

func (s *PermissionService) Update(ctx context.Context, id uint64, input PermissionNodeInput) (ChangeResult[PermissionNodeDTO], error) {
	currentNode, err := s.repository.PermissionNodeByID(ctx, id)
	if err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	if protectedPermissionNode(currentNode) {
		return ChangeResult[PermissionNodeDTO]{}, ErrProtectedRecord
	}
	node, err := s.validatedNode(ctx, id, input)
	if err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	node.ID = id
	allNodes, err := s.repository.ListPermissionNodes(ctx, true)
	if err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	if node.Type == model.PermissionAction && len(DescendantIDs(allNodes, id)) > 0 {
		return ChangeResult[PermissionNodeDTO]{}, ErrValidation
	}
	if err := s.preventCycle(ctx, id, node.ParentID); err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	var disable []uint64
	if node.Status == model.StatusDisabled {
		disable = DescendantIDs(allNodes, id)
	}
	if err := s.repository.UpdatePermissionNode(ctx, node, disable); err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	return s.changedNode(ctx, id)
}

func (s *PermissionService) SetStatus(ctx context.Context, id uint64, enabled bool) (ChangeResult[PermissionNodeDTO], error) {
	currentNode, err := s.repository.PermissionNodeByID(ctx, id)
	if err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	if protectedPermissionNode(currentNode) && !enabled {
		return ChangeResult[PermissionNodeDTO]{}, ErrProtectedRecord
	}
	nodes, err := s.repository.ListPermissionNodes(ctx, true)
	if err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	descendants := DescendantIDs(nodes, id)
	status := model.StatusDisabled
	if enabled {
		status = model.StatusEnabled
		current, ok := permissionByID(nodes, id)
		if !ok {
			return ChangeResult[PermissionNodeDTO]{}, ErrValidation
		}
		for current.ParentID != nil {
			parent, ok := permissionByID(nodes, *current.ParentID)
			if !ok || parent.Status != model.StatusEnabled {
				return ChangeResult[PermissionNodeDTO]{}, ErrValidation
			}
			current = parent
		}
		descendants = nil
	}
	if err := s.repository.SetPermissionNodeStatus(ctx, id, status, descendants); err != nil {
		return ChangeResult[PermissionNodeDTO]{}, err
	}
	return s.changedNode(ctx, id)
}

func (s *PermissionService) Delete(ctx context.Context, id uint64) (ChangeResult[struct{}], error) {
	currentNode, err := s.repository.PermissionNodeByID(ctx, id)
	if err != nil {
		return ChangeResult[struct{}]{}, err
	}
	if protectedPermissionNode(currentNode) {
		return ChangeResult[struct{}]{}, ErrProtectedRecord
	}
	if err := s.repository.DeletePermissionNode(ctx, id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return ChangeResult[struct{}]{}, ErrReferencedRecord
		}
		return ChangeResult[struct{}]{}, err
	}
	result := ChangeResult[struct{}]{}
	result.ProjectionRebuildNeeded = s.projection == nil || s.projection.Rebuild(ctx) != nil
	return result, nil
}

func protectedPermissionNode(node model.PermissionNode) bool {
	if node.RouteName != nil {
		switch *node.RouteName {
		case "Dashboard", "System", "SystemUsers", "SystemRoles", "SystemMenus", "SystemDepartments", "SystemJobs", "SystemDictionaries", "Monitor", "OnlineUsers", "OperationLogs", "Tasks", "TasksOverview", "TasksAsync", "TasksSchedules", "TasksExecutions", "TasksEvents", "TasksWorkers", "TasksSettings":
			return true
		}
	}
	if node.PermissionCode != nil {
		if strings.HasPrefix(*node.PermissionCode, "task:") {
			return true
		}
		switch *node.PermissionCode {
		case "user:list", "user:add", "user:edit", "user:del", "user:reset",
			"roles:list", "roles:add", "roles:edit", "roles:del",
			"menu:list", "menu:add", "menu:edit", "menu:del",
			"dept:list", "dept:add", "dept:edit", "dept:del",
			"job:list", "job:add", "job:edit", "job:del",
			"dict:list", "dict:add", "dict:edit", "dict:del",
			"online:kick", "log:list":
			return true
		}
	}
	return false
}

func (s *PermissionService) validatedNode(ctx context.Context, exceptID uint64, input PermissionNodeInput) (model.PermissionNode, error) {
	input.Title, input.Name, input.Path = strings.TrimSpace(input.Title), strings.TrimSpace(input.Name), strings.TrimSpace(input.Path)
	input.Component, input.Redirect = strings.TrimSpace(input.Component), strings.TrimSpace(input.Redirect)
	if !localRoute(input.Path) || !localRoute(input.Redirect) {
		return model.PermissionNode{}, ErrValidation
	}
	input.Icon, input.Permission = strings.TrimSpace(input.Icon), strings.TrimSpace(input.Permission)
	if input.Title == "" || !validPermissionType(input.Type) || input.ParentID == exceptID && exceptID != 0 {
		return model.PermissionNode{}, ErrValidation
	}
	status := model.StatusEnabled
	if input.Enabled != nil && !*input.Enabled {
		status = model.StatusDisabled
	}
	node := model.PermissionNode{
		Type: input.Type, Title: input.Title, Sort: input.Sort, Hidden: input.Hidden,
		Cache: input.Cache, Status: status,
	}
	if input.ParentID != 0 {
		parent, err := s.repository.PermissionNodeByID(ctx, input.ParentID)
		if err != nil || parent.Type == model.PermissionAction {
			return model.PermissionNode{}, ErrValidation
		}
		if status == model.StatusEnabled {
			seen := map[uint64]bool{}
			for {
				if parent.Status != model.StatusEnabled || seen[parent.ID] {
					return model.PermissionNode{}, ErrValidation
				}
				seen[parent.ID] = true
				if parent.ParentID == nil {
					break
				}
				parent, err = s.repository.PermissionNodeByID(ctx, *parent.ParentID)
				if err != nil {
					return model.PermissionNode{}, ErrValidation
				}
			}
		}
		node.ParentID = &input.ParentID
	}
	switch input.Type {
	case model.PermissionAction:
		if input.ParentID == 0 || !permissionCodePattern.MatchString(input.Permission) {
			return model.PermissionNode{}, ErrValidation
		}
		node.PermissionCode = stringPointer(input.Permission)
		node.Hidden = true
		node.Cache = false
	case model.PermissionMenu:
		if input.Name == "" || !routeNamePattern.MatchString(input.Name) || input.Path == "" || !AllowedComponent(input.Component) || input.Component == "ParentView" {
			return model.PermissionNode{}, ErrValidation
		}
		node.RouteName, node.Path, node.ComponentKey = stringPointer(input.Name), input.Path, input.Component
		node.Redirect, node.Icon = input.Redirect, input.Icon
	case model.PermissionDirectory:
		if input.Name == "" || !routeNamePattern.MatchString(input.Name) || input.Path == "" {
			return model.PermissionNode{}, ErrValidation
		}
		node.RouteName, node.Path, node.ComponentKey = stringPointer(input.Name), input.Path, "ParentView"
		node.Redirect, node.Icon = input.Redirect, input.Icon
	}
	exists, err := s.repository.PermissionIdentityExists(ctx, input.Permission, input.Name, exceptID)
	if err != nil {
		return model.PermissionNode{}, err
	}
	if exists {
		return model.PermissionNode{}, ErrConflict
	}
	return node, nil
}

func (s *PermissionService) preventCycle(ctx context.Context, id uint64, parentID *uint64) error {
	if parentID == nil {
		return nil
	}
	nodes, err := s.repository.ListPermissionNodes(ctx, true)
	if err != nil {
		return err
	}
	if slices.Contains(DescendantIDs(nodes, id), *parentID) {
		return ErrValidation
	}
	return nil
}

func (s *PermissionService) changedNode(ctx context.Context, id uint64) (ChangeResult[PermissionNodeDTO], error) {
	result := ChangeResult[PermissionNodeDTO]{}
	result.ProjectionRebuildNeeded = s.projection == nil || s.projection.Rebuild(ctx) != nil
	node, err := s.repository.PermissionNodeByID(ctx, id)
	if err != nil {
		return result, err
	}
	result.Value = permissionDTO(node)
	return result, nil
}

func BuildPermissionTree(nodes []PermissionNodeDTO) ([]PermissionNodeDTO, error) {
	children := make(map[uint64][]PermissionNodeDTO)
	known := make(map[uint64]struct{}, len(nodes))
	for _, node := range nodes {
		known[node.ID] = struct{}{}
		children[node.ParentID] = append(children[node.ParentID], node)
	}
	for parentID := range children {
		slices.SortStableFunc(children[parentID], func(a, b PermissionNodeDTO) int {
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
	}
	visiting, visited := map[uint64]bool{}, map[uint64]bool{}
	var build func(uint64) ([]PermissionNodeDTO, error)
	build = func(parentID uint64) ([]PermissionNodeDTO, error) {
		result := make([]PermissionNodeDTO, 0, len(children[parentID]))
		for _, node := range children[parentID] {
			if visiting[node.ID] {
				return nil, ErrValidation
			}
			visiting[node.ID] = true
			nested, err := build(node.ID)
			delete(visiting, node.ID)
			if err != nil {
				return nil, err
			}
			node.Children = nested
			visited[node.ID] = true
			result = append(result, node)
		}
		return result, nil
	}
	result, err := build(0)
	if err != nil {
		return nil, err
	}
	if len(visited) != len(known) {
		return nil, ErrValidation
	}
	return result, nil
}

func DescendantIDs(nodes []model.PermissionNode, id uint64) []uint64 {
	children := make(map[uint64][]uint64)
	for _, node := range nodes {
		if node.ParentID != nil {
			children[*node.ParentID] = append(children[*node.ParentID], node.ID)
		}
	}
	var result []uint64
	visited := map[uint64]bool{id: true}
	var visit func(uint64)
	visit = func(parent uint64) {
		for _, child := range children[parent] {
			if visited[child] {
				continue
			}
			visited[child] = true
			result = append(result, child)
			visit(child)
		}
	}
	visit(id)
	return result
}

func AllowedComponent(component string) bool {
	_, exists := allowedComponents[component]
	return exists
}

func validPermissionType(permissionType model.PermissionType) bool {
	return permissionType == model.PermissionDirectory || permissionType == model.PermissionMenu || permissionType == model.PermissionAction
}

func permissionDTO(node model.PermissionNode) PermissionNodeDTO {
	parentID := uint64(0)
	if node.ParentID != nil {
		parentID = *node.ParentID
	}
	name, permission := "", ""
	if node.RouteName != nil {
		name = *node.RouteName
	}
	if node.PermissionCode != nil {
		permission = *node.PermissionCode
	}
	return PermissionNodeDTO{
		ID: node.ID, ParentID: parentID, Type: strings.ToLower(string(node.Type)), Title: node.Title,
		Name: name, Path: node.Path, Component: node.ComponentKey, Redirect: node.Redirect,
		Icon: node.Icon, Permission: permission, Sort: node.Sort, Hidden: node.Hidden,
		Cache: node.Cache, Enabled: node.Status == model.StatusEnabled, CreatedAt: node.CreatedAt,
	}
}

func permissionByID(nodes []model.PermissionNode, id uint64) (model.PermissionNode, bool) {
	for _, node := range nodes {
		if node.ID == id {
			return node, true
		}
	}
	return model.PermissionNode{}, false
}

func stringPointer(value string) *string { return &value }
