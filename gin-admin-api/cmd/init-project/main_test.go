package main

import (
	"testing"

	"gin-admin-api/internal/projectinit"
)

func TestRunHelp(t *testing.T) {
	if status := run([]string{"--help"}); status != 0 {
		t.Fatalf("run(--help) = %d", status)
	}
}

func TestRunInvalidArguments(t *testing.T) {
	if status := run(nil); status != 1 {
		t.Fatalf("run(nil) = %d", status)
	}
	if projectinit.Usage() == "" {
		t.Fatal("usage must not be empty")
	}
}
