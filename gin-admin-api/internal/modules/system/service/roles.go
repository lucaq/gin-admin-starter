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
	ErrValidation       = errors.New("validation failed")
	ErrConflict         = errors.New("record conflicts with existing data")
	ErrForbidden        = errors.New("operation is not permitted")
	ErrProtectedRecord  = errors.New("system record is protected")
	ErrReferencedRecord = errors.New("record is referenced")
)

var roleCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)

type AuthorizationProjection interface {
	Rebuild(context.Context) error
}

type ChangeResult[T any] struct {
	Value                   T    `json:"value"`
	ProjectionRebuildNeeded bool `json:"projectionRebuildNeeded"`
}

type RoleDTO struct {
	ID            uint64          `json:"id"`
	Name          string          `json:"name"`
	Code          string          `json:"code"`
	Level         uint32          `json:"level"`
	DataScope     model.DataScope `json:"dataScope"`
	DeptIDs       []uint64        `json:"deptIds"`
	PermissionIDs []uint64        `json:"permissionIds"`
	Enabled       bool            `json:"enabled"`
	System        bool            `json:"system"`
	Description   string          `json:"description"`
	Manageable    bool            `json:"manageable"`
	Assignable    bool            `json:"assignable"`
	CreatedAt     time.Time       `json:"createdAt"`
}

type RoleInput struct {
	Name        string          `json:"name"`
	Code        string          `json:"code"`
	Level       uint32          `json:"level"`
	DataScope   model.DataScope `json:"dataScope"`
	DeptIDs     []uint64        `json:"deptIds"`
	Enabled     *bool           `json:"enabled"`
	Description string          `json:"description"`
}

type RoleListInput struct {
	Keyword  string
	Status   model.CommonStatus
	Page     int
	PageSize int
}

type PageResult[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

type RoleService struct {
	repository *repository.Repository
	projection AuthorizationProjection
}

func NewRoleService(repo *repository.Repository, projection AuthorizationProjection) *RoleService {
	return &RoleService{repository: repo, projection: projection}
}

func (s *RoleService) rebuild(ctx context.Context) error {
	if s.projection == nil {
		return errors.New("authorization projection is required")
	}
	if err := s.projection.Rebuild(ctx); err != nil {
		return &ProjectionRebuildError{Cause: err}
	}
	return nil
}

func (s *RoleService) List(ctx context.Context, actor AdminPrincipal, input RoleListInput) (PageResult[RoleDTO], error) {
	if input.Page < 1 {
		input.Page = 1
	}
	if input.PageSize < 1 {
		input.PageSize = 20
	}
	if input.PageSize > 100 {
		input.PageSize = 100
	}
	var minimumLevel *uint32
	if !actor.User.IsSuperAdmin {
		level, err := s.repository.MinimumEnabledRoleLevel(ctx, actor.User.ID)
		if err != nil {
			return PageResult[RoleDTO]{}, ErrForbidden
		}
		minimumLevel = &level
	}
	items, total, err := s.repository.ListRoles(ctx, repository.RoleListFilter{
		Keyword: input.Keyword, Status: input.Status, MinimumLevel: minimumLevel,
		Offset: (input.Page - 1) * input.PageSize, Limit: input.PageSize,
	})
	if err != nil {
		return PageResult[RoleDTO]{}, err
	}
	result := make([]RoleDTO, 0, len(items))
	for _, item := range items {
		dto := roleDTO(item)
		dto.Assignable = s.ensureAssignableRole(ctx, actor, item) == nil
		dto.Manageable = s.ensureManageableRole(ctx, actor, item) == nil
		result = append(result, dto)
	}
	return PageResult[RoleDTO]{Items: result, Total: total, Page: input.Page, PageSize: input.PageSize}, nil
}

func (s *RoleService) Get(ctx context.Context, actor AdminPrincipal, id uint64) (RoleDTO, error) {
	aggregate, err := s.repository.RoleAggregateByID(ctx, id)
	if err != nil {
		return RoleDTO{}, err
	}
	if !actor.User.IsSuperAdmin {
		if err := s.ensureAssignableRole(ctx, actor, aggregate); err != nil {
			return RoleDTO{}, err
		}
	}
	dto := roleDTO(aggregate)
	dto.Assignable = s.ensureAssignableRole(ctx, actor, aggregate) == nil
	dto.Manageable = s.ensureManageableRole(ctx, actor, aggregate) == nil
	return dto, nil
}

func (s *RoleService) Create(ctx context.Context, actor AdminPrincipal, input RoleInput) (ChangeResult[RoleDTO], error) {
	write, err := s.validateWrite(ctx, actor, input, nil)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	exists, err := s.repository.RoleCodeExists(ctx, write.Code, 0)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	if exists {
		return ChangeResult[RoleDTO]{}, ErrConflict
	}
	aggregate, err := s.repository.CreateRole(ctx, write)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	return s.changedRole(ctx, aggregate.Role.ID)
}

func (s *RoleService) Update(ctx context.Context, actor AdminPrincipal, id uint64, input RoleInput) (ChangeResult[RoleDTO], error) {
	current, err := s.repository.RoleAggregateByID(ctx, id)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	if current.Role.IsSystem {
		return ChangeResult[RoleDTO]{}, ErrProtectedRecord
	}
	if code := strings.TrimSpace(input.Code); code != "" && code != current.Role.Code {
		return ChangeResult[RoleDTO]{}, ErrProtectedRecord
	}
	if err := s.ensureManageableRole(ctx, actor, current); err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	write, err := s.validateWrite(ctx, actor, input, &current.Role)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	write.Code = current.Role.Code
	aggregate, err := s.repository.UpdateRole(ctx, id, write)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	return s.changedRole(ctx, aggregate.Role.ID)
}

func (s *RoleService) SetStatus(ctx context.Context, actor AdminPrincipal, id uint64, enabled bool) (ChangeResult[RoleDTO], error) {
	current, err := s.repository.RoleAggregateByID(ctx, id)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	if current.Role.IsSystem {
		return ChangeResult[RoleDTO]{}, ErrProtectedRecord
	}
	if err := s.ensureManageableRole(ctx, actor, current); err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	status := model.StatusDisabled
	if enabled {
		status = model.StatusEnabled
	}
	if err := s.repository.SetRoleStatus(ctx, id, status); err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	return s.changedRole(ctx, id)

}

func (s *RoleService) Delete(ctx context.Context, actor AdminPrincipal, id uint64) (ChangeResult[struct{}], error) {
	current, err := s.repository.RoleAggregateByID(ctx, id)
	if err != nil {
		return ChangeResult[struct{}]{}, err
	}
	if current.Role.IsSystem {
		return ChangeResult[struct{}]{}, ErrProtectedRecord
	}
	if err := s.ensureManageableRole(ctx, actor, current); err != nil {
		return ChangeResult[struct{}]{}, err
	}
	if err := s.repository.DeleteRole(ctx, id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return ChangeResult[struct{}]{}, ErrReferencedRecord
		}
		return ChangeResult[struct{}]{}, err
	}
	result := ChangeResult[struct{}]{ProjectionRebuildNeeded: true}
	if err := s.rebuild(ctx); err != nil {
		return result, err
	}
	result.ProjectionRebuildNeeded = false
	return result, nil
}

func (s *RoleService) ReplacePermissions(ctx context.Context, actor AdminPrincipal, roleID uint64, permissionIDs []uint64) (ChangeResult[RoleDTO], error) {
	role, err := s.repository.RoleAggregateByID(ctx, roleID)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	if role.Role.IsSystem {
		return ChangeResult[RoleDTO]{}, ErrProtectedRecord
	}
	if err := s.ensureManageableRole(ctx, actor, role); err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	nodes, err := s.repository.ListPermissionNodes(ctx, true)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	normalized, err := NormalizePermissionSelection(nodes, permissionIDs)
	if err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	if err := s.ensurePermissionGrantAuthority(ctx, actor, normalized); err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	if err := s.repository.ReplaceRolePermissions(ctx, roleID, normalized); err != nil {
		return ChangeResult[RoleDTO]{}, err
	}
	return s.changedRole(ctx, roleID)
}

func (s *RoleService) changedRole(ctx context.Context, id uint64) (ChangeResult[RoleDTO], error) {
	result := ChangeResult[RoleDTO]{ProjectionRebuildNeeded: true}
	if err := s.rebuild(ctx); err != nil {
		return result, err
	}
	result.ProjectionRebuildNeeded = false
	aggregate, err := s.repository.RoleAggregateByID(ctx, id)
	if err != nil {
		return result, err
	}
	result.Value = roleDTO(aggregate)
	result.Value.Manageable = true
	result.Value.Assignable = true
	return result, nil
}

type ProjectionRebuildError struct {
	Cause error
}

func (e *ProjectionRebuildError) Error() string { return "authorization projection rebuild failed" }

func (e *ProjectionRebuildError) Unwrap() error { return e.Cause }

func (s *RoleService) validateWrite(ctx context.Context, actor AdminPrincipal, input RoleInput, current *model.Role) (repository.RoleWrite, error) {
	name, code := strings.TrimSpace(input.Name), strings.TrimSpace(input.Code)
	if current != nil {
		code = current.Code
	}
	if name == "" || !roleCodePattern.MatchString(code) || input.Level == 0 || !validDataScope(input.DataScope) {
		return repository.RoleWrite{}, ErrValidation
	}
	if current != nil && current.IsSystem {
		if input.Level > current.Level || input.DataScope != current.DataScope || (input.Enabled != nil && !*input.Enabled) {
			return repository.RoleWrite{}, ErrProtectedRecord
		}
	}
	if err := s.ensureRoleAuthority(ctx, actor, input.Level); err != nil {
		return repository.RoleWrite{}, err
	}
	if err := s.ensureDataScopeAuthority(ctx, actor, input.DataScope, input.DeptIDs); err != nil {
		return repository.RoleWrite{}, err
	}
	departments := uniqueUint64(input.DeptIDs)
	if input.DataScope == model.DataScopeCustom {
		if len(departments) == 0 {
			return repository.RoleWrite{}, ErrValidation
		}
		exist, err := s.repository.EnabledDepartmentsExist(ctx, departments)
		if err != nil {
			return repository.RoleWrite{}, err
		}
		if !exist {
			return repository.RoleWrite{}, ErrValidation
		}
	} else {
		departments = nil
	}
	status := model.StatusEnabled
	if input.Enabled != nil && !*input.Enabled {
		status = model.StatusDisabled
	}
	return repository.RoleWrite{
		Name: name, Code: code, Level: input.Level, DataScope: input.DataScope, Status: status,
		Description: strings.TrimSpace(input.Description), DepartmentIDs: departments,
	}, nil
}

func (s *RoleService) ensureDataScopeAuthority(ctx context.Context, actor AdminPrincipal, targetScope model.DataScope, targetDepartmentIDs []uint64) error {
	return ensureRoleDataScopeAuthority(ctx, s.repository, actor.User, targetScope, targetDepartmentIDs)
}

func (s *RoleService) ensureManageableRole(ctx context.Context, actor AdminPrincipal, role repository.RoleAggregate) error {
	if err := s.ensureAssignableRole(ctx, actor, role); err != nil {
		return err
	}
	if actor.User.IsSuperAdmin {
		return nil
	}
	return s.ensureNotOwnRole(ctx, actor, role.Role.ID)
}

func (s *RoleService) ensureAssignableRole(ctx context.Context, actor AdminPrincipal, role repository.RoleAggregate) error {
	if role.Role.IsSystem {
		return ErrForbidden
	}
	if actor.User.IsSuperAdmin {
		return nil
	}
	if err := s.ensureRoleAuthority(ctx, actor, role.Role.Level); err != nil {
		return err
	}
	if err := s.ensureDataScopeAuthority(ctx, actor, role.Role.DataScope, role.DepartmentIDs); err != nil {
		return err
	}
	return s.ensurePermissionGrantAuthority(ctx, actor, role.PermissionIDs)
}

func (s *RoleService) ensureRoleAuthority(ctx context.Context, actor AdminPrincipal, targetLevel uint32) error {
	if actor.User.IsSuperAdmin {
		return nil
	}
	level, err := s.repository.MinimumEnabledRoleLevel(ctx, actor.User.ID)
	if err != nil || targetLevel < level {
		return ErrForbidden
	}
	return nil
}

func (s *RoleService) ensureNotOwnRole(ctx context.Context, actor AdminPrincipal, roleID uint64) error {
	if actor.User.IsSuperAdmin {
		return nil
	}
	assigned, err := s.repository.UserHasRole(ctx, actor.User.ID, roleID)
	if err != nil {
		return err
	}
	if assigned {
		return ErrForbidden
	}
	return nil
}

func (s *RoleService) ensurePermissionGrantAuthority(ctx context.Context, actor AdminPrincipal, permissionIDs []uint64) error {
	if actor.User.IsSuperAdmin {
		return nil
	}
	current, err := s.repository.PermissionNodesForUser(ctx, actor.User.ID, false)
	if err != nil {
		return err
	}
	allowed := make(map[uint64]struct{}, len(current))
	for _, node := range current {
		allowed[node.ID] = struct{}{}
	}
	for _, permissionID := range permissionIDs {
		if _, ok := allowed[permissionID]; !ok {
			return ErrForbidden
		}
	}
	return nil
}

func NormalizePermissionSelection(nodes []model.PermissionNode, selectedIDs []uint64) ([]uint64, error) {
	byID := make(map[uint64]model.PermissionNode, len(nodes))
	children := make(map[uint64][]model.PermissionNode)
	for _, node := range nodes {
		byID[node.ID] = node
		if node.ParentID != nil {
			children[*node.ParentID] = append(children[*node.ParentID], node)
		}
	}
	selected := make(map[uint64]struct{}, len(selectedIDs))
	for _, id := range uniqueUint64(selectedIDs) {
		node, exists := byID[id]
		if !exists || node.Status != model.StatusEnabled {
			return nil, ErrValidation
		}
		selected[id] = struct{}{}
		var addEnabledDescendants func(uint64)
		addEnabledDescendants = func(parentID uint64) {
			for _, child := range children[parentID] {
				if child.Status != model.StatusEnabled {
					continue
				}
				selected[child.ID] = struct{}{}
				addEnabledDescendants(child.ID)
			}
		}
		addEnabledDescendants(id)
		for node.ParentID != nil {
			parent, exists := byID[*node.ParentID]
			if !exists || parent.Status != model.StatusEnabled {
				return nil, ErrValidation
			}
			selected[parent.ID] = struct{}{}
			node = parent
		}
	}
	result := make([]uint64, 0, len(selected))
	for id := range selected {
		result = append(result, id)
	}
	slices.Sort(result)
	return result, nil
}

func validDataScope(scope model.DataScope) bool {
	return scope == model.DataScopeAll || scope == model.DataScopeDepartment || scope == model.DataScopeDepartmentChild || scope == model.DataScopeSelf || scope == model.DataScopeCustom
}

func roleDTO(item repository.RoleAggregate) RoleDTO {
	return RoleDTO{
		ID: item.Role.ID, Name: item.Role.Name, Code: item.Role.Code, Level: item.Role.Level,
		DataScope: item.Role.DataScope, DeptIDs: item.DepartmentIDs, PermissionIDs: item.PermissionIDs,
		Enabled: item.Role.Status == model.StatusEnabled, System: item.Role.IsSystem,
		Description: item.Role.Description, CreatedAt: item.Role.CreatedAt,
	}
}

func uniqueUint64(values []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(values))
	result := make([]uint64, 0, len(values))
	for _, value := range values {
		if value == 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
