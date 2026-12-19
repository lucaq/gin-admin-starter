package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestSafeJSON(t *testing.T) {
	document := safeJSON(map[string]any{"field": "value"})
	if !strings.Contains(string(document), `"field":"value"`) {
		t.Fatalf("document = %s", document)
	}
	if safeJSON(make(chan int)) != nil {
		t.Fatal("unsupported value should not be recorded")
	}
}

func TestAuditRecordRequiresStableIdentity(t *testing.T) {
	service := &AuditService{}
	if err := service.Record(context.Background(), AuditRecord{}); !errors.Is(err, ErrAuditRecordInvalid) {
		t.Fatalf("Record() error = %v", err)
	}
}
