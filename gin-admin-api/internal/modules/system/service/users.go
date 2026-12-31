package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

var (
	ErrSelfUserOperation = errors.New("the current user cannot perform this operation on itself")
	ErrRoleLevel         = errors.New("cannot assign or manage a role above the current user's level")
	ErrUserDataScope     = errors.New("user is outside the current user's data scope")
	ErrUserValidation    = errors.New("invalid user input")
)

type UserService struct {
	repository       *repository.Repository
	projection       AuthorizationProjection
	passwordMinimum  int
	generatePassword func(string) ([]byte, error)
}

type ListUsersInput struct {
	Keyword      string
	Status       *model.UserStatus
	DepartmentID *uint64
	Page         int
	PageSize     int
	Sort         string
}

type UserList struct {
	Items    []UserDTO `json:"items"`
	Total    int64     `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
}

type UserDTO struct {
	EditRevision        uint64            `json:"edit_revision,string"`
	ID                  uint64            `json:"id"`
	Username            string            `json:"username"`
	Nickname            string            `json:"nickname"`
	Gender              string            `json:"gender"`
	Phone               string            `json:"phone"`
	Email               string            `json:"email"`
	Avatar              string            `json:"avatar"`
	PrimaryDepartmentID uint64            `json:"primary_department_id"`
	Department          DepartmentSummary `json:"department"`
	Roles               []RoleSummary     `json:"roles"`
	RoleIDs             []uint64          `json:"role_ids"`
	Jobs                []JobSummary      `json:"jobs"`
	JobIDs              []uint64          `json:"job_ids"`
	Status              model.UserStatus  `json:"status"`
	IsSuperAdmin        bool              `json:"is_super_admin"`
	MustChangePassword  bool              `json:"must_change_password"`
	Manageable          bool              `json:"manageable"`
	LastLoginAt         *time.Time        `json:"last_login_at"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

type CreateUserInput struct {
	Username            string
	Password            string
	Nickname            string
	Gender              string
	Phone               string
	Email               string
	Avatar              string
	PrimaryDepartmentID uint64
	RoleIDs             []uint64
	JobIDs              []uint64
	Status              model.UserStatus
}

type UpdateUserInput struct {
	Nickname            string
	Gender              string
	Phone               string
	Email               string
	Avatar              string
	PrimaryDepartmentID uint64
	RoleIDs             []uint64
	JobIDs              []uint64
}

func NewUserService(repo *repository.Repository, passwordMinimum int, projection AuthorizationProjection) *UserService {
	return &UserService{
		repository: repo, projection: projection, passwordMinimum: passwordMinimum,
		generatePassword: func(password string) ([]byte, error) {
			return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		},
	}
}

func (s *UserService) List(ctx context.Context, actor model.User, input ListUsersInput) (UserList, error) {
	if input.Page < 1 {
		input.Page = 1
	}
	if input.PageSize < 1 {
		input.PageSize = 20
	}
	if input.PageSize > 100 {
		input.PageSize = 100
	}
	dataScope, err := s.userDataScope(ctx, actor)
	if err != nil {
		return UserList{}, err
	}
	records, total, err := s.repository.ListUsers(ctx, repository.UserFilter{
		Keyword: input.Keyword, Status: input.Status, DepartmentID: input.DepartmentID,
		DataScope: dataScope,
		Offset:    (input.Page - 1) * input.PageSize, Limit: input.PageSize, Sort: input.Sort,
	})
	if err != nil {
		return UserList{}, err
	}
	items := make([]UserDTO, 0, len(records))
	for _, record := range records {
		dto := userDTO(record)
		dto.Manageable = s.authorizeTarget(ctx, actor, record) == nil
		items = append(items, dto)
	}
	return UserList{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, nil
}

func (s *UserService) Detail(ctx context.Context, actor model.User, userID uint64) (UserDTO, error) {
	record, err := s.repository.UserRecordByID(ctx, userID)
	if err != nil {
		return UserDTO{}, err
	}
	if err := s.authorizeDataScope(ctx, actor, record.User); err != nil {
		return UserDTO{}, err
	}
	dto := userDTO(record)
	dto.Manageable = s.authorizeTarget(ctx, actor, record) == nil
	return dto, nil
}

func (s *UserService) Create(ctx context.Context, actor model.User, input CreateUserInput) (UserDTO, error) {
	normalizeCreateUser(&input)
	if !localRoute(input.Avatar) {
		return UserDTO{}, ErrUserValidation
	}
	if err := validateManagedUser(input.Username, input.Nickname, input.Gender, input.PrimaryDepartmentID, input.RoleIDs, input.JobIDs, input.Status); err != nil {
		return UserDTO{}, err
	}
	if err := s.validateGender(ctx, input.Gender); err != nil {
		return UserDTO{}, err
	}
	if err := ValidatePassword(input.Password, s.passwordMinimum); err != nil {
		return UserDTO{}, fmt.Errorf("%w: %v", ErrUserValidation, err)
	}
	if err := s.authorizeRoles(ctx, actor, input.RoleIDs); err != nil {
		return UserDTO{}, err
	}
	if err := s.authorizeDepartment(ctx, actor, input.PrimaryDepartmentID); err != nil {
		return UserDTO{}, err
	}
	hash, err := s.generatePassword(input.Password)
	if err != nil {
		return UserDTO{}, fmt.Errorf("hash password: %w", err)
	}
	actorID := actor.ID
	id, err := s.repository.CreateUser(ctx, repository.CreateUserParams{
		User: model.User{
			Username: input.Username, PasswordHash: string(hash), Nickname: input.Nickname,
			Gender: input.Gender, Phone: input.Phone, Email: input.Email, Avatar: input.Avatar,
			PrimaryDepartmentID: input.PrimaryDepartmentID, Status: input.Status,
			MustChangePassword: true, AuthVersion: 1, CreatedBy: &actorID, UpdatedBy: &actorID,
		},
		RoleIDs: input.RoleIDs, JobIDs: input.JobIDs,
	})
	if err != nil {
		return UserDTO{}, err
	}
	if err := s.rebuildAuthorization(ctx); err != nil {
		return UserDTO{}, err
	}
	return s.Detail(ctx, actor, id)
}

func (s *UserService) Update(ctx context.Context, actor model.User, userID uint64, input UpdateUserInput) (UserDTO, error) {
	normalizeUpdateUser(&input)
	if !localRoute(input.Avatar) {
		return UserDTO{}, ErrUserValidation
	}
	if err := validateManagedUser("unchanged", input.Nickname, input.Gender, input.PrimaryDepartmentID, input.RoleIDs, input.JobIDs, model.UserStatusActive); err != nil {
		return UserDTO{}, err
	}
	if err := s.validateGender(ctx, input.Gender); err != nil {
		return UserDTO{}, err
	}
	current, err := s.repository.UserRecordByID(ctx, userID)
	if err != nil {
		return UserDTO{}, err
	}
	if err := s.authorizeTarget(ctx, actor, current); err != nil {
		return UserDTO{}, err
	}
	if err := s.authorizeRoles(ctx, actor, input.RoleIDs); err != nil {
		return UserDTO{}, err
	}
	if err := s.authorizeDepartment(ctx, actor, input.PrimaryDepartmentID); err != nil {
		return UserDTO{}, err
	}
	currentRoleIDs := roleIDs(current.Roles)
	securityChanged := current.User.PrimaryDepartmentID != input.PrimaryDepartmentID || !sameIDs(currentRoleIDs, input.RoleIDs)
	if actor.ID == userID && securityChanged {
		return UserDTO{}, ErrSelfUserOperation
	}
	if err := s.repository.UpdateUser(ctx, repository.UpdateUserParams{
		UserID: userID, Nickname: input.Nickname, Gender: input.Gender, Phone: input.Phone,
		Email: input.Email, Avatar: input.Avatar, PrimaryDepartmentID: input.PrimaryDepartmentID,
		RoleIDs: input.RoleIDs, JobIDs: input.JobIDs, UpdatedBy: actor.ID,
	}); err != nil {
		return UserDTO{}, err
	}
	if securityChanged {
		if err := s.rebuildAuthorization(ctx); err != nil {
			return UserDTO{}, err
		}
	}
	return s.Detail(ctx, actor, userID)
}

func (s *UserService) SetStatus(ctx context.Context, actor model.User, userID uint64, status model.UserStatus) error {
	if userID == actor.ID && status != model.UserStatusActive {
		return ErrSelfUserOperation
	}
	if !validUserStatus(status) {
		return ErrUserValidation
	}
	target, err := s.repository.UserRecordByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.authorizeTarget(ctx, actor, target); err != nil {
		return err
	}
	if err := s.repository.UpdateUserStatus(ctx, userID, actor.ID, status); err != nil {
		return err
	}
	return s.rebuildAuthorization(ctx)
}

func (s *UserService) Delete(ctx context.Context, actor model.User, userID uint64) error {
	if userID == actor.ID {
		return ErrSelfUserOperation
	}
	target, err := s.repository.UserRecordByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.authorizeTarget(ctx, actor, target); err != nil {
		return err
	}
	if err := s.repository.SoftDeleteUser(ctx, userID, actor.ID); err != nil {
		return err
	}
	return s.rebuildAuthorization(ctx)
}

func (s *UserService) ResetPassword(ctx context.Context, actor model.User, userID uint64, newPassword string) error {
	if userID == actor.ID {
		return ErrSelfUserOperation
	}
	if err := ValidatePassword(newPassword, s.passwordMinimum); err != nil {
		return fmt.Errorf("%w: %v", ErrUserValidation, err)
	}
	target, err := s.repository.UserRecordByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.authorizeTarget(ctx, actor, target); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(target.User.PasswordHash), []byte(newPassword)) == nil {
		return fmt.Errorf("%w: new password must differ from current password", ErrUserValidation)
	}
	hash, err := s.generatePassword(newPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	return s.repository.ResetUserPassword(ctx, userID, actor.ID, string(hash))
}

func (s *UserService) authorizeRoles(ctx context.Context, actor model.User, targetRoleIDs []uint64) error {
	targetRoles, err := s.repository.EnabledRolesByIDs(ctx, targetRoleIDs)
	if err != nil {
		return err
	}
	for _, role := range targetRoles {
		if role.IsSystem {
			return ErrRoleLevel
		}
	}
	if actor.IsSuperAdmin {
		return nil
	}
	actorRoles, err := s.repository.RolesByUserID(ctx, actor.ID)
	if err != nil {
		return err
	}
	actorLevel, ok := highestRoleLevel(actorRoles)
	if !ok {
		return ErrRoleLevel
	}
	actorNodes, err := s.repository.PermissionNodesForUser(ctx, actor.ID, false)
	if err != nil {
		return err
	}
	allowedPermissions := make(map[uint64]struct{}, len(actorNodes))
	for _, node := range actorNodes {
		allowedPermissions[node.ID] = struct{}{}
	}
	for _, role := range targetRoles {
		if role.Level < actorLevel {
			return ErrRoleLevel
		}
		aggregate, err := s.repository.RoleAggregateByID(ctx, role.ID)
		if err != nil {
			return err
		}
		if err := ensureRoleDataScopeAuthority(ctx, s.repository, actor, role.DataScope, aggregate.DepartmentIDs); err != nil {
			return ErrRoleLevel
		}
		for _, permissionID := range aggregate.PermissionIDs {
			if _, allowed := allowedPermissions[permissionID]; !allowed {
				return ErrRoleLevel
			}
		}
	}
	return nil
}

func (s *UserService) authorizeTarget(ctx context.Context, actor model.User, target repository.UserRecord) error {
	if actor.IsSuperAdmin {
		return nil
	}
	if err := s.authorizeDataScope(ctx, actor, target.User); err != nil {
		return err
	}
	if target.User.IsSuperAdmin {
		return ErrRoleLevel
	}
	return s.authorizeRoles(ctx, actor, roleIDs(target.Roles))
}

func (s *UserService) userDataScope(ctx context.Context, actor model.User) (*repository.UserDataScopeFilter, error) {
	constraint, err := aggregateUserDataScope(ctx, s.repository, actor)
	if err != nil {
		return nil, err
	}
	return &repository.UserDataScopeFilter{
		All: constraint.All, Self: constraint.Self, UserID: constraint.UserID,
		DepartmentIDs: constraint.DepartmentIDs,
	}, nil
}

func (s *UserService) authorizeDataScope(ctx context.Context, actor model.User, target model.User) error {
	constraint, err := s.userDataScope(ctx, actor)
	if err != nil {
		return err
	}
	if constraint.All || (constraint.Self && constraint.UserID == target.ID) || containsUint64(constraint.DepartmentIDs, target.PrimaryDepartmentID) {
		return nil
	}
	return ErrUserDataScope
}

func (s *UserService) authorizeDepartment(ctx context.Context, actor model.User, departmentID uint64) error {
	constraint, err := s.userDataScope(ctx, actor)
	if err != nil {
		return err
	}
	if constraint.All || containsUint64(constraint.DepartmentIDs, departmentID) {
		return nil
	}
	return ErrUserDataScope
}

func highestRoleLevel(roles []model.Role) (uint32, bool) {
	var level uint32
	found := false
	for _, role := range roles {
		if role.Status != model.StatusEnabled {
			continue
		}
		if !found || role.Level < level {
			level, found = role.Level, true
		}
	}
	return level, found
}

func (s *UserService) rebuildAuthorization(ctx context.Context) error {
	if s.projection == nil {
		return errors.New("authorization projection is required")
	}
	// Publication already committed. The next request synchronizes or fails closed.
	_ = s.projection.Rebuild(ctx)
	return nil
}

func userDTO(record repository.UserRecord) UserDTO {
	roles := make([]RoleSummary, 0, len(record.Roles))
	roleIDList := make([]uint64, 0, len(record.Roles))
	for _, role := range record.Roles {
		roles = append(roles, RoleSummary{ID: role.ID, Code: role.Code, Name: role.Name, Level: role.Level})
		roleIDList = append(roleIDList, role.ID)
	}
	jobs := make([]JobSummary, 0, len(record.Jobs))
	jobIDList := make([]uint64, 0, len(record.Jobs))
	for _, job := range record.Jobs {
		jobs = append(jobs, JobSummary{ID: job.ID, Code: job.Code, Name: job.Name})
		jobIDList = append(jobIDList, job.ID)
	}
	return UserDTO{
		EditRevision: record.User.EditRevision, ID: record.User.ID, Username: record.User.Username, Nickname: record.User.Nickname,
		Gender: record.User.Gender, Phone: record.User.Phone, Email: record.User.Email, Avatar: record.User.Avatar,
		PrimaryDepartmentID: record.User.PrimaryDepartmentID,
		Department:          DepartmentSummary{ID: record.Department.ID, Code: record.Department.Code, Name: record.Department.Name},
		Roles:               roles, RoleIDs: roleIDList, Jobs: jobs, JobIDs: jobIDList, Status: record.User.Status,
		IsSuperAdmin: record.User.IsSuperAdmin, MustChangePassword: record.User.MustChangePassword,
		LastLoginAt: record.User.LastLoginAt, CreatedAt: record.User.CreatedAt, UpdatedAt: record.User.UpdatedAt,
	}
}

func normalizeCreateUser(input *CreateUserInput) {
	input.Username = strings.TrimSpace(input.Username)
	input.Nickname = strings.TrimSpace(input.Nickname)
	input.Gender = strings.TrimSpace(input.Gender)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Email = strings.TrimSpace(input.Email)
	input.Avatar = strings.TrimSpace(input.Avatar)
	input.RoleIDs = uniqueIDs(input.RoleIDs)
	input.JobIDs = uniqueIDs(input.JobIDs)
	if input.Status == "" {
		input.Status = model.UserStatusActive
	}
}

func normalizeUpdateUser(input *UpdateUserInput) {
	input.Nickname = strings.TrimSpace(input.Nickname)
	input.Gender = strings.TrimSpace(input.Gender)
	input.Phone = strings.TrimSpace(input.Phone)
	input.Email = strings.TrimSpace(input.Email)
	input.Avatar = strings.TrimSpace(input.Avatar)
	input.RoleIDs = uniqueIDs(input.RoleIDs)
	input.JobIDs = uniqueIDs(input.JobIDs)
}

func validateManagedUser(username, nickname, gender string, departmentID uint64, roleIDs, jobIDs []uint64, status model.UserStatus) error {
	if username == "" || nickname == "" || departmentID == 0 || len(roleIDs) == 0 || len(jobIDs) == 0 || !validUserStatus(status) {
		return ErrUserValidation
	}
	return nil
}

func (s *UserService) validateGender(ctx context.Context, gender string) error {
	if gender == "" {
		return nil
	}
	enabled, err := s.repository.DictionaryValueEnabled(ctx, "sys_user_gender", gender)
	if err != nil {
		return err
	}
	if !enabled {
		return ErrUserValidation
	}
	return nil
}

func validUserStatus(status model.UserStatus) bool {
	switch status {
	case model.UserStatusActive, model.UserStatusDisabled, model.UserStatusLocked, model.UserStatusLeft:
		return true
	default:
		return false
	}
}

func uniqueIDs(ids []uint64) []uint64 {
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

func roleIDs(roles []model.Role) []uint64 {
	ids := make([]uint64, 0, len(roles))
	for _, role := range roles {
		ids = append(ids, role.ID)
	}
	return ids
}

func sameIDs(left, right []uint64) bool {
	leftSet := make(map[uint64]struct{}, len(left))
	for _, id := range left {
		leftSet[id] = struct{}{}
	}
	if len(leftSet) != len(right) {
		return false
	}
	for _, id := range right {
		if _, exists := leftSet[id]; !exists {
			return false
		}
	}
	return true
}
