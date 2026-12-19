package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/service"
	appmiddleware "gin-admin-api/internal/transport/http/middleware"
	"gin-admin-api/internal/transport/http/response"
)

type PermissionHandler struct {
	service *service.PermissionService
}

func NewPermissionHandler(permissionService *service.PermissionService) *PermissionHandler {
	return &PermissionHandler{service: permissionService}
}

func (h *PermissionHandler) List(c *gin.Context) {
	actor, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	includeDisabled := strings.EqualFold(c.Query("includeDisabled"), "true")
	items, err := h.service.ListForActor(c.Request.Context(), actor, includeDisabled)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, items)
}

func (h *PermissionHandler) Tree(c *gin.Context) {
	actor, ok := appmiddleware.AdminPrincipal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	includeDisabled := strings.EqualFold(c.Query("includeDisabled"), "true")
	items, err := h.service.TreeForActor(c.Request.Context(), actor, includeDisabled)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, items)
}

func (h *PermissionHandler) Create(c *gin.Context) {
	var input permissionNodeRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "invalid permission node payload")
		return
	}
	result, err := h.service.Create(c.Request.Context(), input.serviceInput())
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.Created(c, result)
}

func (h *PermissionHandler) Update(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	var input permissionNodeRequest
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Error(c, http.StatusBadRequest, "INVALID_ARGUMENT", "invalid permission node payload")
		return
	}
	result, err := h.service.Update(c.Request.Context(), id, input.serviceInput())
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *PermissionHandler) SetStatus(c *gin.Context) {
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
	result, err := h.service.SetStatus(c.Request.Context(), id, *input.Enabled)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

func (h *PermissionHandler) Delete(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	result, err := h.service.Delete(c.Request.Context(), id)
	if err != nil {
		writeManagementError(c, err)
		return
	}
	response.OK(c, result)
}

type permissionNodeRequest struct {
	ParentID   uint64 `json:"parentId"`
	Type       string `json:"type" binding:"required"`
	Title      string `json:"title" binding:"required"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Component  string `json:"component"`
	Redirect   string `json:"redirect"`
	Icon       string `json:"icon"`
	Permission string `json:"permission"`
	Sort       int    `json:"sort"`
	Hidden     bool   `json:"hidden"`
	Cache      bool   `json:"cache"`
	Enabled    *bool  `json:"enabled"`
}

func (input permissionNodeRequest) serviceInput() service.PermissionNodeInput {
	return service.PermissionNodeInput{
		ParentID: input.ParentID, Type: model.PermissionType(strings.ToUpper(input.Type)), Title: input.Title,
		Name: input.Name, Path: input.Path, Component: input.Component, Redirect: input.Redirect,
		Icon: input.Icon, Permission: input.Permission, Sort: input.Sort, Hidden: input.Hidden,
		Cache: input.Cache, Enabled: input.Enabled,
	}
}
