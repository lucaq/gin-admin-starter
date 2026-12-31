package config

import (
	"errors"
	"fmt"
	"strconv"
	"time"
	_ "time/tzdata"
)

type WorkerConfig struct {
	Environment                                     string
	Database                                        DatabaseConfig
	Redis                                           RedisConfig
	Concurrency                                     int
	Lease, Poll, Idle, Timeout, Heartbeat, Shutdown time.Duration
	Scheduler, Examples                             bool
	Capabilities                                    []string
	Location                                        *time.Location
	TTL, Renew                                      time.Duration
}

func flagValue(key string) (bool, error) {
	v, err := strconv.ParseBool(env(key, "false"))
	if err != nil {
		return false, fmt.Errorf("invalid boolean setting %s", key)
	}
	return v, nil
}

// LoadWorker validates only shared resource policies and worker settings.
// JWT realms and the HTTP listener are exclusive to API processes.
func LoadWorker() (WorkerConfig, error) {
	c := defaultsFromEnv()
	cfg := WorkerConfig{
		Environment: c.App.Environment, Database: c.Database, Redis: c.Redis,
		Concurrency:  integer("WORKER_CONCURRENCY", 2),
		Lease:        duration("WORKER_LEASE_TTL", 30*time.Second),
		Poll:         duration("WORKER_POLL_INTERVAL", 500*time.Millisecond),
		Idle:         duration("WORKER_IDLE_INTERVAL", 30*time.Second),
		Timeout:      duration("WORKER_TASK_TIMEOUT", 5*time.Minute),
		Heartbeat:    duration("WORKER_HEARTBEAT_INTERVAL", 15*time.Second),
		Shutdown:     duration("WORKER_SHUTDOWN_TIMEOUT", 30*time.Second),
		TTL:          duration("SCHEDULER_LEASE_TTL", 9*time.Second),
		Renew:        duration("SCHEDULER_RENEW_INTERVAL", 1500*time.Millisecond),
		Capabilities: list("WORKER_CAPABILITIES", nil),
	}
	if err := c.validateResources(); err != nil {
		return cfg, err
	}
	enabled, err := flagValue("JOBS_ENABLED")
	if err != nil || !enabled {
		return cfg, errors.New("worker requires JOBS_ENABLED=true")
	}
	cfg.Scheduler, err = flagValue("SCHEDULER_ENABLED")
	if err != nil {
		return cfg, err
	}
	cfg.Examples, err = flagValue("WORKER_EXAMPLES_ENABLED")
	if err != nil {
		return cfg, err
	}
	zone := env("SCHEDULER_TIMEZONE", "UTC")
	cfg.Location, err = time.LoadLocation(zone)
	if err != nil || zone == "" || zone == "Local" {
		return cfg, errors.New("invalid SCHEDULER_TIMEZONE")
	}
	if cfg.Concurrency < 1 || cfg.Concurrency > 1024 || cfg.Lease < 30*time.Millisecond || cfg.Poll <= 0 || cfg.Idle < cfg.Poll || cfg.Timeout <= 0 || cfg.Heartbeat < time.Millisecond || cfg.Shutdown <= 0 || cfg.TTL <= 4800*time.Millisecond || cfg.Renew < 100*time.Millisecond || cfg.Renew >= 2200*time.Millisecond {
		return cfg, errors.New("invalid worker concurrency, timeout, polling or scheduler lease settings")
	}
	seen := map[string]bool{}
	for _, v := range cfg.Capabilities {
		if len(v) > 128 || seen[v] {
			return cfg, errors.New("duplicate or invalid worker capability")
		}
		seen[v] = true
	}
	return cfg, nil
}
