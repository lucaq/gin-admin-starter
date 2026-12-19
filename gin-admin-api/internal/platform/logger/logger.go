package logger

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

func New(environment string) *slog.Logger {
	return NewWithWriter(environment, os.Stdout)
}

func NewWithWriter(environment string, writer io.Writer) *slog.Logger {
	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	if strings.EqualFold(environment, "development") || strings.EqualFold(environment, "test") {
		options.Level = slog.LevelDebug
		return slog.New(slog.NewTextHandler(writer, options))
	}
	return slog.New(slog.NewJSONHandler(writer, options))
}
