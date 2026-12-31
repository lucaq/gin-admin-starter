//go:build unix

package jobs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func testStream(t *testing.T, db *gorm.DB, socket string) *stream {
	t.Helper()
	if os.Getenv("GIN_WORKER_TEST_DIR") == "" {
		t.Skip("use scripts/worker-retest.sh")
	}
	client := redis.NewClient(&redis.Options{Network: "unix", Addr: socket, MaxRetries: -1, ContextTimeoutEnabled: true, DialerRetries: 1})
	t.Cleanup(func() { client.Close() })
	must(t, BindStream(db, client, newID("test:")))
	return streamFor(db)
}

func runners(t *testing.T, workers ...*Worker) func() {
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	for _, w := range workers {
		wg.Go(func() {
			if err := w.Run(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	stop := func() { cancel(); wg.Wait() }
	t.Cleanup(stop)
	return stop
}

func observeSelects(t *testing.T, db *gorm.DB) *atomic.Int32 {
	var queries atomic.Int32
	must(t, db.Callback().Row().Before("gorm:row").Register("count_selects", func(tx *gorm.DB) {
		if strings.HasPrefix(tx.Statement.SQL.String(), "SELECT") {
			queries.Add(1)
		}
	}))
	return &queries
}

func TestStreamStartupCommitAndIdle(t *testing.T) {
	db, name := fresh(t)
	ctx := t.Context()
	reads := observeSelects(t, db)
	handler := func(context.Context, Work) Outcome { return Outcome{Status: Succeeded} }
	makeWorker := func() *Worker {
		w := worker(db, handler)
		w.Consume("local", "done", 1, func(*gorm.DB, Event) error { return nil })
		return w
	}
	stop := runners(t, makeWorker())
	time.Sleep(100 * time.Millisecond)
	reads.Store(0)
	time.Sleep(2150 * time.Millisecond)
	stop()
	before := reads.Swap(0)
	s := testStream(t, db, filepath.Join(os.Getenv("GIN_WORKER_TEST_DIR"), "r.sock"))
	writer := openTest(t, name)
	must(t, BindStream(writer, s.client, strings.TrimSuffix(s.key, "jobs:wakeup")))
	queue(t, writer, "startup") // committed without a hint
	w := makeWorker()
	eq(t, w.idle, 30*time.Second)
	runners(t, w)
	done := func(key string) bool {
		return scalar[string](t, writer, "SELECT status FROM jobs WHERE target=?", key) == Succeeded
	}
	waitUntil(t, func() bool { return done("startup") })
	time.Sleep(100 * time.Millisecond)
	reads.Store(0)
	time.Sleep(10 * time.Second)
	after := reads.Load()
	t.Logf("idle SELECTs: polling/2.15s=%d stream/10s=%d", before, after)
	if before < 30 || after != 0 {
		t.Fatal("idle polling did not stop")
	}

	commit := func(tx *gorm.DB) error {
		op, _, err := Accept(tx, sample("new"))
		if err != nil {
			return err
		}
		if _, err = Enqueue(tx, op.ID, Task{Kind: "check", Target: "new"}); err != nil {
			return err
		}
		if err = Emit(tx, Event{Kind: "done", Target: "new", OperationID: op.ID, Consumers: []string{"local"}}); err != nil {
			return err
		}
		eq(t, s.client.XLen(ctx, s.key).Val(), int64(0))
		return nil
	}
	abort := errors.New("rollback")
	eq(t, Transaction(writer, func(tx *gorm.DB) error { must(t, Transaction(tx, commit)); return abort }), abort)
	eq(t, s.client.XLen(ctx, s.key).Val(), int64(0))
	must(t, Transaction(writer, commit))
	eq(t, s.client.XLen(ctx, s.key).Val(), int64(1))
	waitUntil(t, func() bool { return done("new") && scalar[int](t, writer, "SELECT COUNT(*) FROM event_receipts") == 1 })
}

func TestStreamSchedulesAndTakeover(t *testing.T) {
	db, _ := fresh(t)
	s := testStream(t, db, filepath.Join(os.Getenv("GIN_WORKER_TEST_DIR"), "r.sock"))
	ctx := t.Context()
	lost := worker(db, success)
	lost.leaseTime = 850 * time.Millisecond
	old := take(t, lost, queue(t, db, "orphan"))
	must(t, old.start(ctx))
	j := old.work
	j.lease = old
	must(t, j.MarkExternal(ctx, "sent-once"))
	var calls, delivery atomic.Int32
	handler := func(ctx context.Context, j Work) Outcome {
		if j.Target == "orphan" && j.ExternalID != "sent-once" {
			t.Error("external intent lost")
		}
		if j.Target == "delayed" && calls.Add(1) == 1 {
			return Outcome{Status: Retry, RetryAfter: 250 * time.Millisecond}
		}
		return success(ctx, j)
	}
	for range 2 {
		w := worker(db, handler)
		w.Consume("index", "done", 1, func(tx *gorm.DB, e Event) error {
			if e.Target == "delayed" && delivery.Add(1) == 1 {
				return errors.New("retry consumer")
			}
			return tx.Exec("INSERT INTO effects(name) VALUES (?)", "index_"+e.Target).Error
		})
		runners(t, w)
	}
	waitUntil(t, func() bool { return scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts") == 1 })
	eq(t, old.finish(ctx, success(ctx, j)), ErrLease)
	eq(t, scalar[int](t, db, "SELECT executions FROM jobs WHERE target='orphan'"), 1)
	now := time.Now()
	deadline, available := now.Add(550*time.Millisecond), now.Add(250*time.Millisecond)
	must(t, Transaction(db, func(tx *gorm.DB) error {
		for _, key := range []string{"deadline", "delayed"} {
			r := sample(key)
			task := Task{Kind: "check", Target: key, AvailableAt: &available}
			if key == "deadline" {
				r.Deadline = &deadline
				far := now.Add(time.Hour)
				task.AvailableAt = &far
			}
			op, _, err := Accept(tx, r)
			if err != nil {
				return err
			}
			if _, err = Enqueue(tx, op.ID, task); err != nil {
				return err
			}
		}
		return nil
	}))
	for range 8 {
		must(t, s.client.XAdd(ctx, &redis.XAddArgs{Stream: s.key, Values: []any{"wake", "1"}}).Err())
	}
	waitUntil(t, func() bool { return scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts") == 2 })
	eq(t, calls.Load(), int32(2))
	eq(t, delivery.Load(), int32(2))
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE target='deadline'"), Expired)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 4)
	if elapsed := time.Since(now); elapsed < 2300*time.Millisecond || elapsed > 5*time.Second {
		t.Fatal("unexpected delay", elapsed)
	}
}

func TestStreamOutageAndRecovery(t *testing.T) {
	db, name := fresh(t)
	dir := os.Getenv("GIN_WORKER_TEST_DIR")
	if dir == "" {
		t.Skip("use scripts/worker-retest.sh")
	}
	scratch, err := os.MkdirTemp(dir, "redis-")
	must(t, err)
	defer os.RemoveAll(scratch)
	socket := filepath.Join(scratch, "q.sock")
	s := testStream(t, db, socket)
	reads := observeSelects(t, db)
	writer := openTest(t, name)
	must(t, BindStream(writer, s.client, strings.TrimSuffix(s.key, "jobs:wakeup")))
	start := func() func() {
		cmd := exec.CommandContext(t.Context(), "redis-server", "--port", "0", "--unixsocket", socket, "--dir", scratch, "--save", "", "--appendonly", "no")
		must(t, cmd.Start())
		stop := sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		t.Cleanup(stop)
		waitUntil(t, func() bool { return s.client.Ping(t.Context()).Err() == nil })
		return stop
	}
	w := worker(db, func(context.Context, Work) Outcome { return Outcome{Status: Succeeded} })
	w.idle = 5 * time.Second
	stop := runners(t, w)
	defer stop()
	check := func(key string, hint bool, maxDelay time.Duration) {
		begin := time.Now()
		enqueue := func(tx *gorm.DB) error {
			op, _, err := Accept(tx, sample(key))
			if err != nil {
				return err
			}
			_, err = Enqueue(tx, op.ID, Task{Kind: "check", Target: key})
			return err
		}
		if hint {
			must(t, Transaction(writer, enqueue))
		} else {
			must(t, writer.Transaction(enqueue))
		}
		waitUntil(t, func() bool {
			return scalar[string](t, writer, "SELECT status FROM jobs WHERE target=?", key) == Succeeded
		})
		if elapsed := time.Since(begin); elapsed > maxDelay {
			t.Fatal(key, elapsed)
		}
	}
	check("cold", true, 2*time.Second)
	kill := start()
	time.Sleep(1800 * time.Millisecond)
	check("online", true, time.Second)
	time.Sleep(200 * time.Millisecond)
	kill()
	check("outage", true, 2*time.Second)
	time.Sleep(150 * time.Millisecond)
	check("fallback", false, 2*time.Second)
	kill = start()
	defer kill()
	time.Sleep(2 * time.Second)
	reads.Store(0)
	time.Sleep(1100 * time.Millisecond)
	eq(t, reads.Load(), int32(0))
	// Reader stays online while the writer loses only XADD. Probe writes
	// must not populate the notification stream or cause idle SQL traffic.
	must(t, s.client.Do(t.Context(), "ACL", "SETUSER", "default", "-xadd").Err())
	must(t, s.client.Ping(t.Context()).Err())
	waitUntil(t, func() bool { return reads.Load() >= 16 })
	check("reject-write", true, 2*time.Second)
	must(t, s.client.Do(t.Context(), "ACL", "SETUSER", "default", "+xadd").Err())
	time.Sleep(2 * time.Second)
	reads.Store(0)
	time.Sleep(2200 * time.Millisecond)
	eq(t, reads.Load(), int32(0))
	eq(t, s.client.XLen(t.Context(), s.key).Val(), int64(0))
	eq(t, s.client.XLen(t.Context(), s.key+":probe").Val(), int64(1))
	if s.client.TTL(t.Context(), s.key+":probe").Val() <= 0 {
		t.Fatal("unbounded probe")
	}
	must(t, s.client.Do(t.Context(), "ACL", "SETUSER", "default", "-xread").Err())
	waitUntil(t, func() bool { return w.listener.down.Load() })
	check("reject-read", false, 2*time.Second)
	must(t, s.client.Do(t.Context(), "ACL", "SETUSER", "default", "+xread").Err())
	waitUntil(t, func() bool { return !w.listener.down.Load() })
	check("restored", true, time.Second)
	time.Sleep(250 * time.Millisecond)
	begin := time.Now()
	check("missed", false, 6*time.Second)
	if time.Since(begin) < 2*time.Second {
		t.Fatal("short polling after recovery")
	}
}

func TestSavepointWake(t *testing.T) {
	db, _ := fresh(t)
	s := testStream(t, db, filepath.Join(os.Getenv("GIN_WORKER_TEST_DIR"), "r.sock"))
	abort := errors.New("abort")
	for i := range 2 {
		must(t, Transaction(db, func(tx *gorm.DB) error {
			op, _, err := Accept(tx, sample("event"))
			if err != nil {
				return err
			}
			if i == 0 {
				if err = Emit(tx, Event{OperationID: op.ID, Kind: "none", Target: "event"}); err != nil {
					return err
				}
			} else {
				if _, err = Enqueue(tx, op.ID, Task{Kind: "check", Target: "keep"}); err != nil {
					return err
				}
			}
			err = Transaction(tx, func(inner *gorm.DB) error {
				if _, err := Enqueue(inner, op.ID, Task{Kind: "check", Target: "rollback"}); err != nil {
					return err
				}
				return abort
			})
			if !errors.Is(err, abort) {
				return ErrInvalid
			}
			return nil
		}))
		eq(t, s.client.XLen(t.Context(), s.key).Val(), int64(i))
	}
	must(t, Transaction(db, func(tx *gorm.DB) error {
		op, _, err := Accept(tx, sample("toxic"))
		if err != nil {
			return err
		}
		return Emit(tx, Event{OperationID: op.ID, Kind: "toxic", Target: "toxic", Consumers: []string{"c"}})
	}))
	must(t, db.Exec("UPDATE event_deliveries SET attempts=4").Error)
	w := NewWorker(db)
	w.Consume("c", "toxic", 1, func(tx *gorm.DB, e Event) error {
		_, err := Enqueue(tx, e.OperationID, Task{Kind: "check", Target: "lost"})
		if err != nil {
			return err
		}
		return abort
	})
	_, err := w.RunOnce(t.Context())
	eq(t, err, abort)
	eq(t, s.client.XLen(t.Context(), s.key).Val(), int64(2))
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 1)
}

func TestNotificationBeforeFirstRead(t *testing.T) {
	db, _ := fresh(t)
	s := testStream(t, db, filepath.Join(os.Getenv("GIN_WORKER_TEST_DIR"), "r.sock"))
	w := worker(db, success)
	run(t, w, false)
	_, _, err := NewQueue(db, true).Submit(t.Context(), sample("gap"), Task{Kind: "check"})
	must(t, err)
	wake := make(chan struct{}, 1)
	l := listener{wake: []chan struct{}{wake}}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); l.read(ctx, s, w.poll) }()
	defer func() { cancel(); <-done }()
	select {
	case <-wake:
	case <-time.After(3 * time.Second):
		t.Fatal("startup gap missed")
	}
	run(t, w, true)
}
