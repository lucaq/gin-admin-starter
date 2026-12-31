//go:build unix

package jobs

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Exercise the production process and registry. All paths point at services
// owned by the dedicated test harness, with no inherited credentials.
func TestWorkerCluster(t *testing.T) {
	dir := os.Getenv("GIN_WORKER_TEST_DIR")
	if dir == "" {
		t.Skip("use make test-worker")
	}
	db, name := fresh(t)
	ctx := t.Context()
	socket := dir + "/cluster.sock"
	client := redis.NewClient(&redis.Options{Addr: socket, MaxRetries: -1, DialerRetries: 1})
	t.Cleanup(func() { client.Close() })
	startRedis := func() func() {
		cmd := exec.Command("redis-server", "--port", "0", "--unixsocket", socket, "--dir", dir, "--save", "", "--appendonly", "no")
		must(t, cmd.Start())
		stop := sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		t.Cleanup(stop)
		waitUntil(t, func() bool { return client.Ping(ctx).Err() == nil })
		return stop
	}
	stopRedis := startRedis()
	env := []string{"APP_ENV=test", "JOBS_ENABLED=true", "SCHEDULER_ENABLED=true", "WORKER_EXAMPLES_ENABLED=true", "WORKER_HEARTBEAT_INTERVAL=200ms", "REDIS_KEY_PREFIX=cluster:", "REDIS_ADDR=" + socket, "DB_DSN=root@unix(" + dir + "/m.sock)/" + name + "?parseTime=true&loc=UTC", "GORACE=atexit_sleep_ms=0"}
	procs := map[string]*exec.Cmd{}
	start := func() {
		cmd := exec.Command(dir + "/worker")
		cmd.Env = env
		must(t, cmd.Start())
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		})
		waitUntil(t, func() bool { return scalar[int](t, db, "SELECT COUNT(*) FROM worker_instances") == len(procs)+1 })
		id := scalar[string](t, db, "SELECT id FROM worker_instances ORDER BY started_at DESC LIMIT 1")
		procs[id] = cmd
	}
	for range 3 {
		start()
	}
	leader := func() string {
		return scalar[string](t, db, "SELECT COALESCE(MAX(id),'') FROM worker_instances WHERE scheduler_role='leader' AND heartbeat_at>"+clock+"-1000000")
	}
	waitUntil(t, func() bool { return leader() != "" })
	old := leader()
	// Eliminate unrelated cron wakes in the missed-hint timing window.
	must(t, db.Exec("UPDATE scheduled_tasks SET next_at="+clock+"+3600000000").Error)
	seq := 0
	batch := func(n, hints int) {
		must(t, db.Transaction(func(tx *gorm.DB) error {
			for range n {
				seq++
				k := fmt.Sprintf("sample-%03d", seq)
				op, _, err := Accept(tx, sample(k))
				if err != nil {
					return err
				}
				if _, err = Enqueue(tx, op.ID, Task{Kind: "example.report", Target: k}); err != nil {
					return err
				}
			}
			return nil
		}))
		for range hints {
			must(t, client.XAdd(ctx, &redis.XAddArgs{Stream: "cluster:jobs:wakeup", Values: []any{"wake", "1"}}).Err())
		}
	}
	waitFor := func(bound time.Duration) {
		end := time.Now().Add(bound)
		for scalar[int](t, db, "SELECT COUNT(*) FROM jobs WHERE target LIKE 'sample-%' AND status='succeeded'") < seq {
			if time.Now().After(end) {
				t.Fatal("incomplete sample batch", seq)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	began := time.Now()
	batch(24, 0)
	waitFor(35 * time.Second)
	t.Log("missed hint recovery", time.Since(began))
	must(t, procs[old].Process.Kill())
	_ = procs[old].Wait()
	batch(6, 1)
	waitFor(5 * time.Second)
	end := time.Now().Add(20 * time.Second)
	for leader() == "" || leader() == old {
		if time.Now().After(end) {
			t.Fatal("no elected successor")
		}
		time.Sleep(100 * time.Millisecond)
	}
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM worker_instances WHERE id=? AND stopped_at IS NULL AND stale_at<"+clock, old), 1)
	batch(12, 10)
	waitFor(5 * time.Second)
	stopRedis()
	start()
	waitUntil(t, func() bool {
		return scalar[int](t, db, "SELECT COUNT(*) FROM worker_instances WHERE wake_mode='poll' AND heartbeat_at>"+clock+"-1000000") == 3
	})
	batch(9, 0)
	waitFor(5 * time.Second)
	startRedis()
	waitUntil(t, func() bool {
		return scalar[int](t, db, "SELECT COUNT(*) FROM worker_instances WHERE wake_mode='stream' AND heartbeat_at>"+clock+"-1000000") == 3
	})
	batch(6, 1)
	waitFor(5 * time.Second)
	waitUntil(t, func() bool {
		return scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts r JOIN outbox_events e ON e.id=r.event_id JOIN jobs j ON j.operation_id=e.operation_id WHERE j.target LIKE 'sample-%'") == 114
	})
	for i := 1; i <= 57; i++ {
		eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs WHERE target=? AND status='succeeded' AND result=CONCAT('report/',id)", fmt.Sprintf("sample-%03d", i)), 1)
	}
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM job_attempts a JOIN jobs j ON a.job_id=j.id WHERE j.target LIKE 'sample-%'"), 57)
	for _, cmd := range procs {
		if cmd.ProcessState == nil {
			must(t, cmd.Process.Signal(syscall.SIGTERM))
			must(t, cmd.Wait())
		}
	}
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM worker_instances WHERE stopped_at IS NOT NULL"), 3)
	t.Log("57 committed keys, 57 results, 57 attempts, 114 receipts; three graceful stops")
}
