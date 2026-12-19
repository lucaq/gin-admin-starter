package handler

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
)

type monitoringHandlerRepository struct {
	onlineRows  []repository.OnlineSessionRow
	revokeError error
	logs        []model.OperationLog
}

func (*monitoringHandlerRepository) RoleDataScopesByUserID(context.Context, uint64) ([]repository.RoleDataScope, error) {
	return []repository.RoleDataScope{{Type: model.DataScopeAll}}, nil
}
func (*monitoringHandlerRepository) DepartmentDescendantIDs(context.Context, uint64) ([]uint64, error) {
	return nil, nil
}

func (r *monitoringHandlerRepository) ListOnlineSessions(context.Context, repository.OnlineSessionFilter) ([]repository.OnlineSessionRow, int64, error) {
	return r.onlineRows, int64(len(r.onlineRows)), nil
}
func (r *monitoringHandlerRepository) RevokeOnlineSession(context.Context, string) error {
	return r.revokeError
}
func (r *monitoringHandlerRepository) ListFilteredOperationLogs(context.Context, repository.OperationLogFilter) ([]model.OperationLog, int64, error) {
	return r.logs, int64(len(r.logs)), nil
}

func authenticatedMonitoringHandler(repo *monitoringHandlerRepository) *MonitoringHandler {
	handler := NewMonitoringHandler(service.NewMonitoringService(repo))
	handler.principal = func(*gin.Context) (service.AdminPrincipal, bool) {
		return service.AdminPrincipal{User: model.User{ID: 1, Username: "admin", IsSuperAdmin: true}, SessionID: "current-session"}, true
	}
	return handler
}

func TestOnlineSessionsResponseUsesCamelCaseAndMarksCurrent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	handler := authenticatedMonitoringHandler(&monitoringHandlerRepository{onlineRows: []repository.OnlineSessionRow{{
		Session:  model.Session{ID: "current-session", UserID: 1, IPAddress: "192.0.2.1", CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)},
		Username: "admin", Nickname: "管理员", DepartmentName: "示例组织", DepartmentCode: "example-org",
	}}})
	router := gin.New()
	router.GET("/online", handler.OnlineSessions)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/online", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	for _, fragment := range []string{`"ipAddress":"192.0.2.1"`, `"department":"示例组织"`, `"department_code":"example-org"`, `"currentSession":true`, `"page_size":20`} {
		if !strings.Contains(recorder.Body.String(), fragment) {
			t.Errorf("body = %s, want %s", recorder.Body.String(), fragment)
		}
	}
}

func TestForceLogoutMissingSessionIsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := authenticatedMonitoringHandler(&monitoringHandlerRepository{revokeError: repository.ErrNotFound})
	router := gin.New()
	router.DELETE("/online/:id", handler.ForceLogout)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/online/missing", nil))

	if recorder.Code != http.StatusNotFound || !strings.Contains(recorder.Body.String(), `"code":"ONLINE_SESSION_NOT_FOUND"`) {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestOperationLogsRejectInvalidTimestampAndHaveNoClearEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := authenticatedMonitoringHandler(&monitoringHandlerRepository{})
	router := gin.New()
	router.GET("/operation-logs", handler.OperationLogs)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/operation-logs?from=not-a-time", bytes.NewBuffer(nil)))

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), `"code":"VALIDATION_ERROR"`) {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	clearRecorder := httptest.NewRecorder()
	router.ServeHTTP(clearRecorder, httptest.NewRequest(http.MethodDelete, "/operation-logs", nil))
	if clearRecorder.Code != http.StatusNotFound {
		t.Fatalf("DELETE operation logs status = %d", clearRecorder.Code)
	}
}
