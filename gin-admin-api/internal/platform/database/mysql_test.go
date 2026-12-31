package database

import (
	"bytes"
	"context"
	"errors"
	"gorm.io/gorm/logger"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestRedactDriverDiagnostics(t *testing.T) {
	var buf bytes.Buffer
	l := dbLogger{slog.New(slog.NewTextHandler(&buf, nil)), logger.Warn}
	ctx := context.Background()
	err := errors.New("Duplicate entry 'sensitive-marker'")
	l.Error(ctx, "failed %v", err)
	l.Trace(ctx, time.Now(), func() (string, int64) { t.Fatal("must not format SQL"); return "", 0 }, err)
	if buf.Len() == 0 || strings.Contains(buf.String(), "sensitive-marker") {
		t.Fatal("expected only sanitized diagnostics")
	}
}
