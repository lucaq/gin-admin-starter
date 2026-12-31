package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/transport/http/response"
)

type OrganizationHandler struct {
	service *service.OrganizationService
}

func NewOrganizationHandler(organizationService *service.OrganizationService) *OrganizationHandler {
	return &OrganizationHandler{service: organizationService}
}

type departmentRequest struct {
	ParentID uint64 `json:"parentId"`
	Code     string `json:"code" binding:"omitempty,max=64"`
	Name     string `json:"name" binding:"required,max=100"`
	Sort     int    `json:"sort" binding:"min=0,max=999999"`
	Enabled  *bool  `json:"enabled" binding:"required"`
}

type statusRequest struct {
	Enabled *bool `json:"enabled" binding:"required"`
}

type jobRequest struct {
	Code        string `json:"code" binding:"required,max=64"`
	Name        string `json:"name" binding:"required,max=100"`
	Sort        int    `json:"sort" binding:"min=0,max=999999"`
	Enabled     *bool  `json:"enabled" binding:"required"`
	Description string `json:"description" binding:"max=500"`
}

type jobUpdateRequest struct {
	Code        *string `json:"code" binding:"omitempty,max=64"`
	Name        string  `json:"name" binding:"required,max=100"`
	Sort        int     `json:"sort" binding:"min=0,max=999999"`
	Enabled     *bool   `json:"enabled" binding:"required"`
	Description string  `json:"description" binding:"max=500"`
}

func (h *OrganizationHandler) Departments(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	enabled, ok := optionalBoolQuery(c, "enabled")
	if !ok {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "enabled must be true or false")
		return
	}
	items, err := h.service.Departments(c.Request.Context(), actor, c.Query("keyword"), enabled)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "DEPARTMENT_LIST_FAILED", "failed to load departments")
		return
	}
	response.OK(c, items)
}

func (h *OrganizationHandler) CreateDepartment(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	var request departmentRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid department")
		return
	}
	item, err := h.service.CreateDepartment(c.Request.Context(), actor, service.DepartmentInput{
		ParentID: request.ParentID, Code: request.Code, Name: request.Name, Sort: request.Sort, Enabled: *request.Enabled,
	})
	if err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.Created(c, item)
}

func (h *OrganizationHandler) UpdateDepartment(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var request departmentRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid department")
		return
	}
	item, err := h.service.UpdateDepartment(c.Request.Context(), actor, id, service.DepartmentInput{
		ParentID: request.ParentID, Code: request.Code, Name: request.Name, Sort: request.Sort, Enabled: *request.Enabled,
	})
	if err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *OrganizationHandler) SetDepartmentStatus(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var request statusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "enabled is required")
		return
	}
	if err := h.service.SetDepartmentStatus(c.Request.Context(), actor, id, *request.Enabled); err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *OrganizationHandler) DeleteDepartment(c *gin.Context) {
	actor, ok := userPrincipal(c)
	if !ok {
		return
	}
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteDepartment(c.Request.Context(), actor, id); err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *OrganizationHandler) Jobs(c *gin.Context) {
	enabled, ok := optionalBoolQuery(c, "enabled")
	if !ok {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "enabled must be true or false")
		return
	}
	page, pageSize := pageRequest(c)
	result, err := h.service.Jobs(c.Request.Context(), c.Query("keyword"), enabled, page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "JOB_LIST_FAILED", "failed to load jobs")
		return
	}
	response.OK(c, result)
}

func (h *OrganizationHandler) CreateJob(c *gin.Context) {
	var request jobRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid job")
		return
	}
	item, err := h.service.CreateJob(c.Request.Context(), service.JobInput{
		Code: request.Code, Name: request.Name, Sort: request.Sort, Enabled: *request.Enabled, Description: request.Description,
	})
	if err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.Created(c, item)
}

func (h *OrganizationHandler) UpdateJob(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var request jobUpdateRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid job")
		return
	}
	item, err := h.service.UpdateJob(c.Request.Context(), id, service.JobUpdateInput{
		Code: request.Code, Name: request.Name, Sort: request.Sort, Enabled: *request.Enabled, Description: request.Description,
	})
	if err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *OrganizationHandler) SetJobStatus(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var request statusRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "enabled is required")
		return
	}
	if err := h.service.SetJobStatus(c.Request.Context(), id, *request.Enabled); err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *OrganizationHandler) DeleteJob(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteJob(c.Request.Context(), id); err != nil {
		writeOrganizationError(c, err)
		return
	}
	response.NoContent(c)
}

func resourceID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid resource id")
		return 0, false
	}
	return id, true
}

func optionalBoolQuery(c *gin.Context, name string) (*bool, bool) {
	value := strings.TrimSpace(c.Query(name))
	if value == "" {
		return nil, true
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil, false
	}
	return &parsed, true
}

func writeOrganizationError(c *gin.Context, err error) {
	if writeMutationError(c, err) {
		return
	}
	switch {
	case errors.Is(err, service.ErrOrganizationValidation):
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, service.ErrForbidden):
		response.Error(c, http.StatusForbidden, "DATA_SCOPE_FORBIDDEN", "department is outside the current user's data scope")
	case errors.Is(err, service.ErrDepartmentNotFound):
		response.Error(c, http.StatusNotFound, "DEPARTMENT_NOT_FOUND", "department not found")
	case errors.Is(err, service.ErrDepartmentParentNotFound):
		response.Error(c, http.StatusBadRequest, "DEPARTMENT_PARENT_NOT_FOUND", "parent department not found")
	case errors.Is(err, service.ErrDepartmentConflict):
		response.Error(c, http.StatusConflict, "DEPARTMENT_CODE_EXISTS", "department code already exists")
	case errors.Is(err, service.ErrDepartmentCycle):
		response.Error(c, http.StatusConflict, "DEPARTMENT_CYCLE", "department parent would create a cycle")
	case errors.Is(err, service.ErrDepartmentRootProtected):
		response.Error(c, http.StatusConflict, "DEPARTMENT_ROOT_PROTECTED", "root department is protected")
	case errors.Is(err, service.ErrDepartmentHasChildren):
		response.Error(c, http.StatusConflict, "DEPARTMENT_HAS_CHILDREN", "delete child departments first")
	case errors.Is(err, service.ErrDepartmentInUse):
		response.Error(c, http.StatusConflict, "DEPARTMENT_IN_USE", "department is referenced by users or roles")
	case errors.Is(err, service.ErrJobNotFound):
		response.Error(c, http.StatusNotFound, "JOB_NOT_FOUND", "job not found")
	case errors.Is(err, service.ErrJobConflict):
		response.Error(c, http.StatusConflict, "JOB_CODE_EXISTS", "job code already exists")
	case errors.Is(err, service.ErrJobCodeImmutable):
		response.Error(c, http.StatusConflict, "JOB_CODE_IMMUTABLE", "job code cannot be changed")
	case errors.Is(err, service.ErrJobInUse):
		response.Error(c, http.StatusConflict, "JOB_IN_USE", "job is referenced by users")
	default:
		response.Error(c, http.StatusInternalServerError, "ORGANIZATION_OPERATION_FAILED", "organization operation failed")
	}
}
