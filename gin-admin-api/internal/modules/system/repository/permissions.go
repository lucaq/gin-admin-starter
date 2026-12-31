package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/modules/system/model"
)

func (r *Repository) ListPermissionNodes(ctx context.Context, includeDisabled bool) ([]model.PermissionNode, error) {
	var nodes []model.PermissionNode
	query := r.db.WithContext(ctx).Model(&model.PermissionNode{})
	if !includeDisabled {
		query = query.Where("status = ?", model.StatusEnabled)
	}
	if err := query.Order("sort, id").Find(&nodes).Error; err != nil {
		return nil, fmt.Errorf("list permission nodes: %w", err)
	}
	return nodes, nil
}

func (r *Repository) PermissionNodeByID(ctx context.Context, id uint64) (model.PermissionNode, error) {
	var node model.PermissionNode
	if err := r.db.WithContext(ctx).First(&node, id).Error; err != nil {
		return model.PermissionNode{}, normalizeNotFound(err)
	}
	return node, nil
}

func (r *Repository) PermissionIdentityExists(ctx context.Context, permissionCode, routeName string, exceptID uint64) (bool, error) {
	query := r.db.WithContext(ctx).Model(&model.PermissionNode{})
	switch {
	case permissionCode != "":
		query = query.Where("permission_code = ?", permissionCode)
	case routeName != "":
		query = query.Where("route_name = ?", routeName)
	default:
		return false, nil
	}
	if exceptID != 0 {
		query = query.Where("id <> ?", exceptID)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *Repository) CreatePermissionNode(ctx context.Context, node *model.PermissionNode) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		if node.ParentID != nil {
			var parent model.PermissionNode
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&parent, *node.ParentID).Error; err != nil {
				return normalizeNotFound(err)
			}
		}
		if err := tx.Create(node).Error; err != nil {
			return err
		}
		Created(ctx, node.ID)
		return nil
	})
}

func (r *Repository) UpdatePermissionNode(ctx context.Context, node model.PermissionNode, disable []uint64) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		var current model.PermissionNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, node.ID).Error; err != nil {
			return normalizeNotFound(err)
		}
		if err := tx.Model(&current).Updates(map[string]any{
			"parent_id": node.ParentID, "type": node.Type, "title": node.Title,
			"permission_code": node.PermissionCode, "route_name": node.RouteName,
			"path": node.Path, "component_key": node.ComponentKey, "redirect": node.Redirect,
			"icon": node.Icon, "sort": node.Sort, "hidden": node.Hidden,
			"cache": node.Cache, "status": node.Status,
		}).Error; err != nil {
			return err
		}
		if len(disable) > 0 {
			if err := tx.Model(&model.PermissionNode{}).Where("id IN ?", disable).Update("status", model.StatusDisabled).Error; err != nil {
				return err
			}
		}
		return invalidatePermissionSessions(tx, append(disable, node.ID))
	})
}

func (r *Repository) SetPermissionNodeStatus(ctx context.Context, id uint64, status model.CommonStatus, descendantIDs []uint64) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		var current model.PermissionNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, id).Error; err != nil {
			return normalizeNotFound(err)
		}
		ids := append([]uint64{id}, descendantIDs...)
		ids = uniqueIDs(ids)
		if err := tx.Model(&model.PermissionNode{}).Where("id IN ?", ids).Update("status", status).Error; err != nil {
			return err
		}
		return invalidatePermissionSessions(tx, ids)
	})
}

func invalidatePermissionSessions(tx *gorm.DB, permissionIDs []uint64) error {
	permissionIDs = uniqueIDs(permissionIDs)
	if len(permissionIDs) == 0 {
		return nil
	}
	if err := tx.Exec(`
		UPDATE admin_users u
		JOIN admin_user_roles ur ON ur.user_id = u.id
		JOIN admin_role_permissions rp ON rp.role_id = ur.role_id
		SET u.auth_version = u.auth_version + 1
		WHERE rp.permission_node_id IN ? AND u.deleted_at IS NULL
	`, permissionIDs).Error; err != nil {
		return err
	}
	return tx.Exec(`
		UPDATE admin_sessions s
		JOIN admin_user_roles ur ON ur.user_id = s.user_id
		JOIN admin_role_permissions rp ON rp.role_id = ur.role_id
		SET s.revoked_at = UTC_TIMESTAMP(6)
		WHERE rp.permission_node_id IN ? AND s.revoked_at IS NULL
	`, permissionIDs).Error
}

func (r *Repository) DeletePermissionNode(ctx context.Context, id uint64) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		var current model.PermissionNode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, id).Error; err != nil {
			return normalizeNotFound(err)
		}
		var childCount int64
		if err := tx.Model(&model.PermissionNode{}).Where("parent_id = ?", id).Count(&childCount).Error; err != nil {
			return err
		}
		var roleCount int64
		if err := tx.Model(&model.RolePermission{}).Where("permission_node_id = ?", id).Count(&roleCount).Error; err != nil {
			return err
		}
		if childCount > 0 || roleCount > 0 {
			return ErrReferenced
		}
		return tx.Delete(&current).Error
	})
}
