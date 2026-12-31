package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	appmiddleware "gin-admin-api/internal/transport/http/middleware"
	"gin-admin-api/internal/transport/http/response"
)

type UserHandler struct {
	service *service.UserService
}

func NewUserHandler(userService *service.UserService) *UserHandler {
	return &UserHandler{service: userService}
}

type createUserRequest struct {
	Username            string           `json:"username" binding:"required,min=2,max=64"`
	Password            string           `json:"password" binding:"required,max=128"`
	Nickname            string           `json:"nickname" binding:"required,min=1,max=64"`
	Gender              string           `json:"gender" binding:"omitempty,max=100"`
	Phone               string           `json:"phone" binding:"omitempty,max=32"`
	Email               string           `json:"email" binding:"omitempty,email,max=191"`
	Avatar              string           `json:"avatar" binding:"omitempty,max=500"`
	PrimaryDepartmentID uint64           `json:"primary_department_id" binding:"required"`
	RoleIDs             []uint64         `json:"role_ids" binding:"required,min=1,dive,gt=0"`
	JobIDs              []uint64         `json:"job_ids" binding:"required,min=1,dive,gt=0"`
	Status              model.UserStatus `json:"status" binding:"omitempty,oneof=ACTIVE DISABLED LOCKED LEFT"`
}

type updateUserRequest struct {
	ExpectedRevision    string   `json:"expected_revision" binding:"required"`
	Nickname            string   `json:"nickname" binding:"required,min=1,max=64"`
	Gender              string   `json:"gender" binding:"omitempty,max=100"`
	Phone               string   `json:"phone" binding:"omitempty,max=32"`
	Email               string   `json:"email" binding:"omitempty,email,max=191"`
	Avatar              string   `json:"avatar" binding:"omitempty,max=500"`
	PrimaryDepartmentID uint64   `json:"primary_department_id" binding:"required"`
	RoleIDs             []uint64 `json:"role_ids" binding:"required,min=1,dive,gt=0"`
	JobIDs              []uint64 `json:"job_ids" binding:"required,min=1,dive,gt=0"`
}

type updateUserStatusRequest struct {
	ExpectedRevision string           `json:"expected_revision" binding:"required"`
	Status           model.UserStatus `json:"status" binding:"required,oneof=ACTIVE DISABLED LOCKED LEFT"`
}

type resetUserPasswordRequest struct {
	ExpectedRevision string `json:"expected_revision" binding:"required"`
	NewPassword      string `json:"new_password" binding:"required,max=128"`
}

func (h *UserHandler) List(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	page, pageSize := pageRequest(c)
	var status *model.UserStatus
	if value := strings.TrimSpace(c.Query("status")); value != "" {
		parsed := model.UserStatus(strings.ToUpper(value))
		if !userStatusValid(parsed) {
			response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user status")
			return
		}
		status = &parsed
	}
	departmentID, ok := optionalUint64(c, "department_id")
	if !ok {
		return
	}
	result, err := h.service.List(c.Request.Context(), actor, service.ListUsersInput{
		Keyword: c.Query("keyword"), Status: status, DepartmentID: departmentID,
		Page: page, PageSize: pageSize, Sort: c.Query("sort"),
	})
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *UserHandler) Detail(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	userID, ok := userIDParam(c)
	if !ok {
		return
	}
	result, err := h.service.Detail(c.Request.Context(), actor, userID)
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *UserHandler) Create(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	var request createUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user request")
		return
	}
	result, err := h.service.Create(c.Request.Context(), actor, service.CreateUserInput{
		Username: request.Username, Password: request.Password, Nickname: request.Nickname,
		Gender: request.Gender, Phone: request.Phone, Email: request.Email, Avatar: request.Avatar,
		PrimaryDepartmentID: request.PrimaryDepartmentID, RoleIDs: request.RoleIDs, JobIDs: request.JobIDs,
		Status: request.Status,
	})
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.Created(c, result)
}

func (h *UserHandler) Update(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	userID, ok := userIDParam(c)
	if !ok {
		return
	}
	var request updateUserRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user request")
		return
	}
	if !requireRevision(c, request.ExpectedRevision) {
		return
	}
	result, err := h.service.Update(c.Request.Context(), actor, userID, service.UpdateUserInput{
		Nickname: request.Nickname, Gender: request.Gender, Phone: request.Phone, Email: request.Email,
		Avatar: request.Avatar, PrimaryDepartmentID: request.PrimaryDepartmentID,
		RoleIDs: request.RoleIDs, JobIDs: request.JobIDs,
	})
	if err != nil {
		writeUserError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *UserHandler) SetStatus(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	userID, ok := userIDParam(c)
	if !ok {
		return
	}
	var request updateUserStatusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user status request")
		return
	}
	if !requireRevision(c, request.ExpectedRevision) {
		return
	}
	if err := h.service.SetStatus(c.Request.Context(), actor, userID, request.Status); err != nil {
		writeUserError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *UserHandler) Delete(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	userID, ok := userIDParam(c)
	if !ok {
		return
	}
	if !requireRevision(c, c.Query("expected_revision")) {
		return
	}
	if err := h.service.Delete(c.Request.Context(), actor, userID); err != nil {
		writeUserError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *UserHandler) ResetPassword(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	userID, ok := userIDParam(c)
	if !ok {
		return
	}
	var request resetUserPasswordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "new password is required")
		return
	}
	if !requireRevision(c, request.ExpectedRevision) {
		return
	}
	if err := h.service.ResetPassword(c.Request.Context(), actor, userID, request.NewPassword); err != nil {
		writeUserError(c, err)
		return
	}
	response.NoContent(c)
}

func userPrincipal(c *gin.Context) (model.User, bool) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return model.User{}, false
	}
	return principal.User, true
}

func userIDParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid user id")
		return 0, false
	}
	return id, true
}

func optionalUint64(c *gin.Context, name string) (*uint64, bool) {
	value := strings.TrimSpace(c.Query(name))
	if value == "" {
		return nil, true
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil || parsed == 0 {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid "+name)
		return nil, false
	}
	return &parsed, true
}

func userStatusValid(status model.UserStatus) bool {
	switch status {
	case model.UserStatusActive, model.UserStatusDisabled, model.UserStatusLocked, model.UserStatusLeft:
		return true
	default:
		return false
	}
}

func writeUserError(c *gin.Context, err error) {
	if writeMutationError(c, err) {
		return
	}
	switch {
	case errors.Is(err, repository.ErrNotFound):
		response.Error(c, http.StatusNotFound, "USER_NOT_FOUND", "user not found")
	case errors.Is(err, repository.ErrUsernameExists):
		response.Error(c, http.StatusConflict, "USERNAME_EXISTS", "username already exists")
	case errors.Is(err, repository.ErrInvalidDepartment):
		response.Error(c, http.StatusBadRequest, "DEPARTMENT_INVALID", "department is not enabled or does not exist")
	case errors.Is(err, repository.ErrInvalidRole):
		response.Error(c, http.StatusBadRequest, "ROLE_INVALID", "one or more roles are not enabled or do not exist")
	case errors.Is(err, repository.ErrInvalidJob):
		response.Error(c, http.StatusBadRequest, "JOB_INVALID", "one or more jobs are not enabled or do not exist")
	case errors.Is(err, repository.ErrLastSuperAdmin):
		response.Error(c, http.StatusConflict, "LAST_SUPER_ADMIN", "the last super administrator cannot be disabled or deleted")
	case errors.Is(err, service.ErrSelfUserOperation):
		response.Error(c, http.StatusConflict, "SELF_OPERATION_FORBIDDEN", "the current user cannot perform this operation on itself")
	case errors.Is(err, service.ErrRoleLevel):
		response.Error(c, http.StatusForbidden, "ROLE_LEVEL_FORBIDDEN", "cannot assign or manage a role above the current user's level")
	case errors.Is(err, service.ErrUserDataScope):
		response.Error(c, http.StatusForbidden, "DATA_SCOPE_FORBIDDEN", "user is outside the current user's data scope")
	case errors.Is(err, service.ErrUserValidation):
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		response.Error(c, http.StatusInternalServerError, "USER_OPERATION_FAILED", "user operation failed")
	}
}

func requireRevision(c *gin.Context, raw string) bool {
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != raw {
		response.Error(c, 400, "VALIDATION_ERROR", "positive expected_revision string required")
		return false
	}
	c.Request = c.Request.WithContext(repository.WithExpectedRevision(c.Request.Context(), n))
	return true
}
func writeMutationError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, repository.ErrUserRevision):
		response.Error(c, 409, "USER_REVISION_CONFLICT", "reload and review the user")
	case errors.Is(err, repository.ErrAuthorizationChanged):
		response.Error(c, 409, "AUTHORIZATION_CHANGED", "permissions changed, review before submitting")
	case errors.Is(err, repository.ErrAuthorizationUnavailable):
		response.Error(c, 503, "AUTHORIZATION_UNAVAILABLE", "authorization unavailable")
	case errors.Is(err, repository.ErrActorExpired):
		response.Error(c, 401, "SESSION_INVALID", "session invalid")
	case errors.Is(err, repository.ErrCommitUnknown):
		response.Error(c, 503, "COMMIT_UNKNOWN", "verify the result before retrying")
	default:
		return false
	}
	return true
}
