package service

import (
	"context"
	"encoding/json"
	"errors"

	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
)

type AuditService struct {
	repository *repository.Repository
}

var ErrAuditRecordInvalid = errors.New("audit record is invalid")

type AuditRecord struct {
	RequestID    string
	OperatorID   *uint64
	OperatorName string
	Action       string
	ResourceType string
	ResourceID   string
	Method       string
	Route        string
	IPAddress    string
	Succeeded    bool
	Before       any
	After        any
	Reason       string
}

func NewAuditService(repo *repository.Repository) *AuditService {
	return &AuditService{repository: repo}
}

func (s *AuditService) Record(ctx context.Context, record AuditRecord) error {
	if record.RequestID == "" || record.Action == "" || record.Method == "" || record.Route == "" {
		return ErrAuditRecordInvalid
	}
	result := "FAILED"
	if record.Succeeded {
		result = "SUCCESS"
	}
	return s.repository.CreateOperationLog(ctx, &model.OperationLog{
		RequestID: record.RequestID, OperatorID: record.OperatorID, OperatorName: record.OperatorName,
		Action: record.Action, ResourceType: record.ResourceType, ResourceID: record.ResourceID,
		Method: record.Method, Route: record.Route, IPAddress: record.IPAddress, Result: result,
		BeforeJSON: safeJSON(record.Before), AfterJSON: safeJSON(record.After), Reason: record.Reason,
	})
}

func safeJSON(value any) model.JSONDocument {
	if value == nil {
		return nil
	}
	bytes, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return model.JSONDocument(bytes)
}
