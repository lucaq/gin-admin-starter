package config

import (
	"testing"
	"time"
)

func TestWorkerConfig(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("ADMIN_JWT_SECRET", "")
	t.Setenv("MEMBER_JWT_SECRET", "")
	t.Setenv("JOBS_ENABLED", "false")
	if _, err := LoadWorker(); err == nil {
		t.Fatal("disabled worker started")
	}
	t.Setenv("JOBS_ENABLED", "true")
	c, err := LoadWorker()
	if err != nil || c.Scheduler || c.Examples || c.Concurrency != 2 || c.Lease != 30*time.Second {
		t.Fatal("invalid defaults", err)
	}
	if _, err = Load(); err == nil {
		t.Fatal("API accepted missing JWT configuration")
	}
	for key, val := range map[string]string{"JOBS_ENABLED": "invalid", "SCHEDULER_TIMEZONE": "wrong", "SCHEDULER_LEASE_TTL": "4s", "WORKER_CONCURRENCY": "-1", "SCHEDULER_RENEW_INTERVAL": "3s", "WORKER_TASK_TIMEOUT": "0s", "WORKER_CAPABILITIES": "a,a"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, val)
			if _, err := LoadWorker(); err == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
}
