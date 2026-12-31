package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	appmiddleware "gin-admin-api/internal/transport/http/middleware"
	"gin-admin-api/internal/transport/http/response"
)

type AdminAuthHandler struct {
	service    *service.AdminAuthService
	repository *repository.Repository
	captcha    *service.CaptchaService
}

func NewAdminAuthHandler(authService *service.AdminAuthService, repo *repository.Repository, captchaService *service.CaptchaService) *AdminAuthHandler {
	return &AdminAuthHandler{service: authService, repository: repo, captcha: captchaService}
}

type loginRequest struct {
	Username      string `json:"username" binding:"required,min=2,max=64"`
	Password      string `json:"password" binding:"required,max=128"`
	Remember      bool   `json:"remember"`
	CaptchaID     string `json:"captcha_id" binding:"max=64"`
	CaptchaAnswer string `json:"captcha_answer" binding:"max=3"`
}

func (h *AdminAuthHandler) Captcha(c *gin.Context) {
	if h.captcha == nil {
		response.Error(c, http.StatusServiceUnavailable, "CAPTCHA_UNAVAILABLE", "captcha service is unavailable")
		return
	}
	challenge, err := h.captcha.Generate(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "CAPTCHA_UNAVAILABLE", "captcha service is unavailable")
		return
	}
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Pragma", "no-cache")
	response.OK(c, challenge)
}

func (h *AdminAuthHandler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid login request")
		return
	}
	if h.captcha == nil {
		response.Error(c, http.StatusServiceUnavailable, "CAPTCHA_UNAVAILABLE", "captcha service is unavailable")
		return
	}
	if err := h.captcha.Verify(c.Request.Context(), request.CaptchaID, request.CaptchaAnswer); err != nil {
		if errors.Is(err, service.ErrCaptchaInvalid) {
			response.Error(c, http.StatusBadRequest, "CAPTCHA_INVALID", "captcha is incorrect or expired")
			return
		}
		response.Error(c, http.StatusServiceUnavailable, "CAPTCHA_UNAVAILABLE", "captcha service is unavailable")
		return
	}
	result, err := h.service.Login(c.Request.Context(), request.Username, request.Password, clientInfo(c))
	if err != nil {
		if errors.Is(err, service.ErrSessionUnavailable) {
			response.Error(c, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "session service is unavailable")
			return
		}
		if errors.Is(err, service.ErrInvalidCredentials) || errors.Is(err, service.ErrAccountUnavailable) || errors.Is(err, service.ErrSessionInvalid) {
			response.Error(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "username or password is incorrect")
			return
		}
		response.Error(c, http.StatusInternalServerError, "LOGIN_FAILED", "login failed")
		return
	}
	response.OK(c, result)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required,max=512"`
}

func (h *AdminAuthHandler) Refresh(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request refreshRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "refresh token is required")
		return
	}
	result, err := h.service.Refresh(c.Request.Context(), request.RefreshToken)
	if errors.Is(err, service.ErrSessionUnavailable) {
		response.Error(c, http.StatusServiceUnavailable, "SESSION_UNAVAILABLE", "session service is unavailable")
		return
	}
	if err != nil {
		response.Error(c, http.StatusUnauthorized, "SESSION_INVALID", "session is invalid or expired")
		return
	}
	response.OK(c, result)
}

func (h *AdminAuthHandler) Logout(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	if err := h.service.Logout(c.Request.Context(), principal.SessionID); err != nil {
		response.Error(c, http.StatusInternalServerError, "LOGOUT_FAILED", "logout failed")
		return
	}
	response.NoContent(c)
}

func (h *AdminAuthHandler) Me(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	result, err := h.service.Current(c.Request.Context(), principal.User)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "CURRENT_USER_FAILED", "failed to load current user")
		return
	}
	response.OK(c, gin.H{
		"user": result.User, "roles": roleCodes(result.User.Roles), "permissions": result.Permissions,
		"super_admin": result.User.SuperAdmin, "auth_version": result.User.AuthVersion,
	})
}

func (h *AdminAuthHandler) Menus(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	result, err := h.service.Current(c.Request.Context(), principal.User)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "MENUS_FAILED", "failed to load menus")
		return
	}
	response.OK(c, result.Menus)
}

type profileRequest struct {
	Nickname string `json:"nickname" binding:"required,min=1,max=64"`
	Gender   string `json:"gender" binding:"omitempty,max=100"`
	Phone    string `json:"phone" binding:"omitempty,max=32"`
	Email    string `json:"email" binding:"omitempty,email,max=191"`
	Avatar   string `json:"avatar" binding:"omitempty,max=500"`
}

func (h *AdminAuthHandler) UpdateProfile(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var request profileRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid profile")
		return
	}
	if err := h.service.UpdateProfile(c.Request.Context(), principal.User.ID, request.Nickname, request.Gender, request.Phone, request.Email, request.Avatar); err != nil {
		if writeMutationError(c, err) {
			return
		}
		if errors.Is(err, service.ErrProfileInvalid) {
			response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid profile")
			return
		}
		response.Error(c, http.StatusInternalServerError, "PROFILE_UPDATE_FAILED", "failed to update profile")
		return
	}
	response.NoContent(c)
}

type passwordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required,max=128"`
	NewPassword     string `json:"new_password" binding:"required,max=128"`
}

func (h *AdminAuthHandler) ChangePassword(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var request passwordRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid password request")
		return
	}
	if err := h.service.ChangePassword(c.Request.Context(), principal.User, request.CurrentPassword, request.NewPassword); err != nil {
		if errors.Is(err, service.ErrCurrentPassword) {
			response.Error(c, http.StatusBadRequest, "CURRENT_PASSWORD_INVALID", "current password is incorrect")
			return
		}
		if writeMutationError(c, err) {
			return
		}
		switch {
		case errors.Is(err, service.ErrPasswordPolicy):
			response.Error(c, 400, "PASSWORD_INVALID", "new password does not satisfy policy")
		case errors.Is(err, service.ErrPasswordReused):
			response.Error(c, 400, "PASSWORD_REUSED", "new password must differ")
		case errors.Is(err, service.ErrSessionUnavailable):
			response.Error(c, 503, "SESSION_UNAVAILABLE", "session unavailable")
		default:
			response.Error(c, 500, "PASSWORD_CHANGE_FAILED", "password change failed")
		}
		return
	}
	response.NoContent(c)
}

func (h *AdminAuthHandler) Security(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	sessions, err := h.repository.ListUserSessions(c.Request.Context(), principal.User.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "SECURITY_FAILED", "failed to load security status")
		return
	}
	response.OK(c, gin.H{
		"password_changed_at":  principal.User.PasswordChangedAt,
		"must_change_password": principal.User.MustChangePassword,
		"active_sessions":      len(sessions),
	})
}

func (h *AdminAuthHandler) Sessions(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	sessions, err := h.repository.ListUserSessions(c.Request.Context(), principal.User.ID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "SESSIONS_FAILED", "failed to load sessions")
		return
	}
	items := make([]gin.H, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, gin.H{
			"id": session.ID, "device": session.Device, "ip": session.IPAddress, "location": "",
			"loginAt": session.CreatedAt, "lastActiveAt": session.LastSeenAt, "current": session.ID == principal.SessionID,
		})
	}
	response.OK(c, items)
}

func (h *AdminAuthHandler) RevokeSession(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	session, err := h.repository.SessionByID(c.Request.Context(), c.Param("id"))
	if err != nil || session.UserID != principal.User.ID {
		response.Error(c, http.StatusNotFound, "SESSION_NOT_FOUND", "session not found")
		return
	}
	if err := h.service.Logout(c.Request.Context(), session.ID); err != nil {
		response.Error(c, http.StatusInternalServerError, "SESSION_REVOKE_FAILED", "failed to revoke session")
		return
	}
	response.NoContent(c)
}

func (h *AdminAuthHandler) LoginLogs(c *gin.Context) {
	principal, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	page, pageSize := pageRequest(c)
	logs, total, err := h.repository.ListLoginLogs(c.Request.Context(), principal.User.ID, (page-1)*pageSize, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "LOGIN_LOGS_FAILED", "failed to load login logs")
		return
	}
	items := make([]gin.H, 0, len(logs))
	for _, item := range logs {
		status := strings.ToLower(item.Status)
		items = append(items, gin.H{
			"id": item.ID, "userId": item.UserID, "username": item.Username, "loginAt": item.CreatedAt,
			"ip": item.IPAddress, "location": item.Location, "device": item.Device, "status": status, "message": item.Message,
		})
	}
	response.OK(c, response.Page[gin.H]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func clientInfo(c *gin.Context) service.ClientInfo {
	return service.ClientInfo{IPAddress: c.ClientIP(), UserAgent: c.Request.UserAgent(), Device: c.GetHeader("X-Device-Name")}
}

func roleCodes(roles []service.RoleSummary) []string {
	result := make([]string, 0, len(roles))
	for _, role := range roles {
		result = append(result, role.Code)
	}
	return result
}

func pageRequest(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
