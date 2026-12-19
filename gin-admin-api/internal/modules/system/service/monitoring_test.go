package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

type monitoringRepositoryStub struct {
	onlineRows       []repository.OnlineSessionRow
	onlineTotal      int64
	onlineFilter     repository.OnlineSessionFilter
	revokeError      error
	revokedSessionID string
	logs             []model.OperationLog
	logsTotal        int64
	logFilter        repository.OperationLogFilter
}

func (*monitoringRepositoryStub) RoleDataScopesByUserID(context.Context, uint64) ([]repository.RoleDataScope, error) {
	return []repository.RoleDataScope{{Type: model.DataScopeAll}}, nil
}

func (*monitoringRepositoryStub) DepartmentDescendantIDs(context.Context, uint64) ([]uint64, error) {
	return nil, nil
}

func (s *monitoringRepositoryStub) ListOnlineSessions(_ context.Context, filter repository.OnlineSessionFilter) ([]repository.OnlineSessionRow, int64, error) {
	s.onlineFilter = filter
	return s.onlineRows, s.onlineTotal, nil
}

func (s *monitoringRepositoryStub) RevokeOnlineSession(_ context.Context, sessionID string) error {
	s.revokedSessionID = sessionID
	return s.revokeError
}

func (s *monitoringRepositoryStub) ListFilteredOperationLogs(_ context.Context, filter repository.OperationLogFilter) ([]model.OperationLog, int64, error) {
	s.logFilter = filter
	return s.logs, s.logsTotal, nil
}

func TestOnlineSessionsMapsCurrentSessionAndPagination(t *testing.T) {
	now := time.Now().UTC()
	repo := &monitoringRepositoryStub{
		onlineTotal: 21,
		onlineRows: []repository.OnlineSessionRow{{
			Session: model.Session{
				ID: "session-current", UserID: 7, IPAddress: "192.0.2.7", Device: "MacBook",
				UserAgent: "Browser", CreatedAt: now.Add(-time.Hour), LastSeenAt: now, ExpiresAt: now.Add(time.Hour),
			},
			Username: "operator", Nickname: "运营专员", DepartmentName: "运营中心", DepartmentCode: "ops",
		}},
	}
	items, total, page, pageSize, err := NewMonitoringService(repo).OnlineSessions(
		context.Background(), model.User{ID: 7, IsSuperAdmin: true}, " operator ", 2, 10, "session-current",
	)
	if err != nil {
		t.Fatalf("OnlineSessions() error = %v", err)
	}
	if total != 21 || page != 2 || pageSize != 10 || repo.onlineFilter.Offset != 10 || repo.onlineFilter.Keyword != "operator" {
		t.Fatalf("pagination/filter = total %d page %d size %d filter %+v", total, page, pageSize, repo.onlineFilter)
	}
	if len(items) != 1 || !items[0].CurrentSession || items[0].Username != "operator" || items[0].IPAddress != "192.0.2.7" || items[0].Department != "运营中心" || items[0].DepartmentCode != "ops" {
		t.Fatalf("items = %+v", items)
	}
}

func TestForceLogoutTranslatesMissingSession(t *testing.T) {
	repo := &monitoringRepositoryStub{revokeError: repository.ErrNotFound}
	err := NewMonitoringService(repo).ForceLogout(context.Background(), model.User{ID: 1, IsSuperAdmin: true}, "missing")
	if !errors.Is(err, ErrOnlineSessionNotFound) {
		t.Fatalf("ForceLogout() error = %v", err)
	}
	if repo.revokedSessionID != "missing" {
		t.Fatalf("revoked session = %q", repo.revokedSessionID)
	}
}

func TestOperationLogsValidateAndMapReadOnlyRecords(t *testing.T) {
	now := time.Now().UTC()
	repo := &monitoringRepositoryStub{
		logsTotal: 1,
		logs: []model.OperationLog{{
			ID: 9, RequestID: "request-9", OperatorName: "admin", Action: "user:update",
			Method: "PUT", Route: "/api/admin/v1/users/:id", Result: "SUCCESS",
			BeforeJSON: model.JSONDocument(`{"nickname":"旧名称"}`), AfterJSON: model.JSONDocument(`{"nickname":"新名称"}`),
			CreatedAt: now,
		}},
	}
	items, total, page, pageSize, err := NewMonitoringService(repo).OperationLogs(context.Background(), OperationLogQuery{
		Keyword: " admin ", Result: "success", Page: 0, PageSize: 500,
	})
	if err != nil {
		t.Fatalf("OperationLogs() error = %v", err)
	}
	if total != 1 || page != 1 || pageSize != 100 || repo.logFilter.Result != "SUCCESS" || repo.logFilter.Keyword != "admin" {
		t.Fatalf("pagination/filter = total %d page %d size %d filter %+v", total, page, pageSize, repo.logFilter)
	}
	if len(items) != 1 || string(items[0].Before) != `{"nickname":"旧名称"}` || items[0].RequestID != "request-9" {
		t.Fatalf("items = %+v", items)
	}

	from, to := now, now.Add(-time.Minute)
	_, _, _, _, err = NewMonitoringService(repo).OperationLogs(context.Background(), OperationLogQuery{From: &from, To: &to})
	if !errors.Is(err, ErrOperationLogFilter) {
		t.Fatalf("reversed time error = %v", err)
	}
	_, _, _, _, err = NewMonitoringService(repo).OperationLogs(context.Background(), OperationLogQuery{Result: "UNKNOWN"})
	if !errors.Is(err, ErrOperationLogFilter) {
		t.Fatalf("result error = %v", err)
	}
}
