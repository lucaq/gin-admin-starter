package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

var (
	ErrOnlineSessionNotFound = errors.New("online session not found")
	ErrOperationLogFilter    = errors.New("operation log filter is invalid")
)

type MonitoringRepository interface {
	dataScopeRepository
	ListOnlineSessions(context.Context, repository.OnlineSessionFilter) ([]repository.OnlineSessionRow, int64, error)
	RevokeOnlineSession(context.Context, string) error
	ListFilteredOperationLogs(context.Context, repository.OperationLogFilter) ([]model.OperationLog, int64, error)
}

type MonitoringService struct {
	repository MonitoringRepository
	sessions   SessionInvalidator
}

type SessionInvalidator interface {
	Delete(context.Context, string) error
}

func NewMonitoringService(repo MonitoringRepository, stores ...SessionInvalidator) *MonitoringService {
	var sessions SessionInvalidator
	if len(stores) > 0 {
		sessions = stores[0]
	}
	return &MonitoringService{repository: repo, sessions: sessions}
}

type OnlineSessionRecord struct {
	ID             string    `json:"id"`
	Key            string    `json:"key"`
	UserID         uint64    `json:"userId"`
	Username       string    `json:"username"`
	Nickname       string    `json:"nickname"`
	Department     string    `json:"department"`
	DepartmentCode string    `json:"department_code"`
	IPAddress      string    `json:"ipAddress"`
	IP             string    `json:"ip"`
	Address        string    `json:"address"`
	Browser        string    `json:"browser"`
	Device         string    `json:"device"`
	UserAgent      string    `json:"userAgent"`
	LoginAt        time.Time `json:"loginAt"`
	LastActiveAt   time.Time `json:"lastActiveAt"`
	ExpiresAt      time.Time `json:"expiresAt"`
	CurrentSession bool      `json:"currentSession"`
}

type OperationLogRecord struct {
	ID           uint64          `json:"id"`
	RequestID    string          `json:"requestId"`
	OperatorID   *uint64         `json:"operatorId,omitempty"`
	OperatorName string          `json:"operatorName"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resourceType"`
	ResourceID   string          `json:"resourceId"`
	Method       string          `json:"method"`
	Route        string          `json:"route"`
	IPAddress    string          `json:"ipAddress"`
	Result       string          `json:"result"`
	Before       json.RawMessage `json:"before,omitempty"`
	After        json.RawMessage `json:"after,omitempty"`
	Reason       string          `json:"reason"`
	CreatedAt    time.Time       `json:"createdAt"`
}

type OperationLogQuery struct {
	Keyword  string
	Result   string
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

func (s *MonitoringService) OnlineSessions(ctx context.Context, actor model.User, keyword string, page, pageSize int, currentSessionID string) ([]OnlineSessionRecord, int64, int, int, error) {
	page, pageSize = normalizePage(page, pageSize)
	constraint, err := aggregateUserDataScope(ctx, s.repository, actor)
	if err != nil {
		return nil, 0, page, pageSize, err
	}
	rows, total, err := s.repository.ListOnlineSessions(ctx, repository.OnlineSessionFilter{
		Keyword: strings.TrimSpace(keyword), DataScope: &repository.UserDataScopeFilter{
			All: constraint.All, Self: constraint.Self, UserID: constraint.UserID, DepartmentIDs: constraint.DepartmentIDs,
		}, Offset: (page - 1) * pageSize, Limit: pageSize,
	})
	if err != nil {
		return nil, 0, page, pageSize, err
	}
	items := make([]OnlineSessionRecord, 0, len(rows))
	for _, row := range rows {
		items = append(items, OnlineSessionRecord{
			ID: row.Session.ID, Key: row.Session.ID, UserID: row.Session.UserID, Username: row.Username, Nickname: row.Nickname,
			Department: row.DepartmentName, DepartmentCode: row.DepartmentCode, IPAddress: row.Session.IPAddress, Device: row.Session.Device,
			IP: row.Session.IPAddress, Address: "", Browser: row.Session.UserAgent,
			UserAgent: row.Session.UserAgent, LoginAt: row.Session.CreatedAt, LastActiveAt: row.Session.LastSeenAt,
			ExpiresAt: row.Session.ExpiresAt, CurrentSession: row.Session.ID == currentSessionID,
		})
	}
	return items, total, page, pageSize, nil
}

var ErrCleanupPending = errors.New("session revoked, cache cleanup pending")

func (s *MonitoringService) ForceLogout(ctx context.Context, actor model.User, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return ErrOnlineSessionNotFound
	}
	if !actor.IsSuperAdmin {
		constraint, err := aggregateUserDataScope(ctx, s.repository, actor)
		if err != nil {
			return err
		}
		rows, _, err := s.repository.ListOnlineSessions(ctx, repository.OnlineSessionFilter{
			SessionID: sessionID,
			DataScope: &repository.UserDataScopeFilter{
				All: constraint.All, Self: constraint.Self, UserID: constraint.UserID, DepartmentIDs: constraint.DepartmentIDs,
			}, Offset: 0, Limit: 1,
		})
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return ErrOnlineSessionNotFound
		}
	}
	if err := s.repository.RevokeOnlineSession(ctx, sessionID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrOnlineSessionNotFound
		}
		return err
	}
	if s.sessions != nil {
		if err := s.sessions.Delete(ctx, sessionID); err != nil {
			return ErrCleanupPending
		}
	}
	return nil
}

func (s *MonitoringService) OperationLogs(ctx context.Context, query OperationLogQuery) ([]OperationLogRecord, int64, int, int, error) {
	query.Result = strings.ToUpper(strings.TrimSpace(query.Result))
	if query.Result != "" && query.Result != "SUCCESS" && query.Result != "FAILED" {
		return nil, 0, query.Page, query.PageSize, ErrOperationLogFilter
	}
	if query.From != nil && query.To != nil && query.From.After(*query.To) {
		return nil, 0, query.Page, query.PageSize, ErrOperationLogFilter
	}
	page, pageSize := normalizePage(query.Page, query.PageSize)
	logs, total, err := s.repository.ListFilteredOperationLogs(ctx, repository.OperationLogFilter{
		Keyword: strings.TrimSpace(query.Keyword), Result: query.Result, From: query.From, To: query.To,
		Offset: (page - 1) * pageSize, Limit: pageSize,
	})
	if err != nil {
		return nil, 0, page, pageSize, err
	}
	items := make([]OperationLogRecord, 0, len(logs))
	for _, log := range logs {
		items = append(items, OperationLogRecord{
			ID: log.ID, RequestID: log.RequestID, OperatorID: log.OperatorID, OperatorName: log.OperatorName,
			Action: log.Action, ResourceType: log.ResourceType, ResourceID: log.ResourceID, Method: log.Method,
			Route: log.Route, IPAddress: log.IPAddress, Result: log.Result, Before: rawJSON(log.BeforeJSON),
			After: rawJSON(log.AfterJSON), Reason: log.Reason, CreatedAt: log.CreatedAt,
		})
	}
	return items, total, page, pageSize, nil
}

func normalizePage(page, pageSize int) (int, int) {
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

func rawJSON(document model.JSONDocument) json.RawMessage {
	if len(document) == 0 || !json.Valid(document) {
		return nil
	}
	return json.RawMessage(document)
}
