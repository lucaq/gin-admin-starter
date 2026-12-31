package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/transport/http/response"
)

type DictionaryHandler struct {
	service *service.DictionaryService
}

func NewDictionaryHandler(dictionaryService *service.DictionaryService) *DictionaryHandler {
	return &DictionaryHandler{service: dictionaryService}
}

type dictionaryTypeRequest struct {
	Code        string `json:"code" binding:"required,max=64"`
	Name        string `json:"name" binding:"required,max=100"`
	Enabled     *bool  `json:"enabled" binding:"required"`
	Description string `json:"description" binding:"max=500"`
}

type dictionaryItemRequest struct {
	Label       string `json:"label" binding:"required,max=100"`
	Value       string `json:"value" binding:"required,max=100"`
	Sort        int    `json:"sort" binding:"min=0,max=999999"`
	Color       string `json:"color" binding:"omitempty,hexcolor"`
	Default     bool   `json:"default"`
	Enabled     *bool  `json:"enabled" binding:"required"`
	Description string `json:"description" binding:"max=500"`
}

func (h *DictionaryHandler) Types(c *gin.Context) {
	enabled, ok := optionalBoolQuery(c, "enabled")
	if !ok {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "enabled must be true or false")
		return
	}
	items, err := h.service.Types(c.Request.Context(), c.Query("keyword"), enabled)
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.OK(c, items)
}

func (h *DictionaryHandler) CreateType(c *gin.Context) {
	var request dictionaryTypeRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid dictionary type")
		return
	}
	item, err := h.service.CreateType(c.Request.Context(), service.DictionaryTypeInput{
		Code: request.Code, Name: request.Name, Enabled: *request.Enabled, Description: request.Description,
	})
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.Created(c, item)
}

func (h *DictionaryHandler) UpdateType(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var request dictionaryTypeRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid dictionary type")
		return
	}
	item, err := h.service.UpdateType(c.Request.Context(), id, service.DictionaryTypeInput{
		Code: request.Code, Name: request.Name, Enabled: *request.Enabled, Description: request.Description,
	})
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *DictionaryHandler) DeleteType(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteType(c.Request.Context(), id); err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.NoContent(c)
}

func (h *DictionaryHandler) Items(c *gin.Context) {
	typeID, ok := resourceID(c)
	if !ok {
		return
	}
	includeDisabled := c.Query("includeDisabled") == "true"
	items, err := h.service.Items(c.Request.Context(), typeID, includeDisabled)
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.OK(c, items)
}

func (h *DictionaryHandler) ActiveItems(c *gin.Context) {
	items, err := h.service.ActiveItems(c.Request.Context(), c.Param("code"))
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.OK(c, items)
}

func (h *DictionaryHandler) CreateItem(c *gin.Context) {
	typeID, ok := resourceID(c)
	if !ok {
		return
	}
	var request dictionaryItemRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid dictionary item")
		return
	}
	item, err := h.service.CreateItem(c.Request.Context(), typeID, dictionaryItemInput(request))
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.Created(c, item)
}

func (h *DictionaryHandler) UpdateItem(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	var request dictionaryItemRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid dictionary item")
		return
	}
	item, err := h.service.UpdateItem(c.Request.Context(), id, dictionaryItemInput(request))
	if err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.OK(c, item)
}

func (h *DictionaryHandler) DeleteItem(c *gin.Context) {
	id, ok := resourceID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteItem(c.Request.Context(), id); err != nil {
		writeDictionaryError(c, err)
		return
	}
	response.NoContent(c)
}

func dictionaryItemInput(request dictionaryItemRequest) service.DictionaryItemInput {
	return service.DictionaryItemInput{
		Label: request.Label, Value: request.Value, Sort: request.Sort, Color: request.Color,
		Default: request.Default, Enabled: *request.Enabled, Description: request.Description,
	}
}

func writeDictionaryError(c *gin.Context, err error) {
	if writeMutationError(c, err) {
		return
	}
	switch {
	case errors.Is(err, service.ErrDictionaryValidation):
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid dictionary input")
	case errors.Is(err, service.ErrDictionaryNotFound):
		response.Error(c, http.StatusNotFound, "DICTIONARY_NOT_FOUND", "dictionary not found")
	case errors.Is(err, service.ErrDictionaryItemNotFound):
		response.Error(c, http.StatusNotFound, "DICTIONARY_ITEM_NOT_FOUND", "dictionary item not found")
	case errors.Is(err, service.ErrDictionaryConflict):
		response.Error(c, http.StatusConflict, "DICTIONARY_CONFLICT", "dictionary code or value already exists")
	case errors.Is(err, service.ErrDictionaryReferenced):
		response.Error(c, http.StatusConflict, "DICTIONARY_IN_USE", "delete dictionary items first")
	case errors.Is(err, service.ErrDictionaryCodeImmutable):
		response.Error(c, http.StatusConflict, "DICTIONARY_CODE_IMMUTABLE", "dictionary code cannot be changed")
	case errors.Is(err, service.ErrSystemDictionaryProtected):
		response.Error(c, http.StatusConflict, "SYSTEM_DICTIONARY_PROTECTED", "system dictionary or required item is protected")
	default:
		response.Error(c, http.StatusInternalServerError, "DICTIONARY_OPERATION_FAILED", "dictionary operation failed")
	}
}
