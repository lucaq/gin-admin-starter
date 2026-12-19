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

type RoleHandler struct {
	service *service.RoleService
}

func NewRoleHandler(roleService *service.RoleService) *RoleHandler {
	return &RoleHandler{service: roleService}
}

func (h *RoleHandler) List(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	page, pageSize := pageRequest(c)
	status := model.CommonStatus(strings.ToUpper(strings.TrimSpace(c.Query("status"))))
	if status != "" && status != model.StatusEnabled && status != model.StatusDisabled {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "status must be ENABLED or DISABLED")
		return
	}
	result, err := h.service.List(c.Request.Context(), actor, service.RoleListInput{
		Keyword: c.Query("keyword"), Status: status, Page: page, PageSize: pageSize,
	})
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *RoleHandler) Get(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.service.Get(c.Request.Context(), actor, id)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *RoleHandler) Create(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	var input service.RoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "invalid role payload")
		return
	}
	result, err := h.service.Create(c.Request.Context(), actor, input)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.Created(c, result)
}

func (h *RoleHandler) Update(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	var input service.RoleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "invalid role payload")
		return
	}
	result, err := h.service.Update(c.Request.Context(), actor, id, input)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *RoleHandler) SetStatus(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.Enabled == nil {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "enabled is required")
		return
	}
	result, err := h.service.SetStatus(c.Request.Context(), actor, id, *input.Enabled)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *RoleHandler) Delete(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.service.Delete(c.Request.Context(), actor, id)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *RoleHandler) ReplacePermissions(c *gin.Context) {
	actor, ok := managementActor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	var input struct {
		PermissionIDs []uint64 `json:"permissionIds" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "permissionIds is required")
		return
	}
	result, err := h.service.ReplacePermissions(c.Request.Context(), actor, id, input.PermissionIDs)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func managementActor(c *gin.Context) (service.AdminPrincipal, bool) {
	actor, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
	}
	return actor, ok
}

func pathID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "invalid resource id")
		return 0, false
	}
	return id, true
}

func writeManagementError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		response.Error(c, http.StatusNotFound, "NOT_FOUND", "resource not found")
	case errors.Is(err, service.ErrValidation):
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "request validation failed")
	case errors.Is(err, service.ErrConflict):
		response.Error(c, http.StatusConflict, "CONFLICT", "record already exists")
	case errors.Is(err, service.ErrForbidden):
		response.Error(c, http.StatusForbidden, "FORBIDDEN", "operation is not permitted")
	case errors.Is(err, service.ErrProtectedRecord):
		response.Error(c, http.StatusConflict, "PROTECTED_RECORD", "system record is protected")
	case errors.Is(err, service.ErrReferencedRecord), errors.Is(err, repository.ErrReferenced):
		response.Error(c, http.StatusConflict, "RECORD_REFERENCED", "record is still referenced")
	case errors.As(err, new(*service.ProjectionRebuildError)):
		response.Error(c, http.StatusServiceUnavailable, "AUTHORIZATION_REBUILD_PENDING", "change was saved but authorization projection must be rebuilt")
	default:
		response.Error(c, http.StatusInternalServerError, "MANAGEMENT_FAILED", "management operation failed")
	}
}
