package repository

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	"gin-admin-api/internal/modules/system/model"
)

type OnlineSessionFilter struct {
	Keyword   string
	SessionID string
	DataScope *UserDataScopeFilter
	Offset    int
	Limit     int
}

type OnlineSessionRow struct {
	Session        model.Session `gorm:"embedded;embeddedPrefix:session_"`
	Username       string
	Nickname       string
	DepartmentName string
	DepartmentCode string
}

type OperationLogFilter struct {
	Keyword string
	Result  string
	From    *time.Time
	To      *time.Time
	Offset  int
	Limit   int
}

func (r *Repository) ListOnlineSessions(ctx context.Context, filter OnlineSessionFilter) ([]OnlineSessionRow, int64, error) {
	now := time.Now().UTC()
	query := r.db.WithContext(ctx).
		Table("admin_sessions AS s").
		Joins("JOIN admin_users AS u ON u.id = s.user_id AND u.deleted_at IS NULL").
		Joins("JOIN admin_departments AS d ON d.id = u.primary_department_id")
	query = r.activeSessions(query, "s.", now)
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Where("u.username LIKE ? OR u.nickname LIKE ? OR s.ip_address LIKE ?", pattern, pattern, pattern)
	}
	if sessionID := strings.TrimSpace(filter.SessionID); sessionID != "" {
		query = query.Where("s.id = ?", sessionID)
	}
	query = applyAliasedUserDataScope(query, "u", filter.DataScope)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []OnlineSessionRow
	if err := query.Select(`
		s.id AS session_id,
		s.family_id AS session_family_id,
		s.user_id AS session_user_id,
		s.auth_version AS session_auth_version,
		s.device AS session_device,
		s.ip_address AS session_ip_address,
		s.user_agent AS session_user_agent,
		s.expires_at AS session_expires_at,
		s.last_seen_at AS session_last_seen_at,
		s.created_at AS session_created_at,
		u.username AS username,
		u.nickname AS nickname,
		d.name AS department_name,
		d.code AS department_code
	`).Order("s.last_seen_at DESC, s.id").Offset(filter.Offset).Limit(filter.Limit).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func applyAliasedUserDataScope(query *gorm.DB, alias string, filter *UserDataScopeFilter) *gorm.DB {
	base := query
	if filter == nil || filter.All {
		return base
	}
	departmentIDs := uniqueUserIDs(filter.DepartmentIDs)
	userIDColumn := alias + ".id"
	departmentColumn := alias + ".primary_department_id"
	switch {
	case filter.Self && len(departmentIDs) > 0:
		return base.Where("("+userIDColumn+" = ? OR "+departmentColumn+" IN ?)", filter.UserID, departmentIDs)
	case filter.Self:
		return base.Where(userIDColumn+" = ?", filter.UserID)
	case len(departmentIDs) > 0:
		return base.Where(departmentColumn+" IN ?", departmentIDs)
	default:
		return base.Where("1 = 0")
	}
}

func (r *Repository) RevokeOnlineSession(ctx context.Context, sessionID string) error {
	return r.protected(ctx, func(tx *gorm.DB) error {
		now := time.Now().UTC()
		result := r.activeSessions(tx.Model(&model.Session{}).Where("id = ?", sessionID), "", now).
			Update("revoked_at", now)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *Repository) ListFilteredOperationLogs(ctx context.Context, filter OperationLogFilter) ([]model.OperationLog, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.OperationLog{})
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		pattern := "%" + keyword + "%"
		query = query.Where(`
			operator_name LIKE ? OR ip_address LIKE ? OR action LIKE ? OR
			resource_type LIKE ? OR resource_id LIKE ? OR route LIKE ? OR request_id LIKE ?
		`, pattern, pattern, pattern, pattern, pattern, pattern, pattern)
	}
	if filter.Result != "" {
		query = query.Where("result = ?", filter.Result)
	}
	if filter.From != nil {
		query = query.Where("created_at >= ?", filter.From.UTC())
	}
	if filter.To != nil {
		query = query.Where("created_at <= ?", filter.To.UTC())
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []model.OperationLog
	if err := query.Order("created_at DESC, id DESC").Offset(filter.Offset).Limit(filter.Limit).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}
