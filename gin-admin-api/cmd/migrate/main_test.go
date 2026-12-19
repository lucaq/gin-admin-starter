package main

import "testing"

func TestDestructiveMigrationForbidden(t *testing.T) {
	tests := []struct {
		environment string
		command     string
		forbidden   bool
	}{
		{environment: "production", command: "reset", forbidden: true},
		{environment: " Production ", command: "down", forbidden: true},
		{environment: "PRODUCTION", command: "redo", forbidden: true},
		{environment: "production", command: "up", forbidden: false},
		{environment: "production", command: "status", forbidden: false},
		{environment: "development", command: "reset", forbidden: false},
	}
	for _, test := range tests {
		if got := destructiveMigrationForbidden(test.environment, test.command); got != test.forbidden {
			t.Fatalf("destructiveMigrationForbidden(%q, %q) = %v, want %v", test.environment, test.command, got, test.forbidden)
		}
	}
}
