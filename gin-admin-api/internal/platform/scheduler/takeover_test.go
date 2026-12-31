//go:build unix

package scheduler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/jobs"
)

// Stop inside Dispatch, after acquiring the plan row and before commit.
// The successor has to publish the actual job before the old leader resumes.
func TestPausedTriggerTransaction(t *testing.T) {
	dir := os.Getenv("GIN_WORKER_TEST_DIR")
	if dir == "" {
		t.Skip("use make test-worker")
	}
	child := os.Getenv("GIN_PAUSE_DISPATCH") != ""
	old := candidate(t, "paused:worker:scheduler", "r.sock")
	old.dsn = "root@unix(" + dir + "/m.sock)/paused_plan"
	marker := filepath.Join(dir, "paused")
	if !child {
		a, e := gorm.Open(mysql.Open("root@unix("+dir+"/m.sock)/"), &gorm.Config{})
		checkWork(t, e)
		pool, err := a.DB()
		checkWork(t, err)
		defer pool.Close()
		checkWork(t, a.Exec("CREATE DATABASE paused_plan").Error)
		defer pool.Exec("DROP DATABASE paused_plan")
	}
	db, err := gorm.Open(mysql.Open(old.dsn), &gorm.Config{PrepareStmt: true})
	checkWork(t, err)
	pool, err := db.DB()
	checkWork(t, err)
	defer pool.Close()
	q := jobs.NewQueue(db, true)
	r, err := New(Config{ID: "new", DSN: old.dsn, Prefix: "paused:", Location: time.UTC, TTL: schedulerTTL, Renew: renewEvery}, old.redis, old.log, Store{Transaction: q.ScheduleTransaction, Dispatch: func(tx *gorm.DB, tr Trigger) (string, error) {
		op, _, e := jobs.Accept(tx, jobs.Request{Domain: "scheduler", Subject: "global", Action: "run", Key: tr.Key(), Target: tr.Key()})
		if e != nil {
			return "", e
		}
		if _, e = jobs.Enqueue(tx, op.ID, jobs.Task{Kind: "report", Target: tr.Key()}); e != nil {
			return "", e
		}
		if child {
			checkWork(t, os.WriteFile(marker, nil, 0600))
			pauseUntilContinued(t)
		}
		return op.ID, nil
	}})
	checkWork(t, err)
	checkWork(t, r.Register(Task{Name: "pause", Schedule: Every(time.Hour), Mode: Singleton, Misfire: CatchUp, JobKind: "report"}))
	p := r.plans["pause\x00global"]
	if child {
		r.cfg.ID = "old"
		ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
		defer cancel()
		r.election.run(ctx, func(c context.Context) {
			defer cancel()
			if _, e := r.step(c, p); e == nil {
				t.Error("stale trigger submitted")
			}
		})
		return
	}
	provider, err := goose.NewProvider(goose.DialectMySQL, pool, os.DirFS("../../../migrations"))
	checkWork(t, err)
	_, err = provider.Up(t.Context())
	checkWork(t, err)
	checkWork(t, q.ScheduleTransaction(t.Context(), func(tx *gorm.DB) error { return p.reconcile(tx, time.Now().Add(-61*time.Minute)) }))
	exe, err := os.Executable()
	checkWork(t, err)
	childCtx, stopChild := context.WithTimeout(t.Context(), 45*time.Second)
	defer stopChild()
	cmd := exec.CommandContext(childCtx, exe, "-test.run=^TestPausedTriggerTransaction$")
	cmd.Env = []string{"GIN_WORKER_TEST_DIR=" + dir, "GIN_PAUSE_DISPATCH=1", "GORACE=atexit_sleep_ms=0"}
	cmd.Stderr = os.Stderr
	checkWork(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	schedulerWait(t, 10*time.Second, func() bool { _, err := os.Stat(marker); return err == nil })
	waitForStoppedChild(t, cmd.Process)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); r.Run(ctx) }()
	defer func() { cancel(); <-done }()
	schedulerWait(t, 19*time.Second, func() bool {
		var n int
		checkWork(t, db.Raw("SELECT COUNT(*) FROM scheduled_task_runs WHERE worker_id='new' AND operation_id IS NOT NULL").Scan(&n).Error)
		return n == 1
	})
	checkWork(t, cmd.Process.Signal(syscall.SIGCONT))
	checkWork(t, cmd.Wait())
	var n int
	checkWork(t, db.Raw("SELECT COUNT(*) FROM jobs").Scan(&n).Error)
	if n != 1 {
		t.Fatalf("expected only the new owner's job, got %d", n)
	}
}
