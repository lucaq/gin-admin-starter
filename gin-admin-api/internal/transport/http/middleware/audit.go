package middleware

import (
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/transport/http/response"
)

func Audit(auditService *service.AuditService, action, resourceType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, _ := AdminPrincipal(c)
		operatorID := principal.User.ID
		resourceID := c.Param("id")
		if resourceID == "" && resourceType == "account" {
			resourceID = strconv.FormatUint(operatorID, 10)
		}
		change := &repository.Mutation{SessionID: principal.SessionID, AuthVersion: principal.User.AuthVersion, Log: model.OperationLog{
			RequestID: response.RequestID(c), OperatorID: &operatorID, OperatorName: principal.User.Username, Action: action, ResourceType: resourceType, ResourceID: resourceID, Method: c.Request.Method, Route: c.FullPath(), IPAddress: c.ClientIP()}}
		c.Request = c.Request.WithContext(repository.WithMutation(c.Request.Context(), change))
		c.Next()
		if change.Unknown() {
			slog.Warn("verify mutation outcome", "request_id", response.RequestID(c), "action", action)
			return
		}
		if change.Committed() || auditService == nil {
			return
		}
		if err := auditService.Record(c.Request.Context(), service.AuditRecord{
			RequestID: response.RequestID(c), OperatorID: &operatorID, OperatorName: principal.User.Username,
			Action: action, ResourceType: resourceType, ResourceID: resourceID,
			Method: c.Request.Method, Route: c.FullPath(), IPAddress: c.ClientIP(),
			Succeeded: c.Writer.Status() >= 200 && c.Writer.Status() < 300,
			Reason:    strconv.Itoa(c.Writer.Status()),
		}); err != nil {
			slog.Default().ErrorContext(c.Request.Context(), "failed to persist operation audit",
				"request_id", response.RequestID(c), "action", action, "route", c.FullPath())
		}
	}
}
