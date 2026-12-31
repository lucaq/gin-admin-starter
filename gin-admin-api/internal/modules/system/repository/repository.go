package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/model"
)

var ErrNotFound = errors.New("system record not found")

type Repository struct {
	db          *gorm.DB
	sessionIdle time.Duration
	sessionMax  time.Duration
}

func New(db *gorm.DB, policies ...config.AdminAuthConfig) *Repository {
	r := &Repository{db: db, sessionIdle: 30 * time.Minute, sessionMax: 24 * time.Hour}
	if len(policies) > 0 {
		if policies[0].SessionIdleTTL > 0 {
			r.sessionIdle = policies[0].SessionIdleTTL
		}
		if policies[0].SessionMaxTTL > 0 {
			r.sessionMax = policies[0].SessionMaxTTL
		}
	}
	return r
}

func (r *Repository) SessionActive(s model.Session, now time.Time) bool {
	return s.RevokedAt == nil && s.ExpiresAt.After(now) &&
		s.CreatedAt.Add(r.sessionMax).After(now) && s.LastSeenAt.Add(r.sessionIdle).After(now)
}

func (r *Repository) activeSessions(q *gorm.DB, alias string, now time.Time) *gorm.DB {
	return q.Where(alias+"revoked_at IS NULL AND "+alias+"expires_at > ? AND "+alias+"created_at > ? AND "+alias+"last_seen_at > ?", now, now.Add(-r.sessionMax), now.Add(-r.sessionIdle))
}

type AuthorizationSnapshot struct {
	RolePermissions [][]string
	UserRoles       [][]string
}

func (r *Repository) AuthorizationSnapshot(ctx context.Context) (AuthorizationSnapshot, error) {
	var rolePermissionRows []struct {
		RoleCode       string
		PermissionCode string
	}
	err := r.db.WithContext(ctx).
		Table("admin_role_permissions rp").
		Select("r.code AS role_code, p.permission_code AS permission_code").
		Joins("JOIN admin_roles r ON r.id = rp.role_id AND r.status = ?", model.StatusEnabled).
		Joins("JOIN admin_permission_nodes p ON p.id = rp.permission_node_id AND p.status = ? AND p.type = ?", model.StatusEnabled, model.PermissionAction).
		Where("p.permission_code IS NOT NULL").
		Order("r.code, p.permission_code").
		Scan(&rolePermissionRows).Error
	if err != nil {
		return AuthorizationSnapshot{}, fmt.Errorf("load role permissions: %w", err)
	}

	var userRoleRows []struct {
		UserID   uint64
		RoleCode string
	}
	err = r.db.WithContext(ctx).
		Table("admin_user_roles ur").
		Select("ur.user_id AS user_id, r.code AS role_code").
		Joins("JOIN admin_users u ON u.id = ur.user_id AND u.status = ? AND u.deleted_at IS NULL", model.UserStatusActive).
		Joins("JOIN admin_departments d ON d.id = u.primary_department_id AND d.status = ?", model.StatusEnabled).
		Joins("JOIN admin_roles r ON r.id = ur.role_id AND r.status = ?", model.StatusEnabled).
		Order("ur.user_id, r.code").
		Scan(&userRoleRows).Error
	if err != nil {
		return AuthorizationSnapshot{}, fmt.Errorf("load user roles: %w", err)
	}

	snapshot := AuthorizationSnapshot{
		RolePermissions: make([][]string, 0, len(rolePermissionRows)),
		UserRoles:       make([][]string, 0, len(userRoleRows)),
	}
	for _, row := range rolePermissionRows {
		snapshot.RolePermissions = append(snapshot.RolePermissions, []string{"role:" + row.RoleCode, row.PermissionCode})
	}
	for _, row := range userRoleRows {
		snapshot.UserRoles = append(snapshot.UserRoles, []string{fmt.Sprintf("user:%d", row.UserID), "role:" + row.RoleCode})
	}
	return snapshot, nil
}

func (r *Repository) RebuildAuthorizationProjection(ctx context.Context) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize competing API boots even when casbin_rule is empty.
		// An empty DELETE takes compatible gap locks, then both inserts deadlock.
		if tx.Dialector.Name() == "mysql" {
			var anchor uint64
			r := tx.Raw("SELECT id FROM admin_roles WHERE code='super_admin' FOR UPDATE").Scan(&anchor)
			if r.Error != nil {
				return r.Error
			}
			if r.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
		}
		if err := tx.Exec("DELETE FROM casbin_rule").Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO casbin_rule (ptype, v0, v1)
			SELECT 'p', CONCAT('role:', r.code), p.permission_code
			FROM admin_role_permissions rp
			JOIN admin_roles r ON r.id = rp.role_id AND r.status = 'ENABLED'
			JOIN admin_permission_nodes p ON p.id = rp.permission_node_id
			WHERE p.status = 'ENABLED' AND p.type = 'ACTION' AND p.permission_code IS NOT NULL
		`).Error; err != nil {
			return err
		}
		return tx.Exec(`
			INSERT INTO casbin_rule (ptype, v0, v1)
			SELECT 'g', CONCAT('user:', u.id), CONCAT('role:', r.code)
			FROM admin_user_roles ur
			JOIN admin_users u ON u.id = ur.user_id AND u.status = 'ACTIVE' AND u.deleted_at IS NULL
			JOIN admin_departments d ON d.id = u.primary_department_id AND d.status = 'ENABLED'
			JOIN admin_roles r ON r.id = ur.role_id AND r.status = 'ENABLED'
		`).Error
	})
}

func (r *Repository) UserByUsername(ctx context.Context, username string) (model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("username = ? AND deleted_at IS NULL", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

func (r *Repository) UserByID(ctx context.Context, id uint64) (model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("id = ? AND deleted_at IS NULL", id).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

// RecordFailedLogin increments an account's failed-login counter atomically.
// Once the configured threshold is reached, the temporary lock is extended
// from the current attempt. The account status itself is not changed, so the
// lock expires without an administrator having to re-enable the account.
func (r *Repository) RecordFailedLogin(ctx context.Context, userID uint64, maximum int, lockout time.Duration, at time.Time) error {
	if maximum < 1 || lockout <= 0 {
		return errors.New("invalid login lockout policy")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", userID).First(&user).Error; err != nil {
			return err
		}
		failed := user.FailedLoginCount + 1
		updates := map[string]any{"failed_login_count": failed}
		if failed >= uint32(maximum) {
			lockedUntil := at.UTC().Add(lockout)
			updates["locked_until"] = lockedUntil
		}
		return tx.Model(&model.User{}).Where("id = ?", userID).Updates(updates).Error
	})
}

// RecordSuccessfulLogin clears temporary lockout state and records the login
// time. It intentionally does not touch auth_version or existing sessions.
func (r *Repository) RecordSuccessfulLogin(ctx context.Context, userID uint64, at time.Time) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", userID).Updates(map[string]any{
		"failed_login_count": 0,
		"locked_until":       nil,
		"last_login_at":      at.UTC(),
	}).Error
}

func (r *Repository) RolesByUserID(ctx context.Context, userID uint64) ([]model.Role, error) {
	var roles []model.Role
	err := r.db.WithContext(ctx).
		Table("admin_roles r").
		Joins("JOIN admin_user_roles ur ON ur.role_id = r.id").
		Where("ur.user_id = ? AND r.status = ?", userID, model.StatusEnabled).
		Order("r.level, r.id").
		Find(&roles).Error
	return roles, err
}

func (r *Repository) JobsByUserID(ctx context.Context, userID uint64) ([]model.Job, error) {
	var jobs []model.Job
	err := r.db.WithContext(ctx).
		Table("admin_jobs j").
		Joins("JOIN admin_user_jobs uj ON uj.job_id = j.id").
		Where("uj.user_id = ? AND j.status = ?", userID, model.StatusEnabled).
		Order("j.sort, j.id").
		Find(&jobs).Error
	return jobs, err
}

func (r *Repository) DepartmentByID(ctx context.Context, id uint64) (model.Department, error) {
	var department model.Department
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&department).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.Department{}, ErrNotFound
		}
		return model.Department{}, err
	}
	return department, nil
}

func (r *Repository) PermissionNodesForUser(ctx context.Context, userID uint64, superAdmin bool) ([]model.PermissionNode, error) {
	var nodes []model.PermissionNode
	query := r.db.WithContext(ctx).Table("admin_permission_nodes p").Where("p.status = ?", model.StatusEnabled)
	if !superAdmin {
		query = query.
			Select("DISTINCT p.*").
			Joins("JOIN admin_role_permissions rp ON rp.permission_node_id = p.id").
			Joins("JOIN admin_roles r ON r.id = rp.role_id AND r.status = ?", model.StatusEnabled).
			Joins("JOIN admin_user_roles ur ON ur.role_id = r.id").
			Where("ur.user_id = ?", userID).
			Where("(p.permission_code IS NULL OR p.permission_code NOT IN ? OR r.data_scope='ALL')", []string{"task:schedule:list", "task:schedule:status", "task:schedule:trigger", "task:worker:list", "task:limit:list", "task:limit:edit"})
	}
	if err := query.Order("p.sort, p.id").Find(&nodes).Error; err != nil {
		return nil, err
	}
	return nodes, nil
}

func (r *Repository) CreateSession(ctx context.Context, session *model.Session) error {
	return r.db.WithContext(ctx).Create(session).Error
}

func (r *Repository) SessionByID(ctx context.Context, id string) (model.Session, error) {
	var session model.Session
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.Session{}, ErrNotFound
		}
		return model.Session{}, err
	}
	return session, nil
}

func (r *Repository) SessionByRefreshHash(ctx context.Context, tokenHash string) (model.Session, error) {
	var session model.Session
	if err := r.db.WithContext(ctx).Where("refresh_token_hash = ?", tokenHash).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.Session{}, ErrNotFound
		}
		return model.Session{}, err
	}
	return session, nil
}

// RotateSession never renews the absolute deadline or records user activity.
// The next authenticated business request, not a refresh call, touches last_seen_at.
func (r *Repository) RotateSession(ctx context.Context, sessionID, oldHash, newHash string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", sessionID).First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if !r.SessionActive(session, now) || session.RefreshTokenHash != oldHash {
			return ErrNotFound
		}
		return tx.Model(&model.Session{}).Where("id = ?", sessionID).Update("refresh_token_hash", newHash).Error
	})
}

func (r *Repository) TouchSession(ctx context.Context, sessionID string, now time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var session model.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", sessionID).First(&session).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if !r.SessionActive(session, now) {
			return ErrNotFound
		}
		if !now.After(session.LastSeenAt) {
			return nil
		}
		return tx.Model(&model.Session{}).Where("id = ?", sessionID).Update("last_seen_at", now).Error
	})
}

func (r *Repository) RevokeSession(ctx context.Context, sessionID string) error {
	return r.db.WithContext(ctx).Model(&model.Session{}).
		Where("id = ? AND revoked_at IS NULL", sessionID).
		Update("revoked_at", time.Now().UTC()).Error
}

func (r *Repository) RevokeUserSessions(ctx context.Context, userID uint64) error {
	return r.db.WithContext(ctx).Model(&model.Session{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", gorm.Expr("UTC_TIMESTAMP(6)")).Error
}

func (r *Repository) ListUserSessions(ctx context.Context, userID uint64) ([]model.Session, error) {
	var sessions []model.Session
	err := r.activeSessions(r.db.WithContext(ctx).Where("user_id = ?", userID), "", time.Now().UTC()).
		Order("last_seen_at DESC").Find(&sessions).Error
	return sessions, err
}

func (r *Repository) CreateLoginLog(ctx context.Context, log *model.LoginLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *Repository) ListLoginLogs(ctx context.Context, userID uint64, offset, limit int) ([]model.LoginLog, int64, error) {
	var logs []model.LoginLog
	var total int64
	query := r.db.WithContext(ctx).Model(&model.LoginLog{}).Where("user_id = ?", userID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("created_at DESC").Offset(offset).Limit(limit).Find(&logs).Error; err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}

func (r *Repository) UpdateProfile(ctx context.Context, userID uint64, nickname, gender, phone, email, avatar string) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"nickname": nickname, "gender": gender, "phone": phone, "email": email, "avatar": avatar,
	}).Error
}

func (r *Repository) UpdatePassword(ctx context.Context, userID uint64, passwordHash string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"password_hash": passwordHash, "password_changed_at": gorm.Expr("UTC_TIMESTAMP(6)"),
			"must_change_password": false, "auth_version": gorm.Expr("auth_version + 1"),
		}).Error; err != nil {
			return err
		}
		return tx.Model(&model.Session{}).Where("user_id = ? AND revoked_at IS NULL", userID).
			Update("revoked_at", gorm.Expr("UTC_TIMESTAMP(6)")).Error
	})
}
