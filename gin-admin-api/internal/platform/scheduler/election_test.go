//go:build unix

package scheduler

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func candidate(t *testing.T, key, socket string) scheduler {
	t.Helper()
	dir := os.Getenv("GIN_WORKER_TEST_DIR")
	if dir == "" {
		t.Skip("use scripts/worker-retest.sh")
	}
	client := redis.NewClient(&redis.Options{Network: "unix", Addr: filepath.Join(dir, socket), ContextTimeoutEnabled: true, DialerRetries: 1, MaxRetries: -1})
	t.Cleanup(func() { client.Close() })
	return scheduler{client, key, "root@unix(" + dir + "/m.sock)/mysql", slog.Default(), schedulerTTL, renewEvery, nil}
}

func schedulerWait(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	end := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(end) {
			t.Fatal("scheduler timeout")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestSchedulerCompetitionAndPartition(t *testing.T) {
	key := rand.Text()
	a, b := candidate(t, key, "r.sock"), candidate(t, key, "r.sock")
	dir := os.Getenv("GIN_WORKER_TEST_DIR")
	// This candidate can reach the writer but not Redis.
	c := candidate(t, key, "disconnected.sock")
	ctx, cancel := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	starts := make(chan string, 12)
	ends := make(chan string, 12)
	launch := func(s scheduler, id string) {
		wg.Go(func() {
			s.run(ctx, func(ctx context.Context) {
				starts <- id
				<-ctx.Done()
				ends <- id
			})
		})
	}
	launch(a, "a")
	launch(b, "b")
	schedulerWait(t, localTerm+3*time.Second, func() bool { return len(starts) > 0 })
	leader := <-starts
	launch(c, "c")
	time.Sleep(renewEvery + 350*time.Millisecond)
	if len(starts) != 0 || len(ends) != 0 || a.redis.PTTL(ctx, key).Val() < 7*time.Second {
		t.Fatal("leadership split or not renewed")
	}
	// Redis replaces the leader. The old token cannot prolong or delete it.
	checkWork(t, a.redis.Set(ctx, key, "replacement", time.Minute).Err())
	schedulerWait(t, localTerm+4*time.Second, func() bool { return len(ends) > 0 })
	if <-ends != leader || b.redis.Get(ctx, key).Val() != "replacement" {
		t.Fatal("lost term removed replacement")
	}
	schedulerWait(t, localTerm+4*time.Second, func() bool { return len(starts) > 0 })
	if <-starts != "c" {
		t.Fatal("outage fallback did not start")
	}
	checkWork(t, os.Symlink(filepath.Join(dir, "r.sock"), filepath.Join(dir, "disconnected.sock")))
	schedulerWait(t, localTerm+4*time.Second, func() bool { return len(ends) > 0 })
	if <-ends != "c" || b.redis.Get(ctx, key).Val() != "replacement" {
		t.Fatal("fallback did not yield on recovery")
	}
	checkWork(t, b.redis.Del(ctx, key).Err())
	schedulerWait(t, localTerm+4*time.Second, func() bool { return len(starts) > 0 })
	cancel()
	wg.Wait()
	if len(starts) != 1 || len(ends) != 1 || a.redis.Exists(t.Context(), key).Val() != 0 {
		t.Fatal("unbalanced terms after recovery")
	}
}

// A process-directed SIGSTOP may reach another OS thread first. Do not
// execute the post-resume assertion until the parent actually sends SIGCONT.
func pauseUntilContinued(t *testing.T) {
	t.Helper()
	resumed := make(chan os.Signal, 1)
	signal.Notify(resumed, syscall.SIGCONT)
	defer signal.Stop(resumed)
	checkWork(t, syscall.Kill(os.Getpid(), syscall.SIGSTOP))
	<-resumed
}

func waitForStoppedChild(t *testing.T, child *os.Process) {
	t.Helper()
	schedulerWait(t, 5*time.Second, func() bool {
		var status syscall.WaitStatus
		pid, err := syscall.Wait4(child.Pid, &status, syscall.WUNTRACED|syscall.WNOHANG, nil)
		if err == syscall.EINTR {
			return false
		}
		checkWork(t, err)
		if pid == 0 {
			return false
		}
		// With WUNTRACED and no WCONTINUED, a nonterminal event is
		// a stop. Go's BSD WaitStatus.Stopped excludes SIGSTOP itself.
		if status.Exited() || status.Signaled() {
			t.Fatalf("child exited before the pause, wait status %v", status)
		}
		return true
	})
}

// The scanner must fence itself even before the renewal goroutine runs.
func TestExpiredTermBeforeRenewal(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	term := &termContext{Context: ctx, cancel: cancel}
	expired := time.Now().Add(-localTerm)
	term.renewed.Store(&expired)
	if term.Err() != context.Canceled || ctx.Err() != context.Canceled {
		t.Fatal("expired term did not cancel the scanner")
	}
}

func TestSchedulerStoppedLeader(t *testing.T) {
	if key := os.Getenv("GIN_STOPPED_SCHEDULER"); key != "" {
		s := candidate(t, key, "r.sock")
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		s.run(ctx, func(ctx context.Context) {
			if err := s.redis.Set(ctx, key+":started", "1", time.Minute).Err(); err != nil {
				t.Error(err)
				cancel()
				return
			}
			pauseUntilContinued(t)
			if ctx.Err() == nil {
				t.Error("stale scanner active after SIGCONT")
			}
			cancel()
		})
		return
	}
	key := rand.Text()
	s := candidate(t, key, "r.sock")
	exe, err := os.Executable()
	checkWork(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, exe, "-test.run=^TestSchedulerStoppedLeader$")
	child.Env = []string{"GIN_STOPPED_SCHEDULER=" + key, "GIN_WORKER_TEST_DIR=" + os.Getenv("GIN_WORKER_TEST_DIR"), "GORACE=atexit_sleep_ms=0"}
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	checkWork(t, child.Start())
	defer func() {
		if child.ProcessState == nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	}()
	schedulerWait(t, localTerm+4*time.Second, func() bool { return s.redis.Exists(ctx, key+":started").Val() == 1 })
	waitForStoppedChild(t, child.Process)
	original := s.redis.Get(ctx, key).Val()
	elected := make(chan struct{}, 2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.run(ctx, func(ctx context.Context) { elected <- struct{}{}; <-ctx.Done() })
	}()
	defer func() { cancel(); <-done }()
	schedulerWait(t, schedulerTTL+localTerm+5*time.Second, func() bool { return len(elected) > 0 })
	replacement := s.redis.Get(ctx, key).Val()
	if replacement == "" || original == replacement {
		t.Fatal("no takeover")
	}
	checkWork(t, child.Process.Signal(syscall.SIGCONT))
	checkWork(t, child.Wait())
	if len(elected) != 1 || s.redis.Get(ctx, key).Val() != replacement {
		t.Fatal("late release damaged new term")
	}
}

// The elected session disappears while its process and business pool remain
// alive. The successor can acquire the DB lock immediately in either direction
// of the partition, but must not run the startup sweep on that fact alone.
func TestSchedulerKilledConnection(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("degraded_first=%t", reverse), func(t *testing.T) {
			key := rand.Text()
			old, next := candidate(t, key, "r.sock"), candidate(t, key, "missing.sock")
			if reverse {
				old, next = next, old
			}
			db, err := sql.Open("mysql", old.dsn)
			checkWork(t, err)
			defer db.Close()
			db.SetMaxIdleConns(0)
			ctx, cancel := context.WithCancel(t.Context())
			var wg sync.WaitGroup
			defer func() { cancel(); wg.Wait() }()
			active, stopped, takeover := make(chan struct{}), make(chan struct{}), make(chan struct{})
			wg.Go(func() {
				old.attempt(ctx, db, func(ctx context.Context) { close(active); <-ctx.Done(); close(stopped) })
			})
			select {
			case <-active:
			case <-time.After(localTerm + 4*time.Second):
				t.Fatal("missing first term")
			}
			var pid uint64
			checkWork(t, db.QueryRow("SELECT IS_USED_LOCK("+schedulerLock+")").Scan(&pid))
			_, err = db.Exec(fmt.Sprintf("KILL CONNECTION %d", pid))
			checkWork(t, err)
			checkWork(t, db.PingContext(ctx))
			wg.Go(func() {
				next.run(ctx, func(ctx context.Context) {
					select {
					case <-stopped:
					default:
						t.Error("overlapping scans")
					}
					close(takeover)
					<-ctx.Done()
				})
			})
			select {
			case <-takeover:
			case <-time.After(localTerm + 4*time.Second):
				t.Fatal("no replacement")
			}
		})
	}
}

func TestSchedulerScriptOutage(t *testing.T) {
	key, user, password := rand.Text(), rand.Text(), rand.Text()
	admin := candidate(t, key, "r.sock")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	acl := func(eval, sha string) {
		t.Helper()
		checkWork(t, admin.redis.Do(ctx, "ACL", "SETUSER", user, eval, sha).Err())
	}
	checkWork(t, admin.redis.Do(ctx, "ACL", "SETUSER", user, "on", ">"+password, "~*", "+@all", "-eval", "-evalsha").Err())
	defer admin.redis.Do(t.Context(), "ACL", "DELUSER", user)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	starts, ends := make(chan struct{}, 8), make(chan struct{}, 8)
	for range 2 {
		s := admin
		opt := *admin.redis.Options()
		opt.Username, opt.Password = user, password
		s.redis = redis.NewClient(&opt)
		t.Cleanup(func() { s.redis.Close() })
		// SET NX still works under this ACL, but both script paths fail.
		if ok, err := s.redis.SetNX(ctx, rand.Text(), "test", time.Second).Result(); err != nil || !ok {
			t.Fatal("SET NX unavailable", err)
		}
		if s.redis.Eval(ctx, "return 1", nil).Err() == nil {
			t.Fatal("script permission unexpectedly present")
		}
		wg.Go(func() {
			s.run(ctx, func(ctx context.Context) {
				starts <- struct{}{}
				<-ctx.Done()
				ends <- struct{}{}
			})
		})
	}
	schedulerWait(t, localTerm+3*time.Second, func() bool { return len(starts) > 0 })
	// A long-running batch must survive both the entire Redis TTL and the
	// return to normal election without cancellation or parallel startup.
	time.Sleep(schedulerTTL + renewEvery)
	if len(starts) != 1 || len(ends) != 0 || admin.redis.Exists(ctx, key).Val() != 0 {
		t.Fatal("degraded term not continuous")
	}
	acl("+eval", "+evalsha")
	schedulerWait(t, 5*time.Second, func() bool { return admin.redis.Exists(ctx, key).Val() == 1 })
	time.Sleep(2 * renewEvery)
	if len(starts) != 1 || len(ends) != 0 || admin.redis.PTTL(ctx, key).Val() < 7*time.Second {
		t.Fatal("renewal did not recover")
	}
	acl("-eval", "-evalsha")
	time.Sleep(renewEvery + 300*time.Millisecond)
	if len(ends) != 0 {
		t.Fatal("lost long batch solely due to script error")
	}
	checkWork(t, admin.redis.Set(ctx, key, "replacement", time.Minute).Err())
	schedulerWait(t, 4*time.Second, func() bool { return len(ends) > 0 })
	cancel()
	wg.Wait()
	if len(starts) != 1 || len(ends) != 1 || admin.redis.Get(t.Context(), key).Val() != "replacement" {
		t.Fatal("known replacement was not respected")
	}
}

func checkWork(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
