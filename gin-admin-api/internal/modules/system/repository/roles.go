package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/modules/system/model"
)

type RoleListFilter struct {
	Keyword      string
	Status       model.CommonStatus
	MinimumLevel *uint32
	Offset       int
	Limit        int
}

type RoleAggregate struct {
	Role          model.Role
	DepartmentIDs []uint64
	PermissionIDs []uint64
}

type RoleDataScope struct {
	Type          model.DataScope
	DepartmentIDs []uint64
}

type RoleWrite struct {
	Name          string
	Code          string
	Level         uint32
	DataScope     model.DataScope
	Status        model.CommonStatus
	Description   string
	DepartmentIDs []uint64
}

func (r *Repository) ListRoles(ctx context.Context, filter RoleListFilter) ([]RoleAggregate, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.Role{})
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("name LIKE ? OR code LIKE ?", like, like)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.MinimumLevel != nil {
		query = query.Where("level >= ?", *filter.MinimumLevel)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count roles: %w", err)
	}
	var roles []model.Role
	if err := query.Order("level, id").Offset(filter.Offset).Limit(filter.Limit).Find(&roles).Error; err != nil {
		return nil, 0, fmt.Errorf("list roles: %w", err)
	}
	items := make([]RoleAggregate, 0, len(roles))
	for _, role := range roles {
		aggregate, err := roleAggregate(r.db.WithContext(ctx), role)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, aggregate)
	}
	return items, total, nil
}

func (r *Repository) RoleAggregateByID(ctx context.Context, id uint64) (RoleAggregate, error) {
	var role model.Role
	if err := r.db.WithContext(ctx).First(&role, id).Error; err != nil {
		return RoleAggregate{}, normalizeNotFound(err)
	}
	return roleAggregate(r.db.WithContext(ctx), role)
}

func (r *Repository) MinimumEnabledRoleLevel(ctx context.Context, userID uint64) (uint32, error) {
	var level uint32
	err := r.db.WithContext(ctx).Table("admin_roles r").
		Select("MIN(r.level)").
		Joins("JOIN admin_user_roles ur ON ur.role_id = r.id").
		Where("ur.user_id = ? AND r.status = ?", userID, model.StatusEnabled).
		Scan(&level).Error
	if err != nil {
		return 0, err
	}
	if level == 0 {
		return 0, ErrNotFound
	}
	return level, nil
}

func (r *Repository) UserHasRole(ctx context.Context, userID, roleID uint64) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.UserRole{}).
		Where("user_id = ? AND role_id = ?", userID, roleID).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *Repository) RoleDataScopesByUserID(ctx context.Context, userID uint64) ([]RoleDataScope, error) {
	type scopeRow struct {
		RoleID       uint64
		DataScope    model.DataScope
		DepartmentID *uint64
	}
	var rows []scopeRow
	if err := r.db.WithContext(ctx).
		Table("admin_user_roles ur").
		Select("r.id AS role_id, r.data_scope, rsd.department_id").
		Joins("JOIN admin_roles r ON r.id = ur.role_id AND r.status = ?", model.StatusEnabled).
		Joins("LEFT JOIN admin_role_scope_departments rsd ON rsd.role_id = r.id").
		Where("ur.user_id = ?", userID).
		Order("r.id, rsd.department_id").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("load user role data scopes: %w", err)
	}

	indexByRoleID := make(map[uint64]int)
	result := make([]RoleDataScope, 0)
	for _, row := range rows {
		index, exists := indexByRoleID[row.RoleID]
		if !exists {
			index = len(result)
			indexByRoleID[row.RoleID] = index
			result = append(result, RoleDataScope{Type: row.DataScope, DepartmentIDs: []uint64{}})
		}
		if row.DepartmentID != nil {
			result[index].DepartmentIDs = append(result[index].DepartmentIDs, *row.DepartmentID)
		}
	}
	return result, nil
}

func (r *Repository) RoleCodeExists(ctx context.Context, code string, exceptID uint64) (bool, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&model.Role{}).Where("code = ?", code)
	if exceptID != 0 {
		query = query.Where("id <> ?", exceptID)
	}
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *Repository) EnabledDepartmentsExist(ctx context.Context, ids []uint64) (bool, error) {
	ids = uniqueIDs(ids)
	if len(ids) == 0 {
		return true, nil
	}
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Department{}).
		Where("id IN ? AND status = ?", ids, model.StatusEnabled).Count(&count).Error; err != nil {
		return false, err
	}
	return count == int64(len(ids)), nil
}

func (r *Repository) CreateRole(ctx context.Context, write RoleWrite) (RoleAggregate, error) {
	var created model.Role
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		created = model.Role{
			Name: write.Name, Code: write.Code, Level: write.Level, DataScope: write.DataScope,
			Status: write.Status, Description: write.Description,
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		return replaceRoleDepartments(tx, created.ID, write.DepartmentIDs)
	})
	if err != nil {
		return RoleAggregate{}, fmt.Errorf("create role: %w", err)
	}
	return r.RoleAggregateByID(ctx, created.ID)
}

func (r *Repository) UpdateRole(ctx context.Context, id uint64, write RoleWrite) (RoleAggregate, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role model.Role
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&role, id).Error; err != nil {
			return normalizeNotFound(err)
		}
		if err := tx.Model(&role).Updates(map[string]any{
			"name": write.Name, "level": write.Level, "data_scope": write.DataScope,
			"status": write.Status, "description": write.Description,
		}).Error; err != nil {
			return err
		}
		if err := replaceRoleDepartments(tx, id, write.DepartmentIDs); err != nil {
			return err
		}
		return invalidateRoleSessions(tx, id)
	})
	if err != nil {
		return RoleAggregate{}, fmt.Errorf("update role: %w", err)
	}
	return r.RoleAggregateByID(ctx, id)
}

func (r *Repository) SetRoleStatus(ctx context.Context, id uint64, status model.CommonStatus) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role model.Role
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&role, id).Error; err != nil {
			return normalizeNotFound(err)
		}
		if err := tx.Model(&role).Update("status", status).Error; err != nil {
			return err
		}
		if status == model.StatusDisabled {
			return invalidateRoleSessions(tx, id)
		}
		return nil
	})
}

func (r *Repository) ReplaceRolePermissions(ctx context.Context, roleID uint64, permissionIDs []uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role model.Role
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&role, roleID).Error; err != nil {
			return normalizeNotFound(err)
		}
		if err := tx.Where("role_id = ?", roleID).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		permissionIDs = uniqueIDs(permissionIDs)
		rows := make([]model.RolePermission, 0, len(permissionIDs))
		for _, permissionID := range permissionIDs {
			rows = append(rows, model.RolePermission{RoleID: roleID, PermissionNodeID: permissionID})
		}
		if len(rows) == 0 {
			return invalidateRoleSessions(tx, roleID)
		}
		if err := tx.Create(&rows).Error; err != nil {
			return err
		}
		return invalidateRoleSessions(tx, roleID)
	})
}

func invalidateRoleSessions(tx *gorm.DB, roleID uint64) error {
	userIDs := tx.Model(&model.UserRole{}).Select("user_id").Where("role_id = ?", roleID)
	if err := tx.Model(&model.User{}).
		Where("id IN (?) AND deleted_at IS NULL", userIDs).
		UpdateColumn("auth_version", gorm.Expr("auth_version + ?", 1)).Error; err != nil {
		return err
	}
	return tx.Model(&model.Session{}).
		Where("user_id IN (?) AND revoked_at IS NULL", userIDs).
		UpdateColumn("revoked_at", time.Now().UTC()).Error
}

func (r *Repository) DeleteRole(ctx context.Context, id uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role model.Role
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&role, id).Error; err != nil {
			return normalizeNotFound(err)
		}
		var references int64
		if err := tx.Model(&model.UserRole{}).Where("role_id = ?", id).Count(&references).Error; err != nil {
			return err
		}
		if references > 0 {
			return ErrReferenced
		}
		if err := tx.Where("role_id = ?", id).Delete(&model.RoleScopeDepartment{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", id).Delete(&model.RolePermission{}).Error; err != nil {
			return err
		}
		return tx.Delete(&role).Error
	})
}

func roleAggregate(db *gorm.DB, role model.Role) (RoleAggregate, error) {
	result := RoleAggregate{Role: role, DepartmentIDs: []uint64{}, PermissionIDs: []uint64{}}
	if err := db.Model(&model.RoleScopeDepartment{}).Where("role_id = ?", role.ID).
		Order("department_id").Pluck("department_id", &result.DepartmentIDs).Error; err != nil {
		return RoleAggregate{}, fmt.Errorf("load role departments: %w", err)
	}
	if err := db.Model(&model.RolePermission{}).Where("role_id = ?", role.ID).
		Order("permission_node_id").Pluck("permission_node_id", &result.PermissionIDs).Error; err != nil {
		return RoleAggregate{}, fmt.Errorf("load role permissions: %w", err)
	}
	return result, nil
}

func replaceRoleDepartments(tx *gorm.DB, roleID uint64, departmentIDs []uint64) error {
	if err := tx.Where("role_id = ?", roleID).Delete(&model.RoleScopeDepartment{}).Error; err != nil {
		return err
	}
	departmentIDs = uniqueIDs(departmentIDs)
	rows := make([]model.RoleScopeDepartment, 0, len(departmentIDs))
	for _, departmentID := range departmentIDs {
		rows = append(rows, model.RoleScopeDepartment{RoleID: roleID, DepartmentID: departmentID})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

func normalizeNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

func uniqueIDs(ids []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(ids))
	result := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

var ErrReferenced = errors.New("system record is referenced")
