package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gin-admin-api/internal/modules/system/model"
)

var (
	ErrUsernameExists    = errors.New("username already exists")
	ErrInvalidDepartment = errors.New("department is not enabled or does not exist")
	ErrInvalidRole       = errors.New("one or more roles are not enabled or do not exist")
	ErrInvalidJob        = errors.New("one or more jobs are not enabled or do not exist")
	ErrLastSuperAdmin    = errors.New("the last super administrator is protected")
)

type UserFilter struct {
	Keyword      string
	Status       *model.UserStatus
	DepartmentID *uint64
	DataScope    *UserDataScopeFilter
	Offset       int
	Limit        int
	Sort         string
}

// UserDataScopeFilter restricts user queries to the current administrator's
// aggregated role data scope. A nil filter is intentionally unrestricted for
// trusted internal callers; HTTP user management always supplies one.
type UserDataScopeFilter struct {
	All           bool
	Self          bool
	UserID        uint64
	DepartmentIDs []uint64
}

type UserRecord struct {
	User       model.User
	Department model.Department
	Roles      []model.Role
	Jobs       []model.Job
}

type CreateUserParams struct {
	User    model.User
	RoleIDs []uint64
	JobIDs  []uint64
}

type UpdateUserParams struct {
	UserID              uint64
	Nickname            string
	Gender              string
	Phone               string
	Email               string
	Avatar              string
	PrimaryDepartmentID uint64
	RoleIDs             []uint64
	JobIDs              []uint64
	UpdatedBy           uint64
}

func (r *Repository) ListUsers(ctx context.Context, filter UserFilter) ([]UserRecord, int64, error) {
	query := r.db.WithContext(ctx).Model(&model.User{}).Where("deleted_at IS NULL")
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("username LIKE ? OR nickname LIKE ? OR phone LIKE ? OR email LIKE ?", like, like, like, like)
	}
	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}
	if filter.DepartmentID != nil {
		query = query.Where("primary_department_id = ?", *filter.DepartmentID)
	}
	if filter.DataScope != nil && !filter.DataScope.All {
		departmentIDs := uniqueUserIDs(filter.DataScope.DepartmentIDs)
		switch {
		case filter.DataScope.Self && len(departmentIDs) > 0:
			query = query.Where("(id = ? OR primary_department_id IN ?)", filter.DataScope.UserID, departmentIDs)
		case filter.DataScope.Self:
			query = query.Where("id = ?", filter.DataScope.UserID)
		case len(departmentIDs) > 0:
			query = query.Where("primary_department_id IN ?", departmentIDs)
		default:
			query = query.Where("1 = 0")
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	var users []model.User
	if err := query.Order(userSort(filter.Sort)).Offset(filter.Offset).Limit(filter.Limit).Find(&users).Error; err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	records, err := r.loadUserRecords(ctx, users)
	if err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

func (r *Repository) UserRecordByID(ctx context.Context, id uint64) (UserRecord, error) {
	user, err := r.UserByID(ctx, id)
	if err != nil {
		return UserRecord{}, err
	}
	records, err := r.loadUserRecords(ctx, []model.User{user})
	if err != nil {
		return UserRecord{}, err
	}
	if len(records) != 1 {
		return UserRecord{}, ErrNotFound
	}
	return records[0], nil
}

func (r *Repository) EnabledRolesByIDs(ctx context.Context, ids []uint64) ([]model.Role, error) {
	ids = uniqueUserIDs(ids)
	if len(ids) == 0 {
		return []model.Role{}, nil
	}
	var roles []model.Role
	if err := r.db.WithContext(ctx).Where("id IN ? AND status = ?", ids, model.StatusEnabled).Order("level, id").Find(&roles).Error; err != nil {
		return nil, err
	}
	if len(roles) != len(ids) {
		return nil, ErrInvalidRole
	}
	return roles, nil
}

func (r *Repository) CreateUser(ctx context.Context, params CreateUserParams) (uint64, error) {
	params.RoleIDs = uniqueUserIDs(params.RoleIDs)
	params.JobIDs = uniqueUserIDs(params.JobIDs)
	err := r.authority(ctx, func(tx *gorm.DB) error {
		if err := validateUserReferences(tx, params.User.PrimaryDepartmentID, params.RoleIDs, params.JobIDs); err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&model.User{}).Where("username = ?", params.User.Username).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrUsernameExists
		}
		if err := tx.Create(&params.User).Error; err != nil {
			if isDuplicateKey(err) {
				return ErrUsernameExists
			}
			return err
		}
		Created(ctx, params.User.ID)
		if err := replaceUserRelations(tx, params.User.ID, params.RoleIDs, params.JobIDs); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("create user: %w", err)
	}
	return params.User.ID, nil
}

func (r *Repository) UpdateUser(ctx context.Context, params UpdateUserParams) error {
	params.RoleIDs = uniqueUserIDs(params.RoleIDs)
	params.JobIDs = uniqueUserIDs(params.JobIDs)
	changed := true
	return r.change(ctx, &changed, params.UserID, func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", params.UserID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := checkEdit(ctx, user); err != nil {
			return err
		}
		var old []uint64
		if err := tx.Model(&model.UserRole{}).Where("user_id=?", params.UserID).Order("role_id").Pluck("role_id", &old).Error; err != nil {
			return err
		}
		slices.Sort(params.RoleIDs)
		rolesChanged := !slices.Equal(old, params.RoleIDs)
		changed = rolesChanged || user.PrimaryDepartmentID != params.PrimaryDepartmentID
		if changed && params.UpdatedBy == params.UserID {
			return ErrAuthorizationChanged
		}

		if err := validateUserReferences(tx, params.PrimaryDepartmentID, params.RoleIDs, params.JobIDs); err != nil {
			return err
		}
		updates := map[string]any{
			"nickname": params.Nickname, "gender": params.Gender, "phone": params.Phone,
			"email": params.Email, "avatar": params.Avatar, "primary_department_id": params.PrimaryDepartmentID,
			"edit_revision": gorm.Expr("edit_revision + 1"), "updated_by": params.UpdatedBy,
		}
		if changed {
			updates["auth_version"] = gorm.Expr("auth_version + 1")
		}
		if err := tx.Model(&model.User{}).Where("id = ? AND deleted_at IS NULL", params.UserID).Updates(updates).Error; err != nil {
			return err
		}
		if !rolesChanged {
			params.RoleIDs = nil
		}
		if err := replaceUserRelations(tx, params.UserID, params.RoleIDs, params.JobIDs); err != nil {
			return err
		}
		if changed {
			if err := revokeUserSessionsTx(tx, params.UserID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) UpdateUserStatus(ctx context.Context, userID, updatedBy uint64, status model.UserStatus) error {
	changed := true
	return r.change(ctx, &changed, userID, func(tx *gorm.DB) error {
		user, err := lockUser(tx, userID)
		if err != nil {
			return err
		}
		if err := checkEdit(ctx, user); err != nil {
			return err
		}
		if user.Status == status {
			changed = false
			return nil
		}
		if status == model.UserStatusActive {
			var roles, jobs []uint64
			if err := tx.Model(&model.UserRole{}).Where("user_id=?", userID).Pluck("role_id", &roles).Error; err != nil {
				return err
			}
			if err := tx.Model(&model.UserJob{}).Where("user_id=?", userID).Pluck("job_id", &jobs).Error; err != nil {
				return err
			}
			if err := validateUserReferences(tx, user.PrimaryDepartmentID, roles, jobs); err != nil {
				return err
			}
		}
		if user.IsSuperAdmin && status != model.UserStatusActive {
			if err := protectLastSuperAdmin(tx, userID); err != nil {
				return err
			}
		}
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"status": status, "edit_revision": gorm.Expr("edit_revision + 1"), "updated_by": updatedBy, "auth_version": gorm.Expr("auth_version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := revokeUserSessionsTx(tx, userID); err != nil {
			return err
		}
		return nil
	})
}

func (r *Repository) SoftDeleteUser(ctx context.Context, userID, updatedBy uint64) error {
	return r.authority(ctx, func(tx *gorm.DB) error {
		user, err := lockUser(tx, userID)
		if err != nil {
			return err
		}
		if err := checkEdit(ctx, user); err != nil {
			return err
		}
		if user.IsSuperAdmin {
			if err := protectLastSuperAdmin(tx, userID); err != nil {
				return err
			}
		}
		now := time.Now().UTC()
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"status": model.UserStatusLeft, "deleted_at": now, "edit_revision": gorm.Expr("edit_revision + 1"), "updated_by": updatedBy,
			"auth_version": gorm.Expr("auth_version + 1"),
		}).Error; err != nil {
			return err
		}
		if err := revokeUserSessionsTx(tx, userID); err != nil {
			return err
		}
		return nil
	})
}

func (r *Repository) ResetUserPassword(ctx context.Context, userID, updatedBy uint64, passwordHash string) error {
	return r.change(ctx, nil, userID, func(tx *gorm.DB) error {
		user, err := lockUser(tx, userID)
		if err != nil {
			return err
		}
		if err := checkEdit(ctx, user); err != nil {
			return err
		}
		if err := tx.Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
			"password_hash": passwordHash, "password_changed_at": gorm.Expr("UTC_TIMESTAMP(6)"),
			"must_change_password": true, "auth_version": gorm.Expr("auth_version + 1"), "edit_revision": gorm.Expr("edit_revision + 1"), "updated_by": updatedBy,
		}).Error; err != nil {
			return err
		}
		return revokeUserSessionsTx(tx, userID)
	})
}

func (r *Repository) loadUserRecords(ctx context.Context, users []model.User) ([]UserRecord, error) {
	if len(users) == 0 {
		return []UserRecord{}, nil
	}
	userIDs := make([]uint64, 0, len(users))
	departmentIDs := make([]uint64, 0, len(users))
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
		departmentIDs = append(departmentIDs, user.PrimaryDepartmentID)
	}

	var departments []model.Department
	if err := r.db.WithContext(ctx).Where("id IN ?", uniqueUserIDs(departmentIDs)).Find(&departments).Error; err != nil {
		return nil, fmt.Errorf("load user departments: %w", err)
	}
	departmentByID := make(map[uint64]model.Department, len(departments))
	for _, department := range departments {
		departmentByID[department.ID] = department
	}

	type roleRow struct {
		UserID      uint64
		ID          uint64
		Code        string
		Name        string
		Level       uint32
		DataScope   model.DataScope
		Status      model.CommonStatus
		IsSystem    bool
		Description string
		CreatedAt   time.Time
		UpdatedAt   time.Time
	}
	var roleRows []roleRow
	if err := r.db.WithContext(ctx).Table("admin_user_roles ur").
		Select("ur.user_id, r.id, r.code, r.name, r.level, r.data_scope, r.status, r.is_system, r.description, r.created_at, r.updated_at").
		Joins("JOIN admin_roles r ON r.id = ur.role_id").Where("ur.user_id IN ?", userIDs).
		Order("r.level, r.id").Scan(&roleRows).Error; err != nil {
		return nil, fmt.Errorf("load user roles: %w", err)
	}
	rolesByUser := make(map[uint64][]model.Role)
	for _, row := range roleRows {
		rolesByUser[row.UserID] = append(rolesByUser[row.UserID], model.Role{
			ID: row.ID, Code: row.Code, Name: row.Name, Level: row.Level, DataScope: row.DataScope,
			Status: row.Status, IsSystem: row.IsSystem, Description: row.Description,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}

	type jobRow struct {
		UserID      uint64
		ID          uint64
		Code        string
		Name        string
		Sort        int
		Status      model.CommonStatus
		Description string
		CreatedAt   time.Time
		UpdatedAt   time.Time
	}
	var jobRows []jobRow
	if err := r.db.WithContext(ctx).Table("admin_user_jobs uj").
		Select("uj.user_id, j.id, j.code, j.name, j.sort, j.status, j.description, j.created_at, j.updated_at").
		Joins("JOIN admin_jobs j ON j.id = uj.job_id").Where("uj.user_id IN ?", userIDs).
		Order("j.sort, j.id").Scan(&jobRows).Error; err != nil {
		return nil, fmt.Errorf("load user jobs: %w", err)
	}
	jobsByUser := make(map[uint64][]model.Job)
	for _, row := range jobRows {
		jobsByUser[row.UserID] = append(jobsByUser[row.UserID], model.Job{
			ID: row.ID, Code: row.Code, Name: row.Name, Sort: row.Sort, Status: row.Status,
			Description: row.Description, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
	}

	records := make([]UserRecord, 0, len(users))
	for _, user := range users {
		record := UserRecord{User: user, Department: departmentByID[user.PrimaryDepartmentID]}
		record.Roles = append([]model.Role{}, rolesByUser[user.ID]...)
		record.Jobs = append([]model.Job{}, jobsByUser[user.ID]...)
		records = append(records, record)
	}
	return records, nil
}

func validateUserReferences(tx *gorm.DB, departmentID uint64, roleIDs, jobIDs []uint64) error {
	var count int64
	if err := tx.Model(&model.Department{}).Where("id = ? AND status = ?", departmentID, model.StatusEnabled).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrInvalidDepartment
	}
	if err := tx.Model(&model.Role{}).Where("id IN ? AND status = ?", roleIDs, model.StatusEnabled).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(roleIDs)) {
		return ErrInvalidRole
	}
	if err := tx.Model(&model.Job{}).Where("id IN ? AND status = ?", jobIDs, model.StatusEnabled).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(jobIDs)) {
		return ErrInvalidJob
	}
	return nil
}

func replaceUserRelations(tx *gorm.DB, userID uint64, roleIDs, jobIDs []uint64) error {
	if roleIDs != nil {
		if err := tx.Where("user_id = ?", userID).Delete(&model.UserRole{}).Error; err != nil {
			return err
		}
	}
	if err := tx.Where("user_id = ?", userID).Delete(&model.UserJob{}).Error; err != nil {
		return err
	}
	roles := make([]model.UserRole, 0, len(roleIDs))
	for _, roleID := range roleIDs {
		roles = append(roles, model.UserRole{UserID: userID, RoleID: roleID})
	}
	if len(roles) > 0 {
		if err := tx.Create(&roles).Error; err != nil {
			return err
		}
	}
	jobs := make([]model.UserJob, 0, len(jobIDs))
	for _, jobID := range jobIDs {
		jobs = append(jobs, model.UserJob{UserID: userID, JobID: jobID})
	}
	if len(jobs) > 0 {
		return tx.Create(&jobs).Error
	}
	return nil
}

func revokeUserSessionsTx(tx *gorm.DB, userID uint64) error {
	return tx.Model(&model.Session{}).Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", gorm.Expr("UTC_TIMESTAMP(6)")).Error
}

func lockUser(tx *gorm.DB, userID uint64) (model.User, error) {
	var user model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND deleted_at IS NULL", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

func protectLastSuperAdmin(tx *gorm.DB, targetID uint64) error {
	var users []model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id").Where("is_super_admin = ? AND status = ? AND deleted_at IS NULL", true, model.UserStatusActive).Find(&users).Error; err != nil {
		return err
	}
	for _, user := range users {
		if user.ID != targetID {
			return nil
		}
	}
	return ErrLastSuperAdmin
}

func uniqueUserIDs(ids []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(ids))
	result := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func userSort(sort string) string {
	switch sort {
	case "created_at":
		return "created_at ASC, id ASC"
	case "username":
		return "username ASC, id ASC"
	case "-username":
		return "username DESC, id DESC"
	case "nickname":
		return "nickname ASC, id ASC"
	case "-nickname":
		return "nickname DESC, id DESC"
	default:
		return "created_at DESC, id DESC"
	}
}

func isDuplicateKey(err error) bool {
	var mysqlError *mysql.MySQLError
	return errors.As(err, &mysqlError) && mysqlError.Number == 1062
}
