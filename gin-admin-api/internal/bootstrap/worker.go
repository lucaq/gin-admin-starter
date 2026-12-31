package bootstrap

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/platform/cache"
	"gin-admin-api/internal/platform/database"
	"gin-admin-api/internal/platform/logger"
	"gin-admin-api/internal/platform/scheduler"
)

func RunWorker(ctx context.Context, version string, args []string) error {
	c, err := config.LoadWorker()
	if err != nil {
		return err
	}
	log := logger.New(c.Environment)
	slog.SetDefault(log)
	db, err := database.Open(ctx, c.Database, log)
	if err != nil {
		return errors.New("worker database unavailable")
	}
	defer database.Close(db)
	client := cache.WorkerClient(c.Redis)
	defer client.Close()
	if err = jobs.BindStream(db, client, c.Redis.KeyPrefix); err != nil {
		return err
	}
	q := jobs.NewQueue(db, true)
	if len(args) != 0 {
		if !c.Examples {
			return errors.New("worker examples are disabled")
		}
		return exampleCommand(ctx, q, args)
	}
	w, err := jobs.NewConfiguredWorker(db, jobs.Options{Concurrency: c.Concurrency, Lease: c.Lease, Poll: c.Poll, Idle: c.Idle, Timeout: c.Timeout, Capabilities: c.Capabilities})
	if err != nil {
		return err
	}
	var role atomic.Value
	role.Store("disabled")
	var plans *scheduler.Registry
	if c.Scheduler {
		role.Store("follower")
		plans, err = scheduler.New(scheduler.Config{
			ID: w.ID(), DSN: c.Database.DSN, Prefix: c.Redis.KeyPrefix, Capabilities: c.Capabilities, Location: c.Location, TTL: c.TTL, Renew: c.Renew,
			Role: func(value string) { role.Store(value) },
		}, client, log, scheduler.Store{Transaction: q.ScheduleTransaction, Dispatch: dispatch})
		if err != nil {
			return err
		}
	}
	if err = registerTasks(c, w, plans); err != nil {
		return err
	}
	if !w.Registered() {
		return errors.New("worker has no handlers; register tasks or explicitly enable examples")
	}
	caps, _ := json.Marshal(append([]string{}, c.Capabilities...))
	info, _ := json.Marshal(map[string]any{"formats": w.Formats(), "lease": c.Lease.String(), "poll": c.Poll.String(), "idle": c.Idle.String(), "timeout": c.Timeout.String(), "scheduler": c.Scheduler})
	beat := func() error {
		bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		active, mode := w.Stats()
		return db.WithContext(bounded).Exec(`INSERT INTO worker_instances
 (id,version,capabilities,scheduler_role,concurrency,active_slots,wake_mode,started_at,heartbeat_at,heartbeat_interval,runtime_info)
 VALUES (?,?,?,?,?,?,?,`+workerNow+","+workerNow+`,?,?)
 ON DUPLICATE KEY UPDATE heartbeat_at=`+workerNow+`,scheduler_role=?,active_slots=?,wake_mode=?`,
			w.ID(), version, string(caps), role.Load(), c.Concurrency, active, mode, c.Heartbeat.Microseconds(), string(info), role.Load(), active, mode).Error
	}
	if beat() != nil {
		return errors.New("cannot record worker heartbeat; check migrations")
	}
	log.Info("worker started", "id", w.ID(), "concurrency", c.Concurrency)
	execution, stop := context.WithCancel(context.Background())
	defer stop()
	var group sync.WaitGroup
	if plans != nil {
		group.Go(func() { plans.Run(ctx) })
	}
	group.Go(func() {
		ticker := time.NewTicker(c.Heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if beat() != nil && ctx.Err() == nil {
					log.Warn("heartbeat failed", "worker", w.ID())
				}
			}
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = w.Drain(ctx, execution)
		group.Wait()
	}()
	<-ctx.Done()
	deadline, cancel := context.WithTimeout(context.Background(), c.Shutdown)
	defer cancel()
	select {
	case <-deadline.Done():
		stop()
		return errors.New("worker drain timed out; in-flight leases will expire")
	case <-done:
		return recordStop(deadline, db, w.ID())
	}
}

const workerNow = "CAST(UNIX_TIMESTAMP(CURRENT_TIMESTAMP(6))*1000000 AS SIGNED)"

func recordStop(ctx context.Context, db *gorm.DB, id string) error {
	if db.WithContext(ctx).Exec("UPDATE worker_instances SET stopped_at="+workerNow+",active_slots=0,scheduler_role='stopped' WHERE id=?", id).Error != nil {
		return errors.New("worker stopped without final heartbeat")
	}
	return nil
}
