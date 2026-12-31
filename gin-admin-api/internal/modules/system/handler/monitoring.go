package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/service"
	appmiddleware "gin-admin-api/internal/transport/http/middleware"
	"gin-admin-api/internal/transport/http/response"
)

type MonitoringHandler struct {
	service   *service.MonitoringService
	principal func(*gin.Context) (service.AdminPrincipal, bool)
}

func NewMonitoringHandler(monitoringService *service.MonitoringService) *MonitoringHandler {
	return &MonitoringHandler{service: monitoringService, principal: appmiddleware.AdminPrincipal}
}

func (h *MonitoringHandler) OnlineSessions(c *gin.Context) {
	principal, ok := h.principal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	page, pageSize := pageRequest(c)
	items, total, page, pageSize, err := h.service.OnlineSessions(
		c.Request.Context(), principal.User, c.Query("keyword"), page, pageSize, principal.SessionID,
	)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "ONLINE_SESSIONS_FAILED", "failed to load online sessions")
		return
	}
	response.OK(c, response.Page[service.OnlineSessionRecord]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (h *MonitoringHandler) ForceLogout(c *gin.Context) {
	principal, ok := h.principal(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	if err := h.service.ForceLogout(c.Request.Context(), principal.User, strings.TrimSpace(c.Param("id"))); err != nil {
		if writeMutationError(c, err) {
			return
		}
		if errors.Is(err, service.ErrCleanupPending) {
			slog.Warn("session cache cleanup pending", "request_id", response.RequestID(c))
			c.Header("X-Session-Cleanup", "pending")
			response.NoContent(c)
			return
		}
		if errors.Is(err, service.ErrOnlineSessionNotFound) {
			response.Error(c, http.StatusNotFound, "ONLINE_SESSION_NOT_FOUND", "online session not found")
			return
		}
		response.Error(c, http.StatusInternalServerError, "FORCE_LOGOUT_FAILED", "failed to force logout")
		return
	}
	response.NoContent(c)
}

func (h *MonitoringHandler) OperationLogs(c *gin.Context) {
	if _, ok := h.principal(c); !ok {
		response.Error(c, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	from, valid := optionalTimeQuery(c, "from")
	if !valid {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "from must be an RFC 3339 timestamp")
		return
	}
	to, valid := optionalTimeQuery(c, "to")
	if !valid {
		response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "to must be an RFC 3339 timestamp")
		return
	}
	page, pageSize := pageRequest(c)
	items, total, page, pageSize, err := h.service.OperationLogs(c.Request.Context(), service.OperationLogQuery{
		Keyword: c.Query("keyword"), Result: c.Query("result"), From: from, To: to, Page: page, PageSize: pageSize,
	})
	if err != nil {
		if errors.Is(err, service.ErrOperationLogFilter) {
			response.Error(c, http.StatusBadRequest, "VALIDATION_ERROR", "invalid operation log filter")
			return
		}
		response.Error(c, http.StatusInternalServerError, "OPERATION_LOGS_FAILED", "failed to load operation logs")
		return
	}
	response.OK(c, response.Page[service.OperationLogRecord]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func optionalTimeQuery(c *gin.Context, name string) (*time.Time, bool) {
	value := strings.TrimSpace(c.Query(name))
	if value == "" {
		return nil, true
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, false
	}
	return &parsed, true
}
