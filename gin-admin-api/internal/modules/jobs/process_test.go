//go:build unix

package jobs

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"gorm.io/gorm"
)

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// The child has only synthetic references. A real process stop happens outside
// a transaction, after a successful claim, execution debit and renewal.
func TestProcessHelper(t *testing.T) {
	dir := os.Getenv("JOBS_HELPER_DIR")
	if dir == "" {
		t.Skip("subprocess only")
	}
	role := os.Getenv("JOBS_HELPER_ROLE")
	db := openTest(t, os.Getenv("JOBS_HELPER_DB"))
	ctx := t.Context()
	must(t, os.WriteFile(filepath.Join(dir, role), nil, 0600))
	waitUntil(t, func() bool { return exists(filepath.Join(dir, "go-"+role[:1])) })
	if role[0] == 'a' {
		r := sample("fixed")
		r.RequestID = role
		op, _, err := submit(db, r, Task{Kind: "check"})
		must(t, err)
		must(t, os.WriteFile(filepath.Join(dir, "result-"+role), []byte(op.ID), 0600))
		return
	}
	w := worker(db, success)
	w.leaseTime = 500 * time.Millisecond
	for _, name := range []string{"index", "notice"} {
		w.Consume(name, "done", 1, func(tx *gorm.DB, e Event) error {
			return tx.Exec("INSERT INTO effects(name) VALUES (?)", name).Error
		})
	}
	waitUntil(t, func() bool {
		l, err := w.claim(ctx, "")
		must(t, err)
		if l != nil {
			if l.work.Generation == 1 {
				must(t, l.start(ctx))
				must(t, l.renew(ctx))
				// Sending SIGSTOP alone is not a barrier on a multithreaded process.
				resumed := make(chan os.Signal, 1)
				signal.Notify(resumed, syscall.SIGCONT)
				defer signal.Stop(resumed)
				must(t, os.WriteFile(filepath.Join(dir, "owner"), []byte(role), 0600))
				must(t, syscall.Kill(os.Getpid(), syscall.SIGSTOP))
				<-resumed
				eq(t, l.finish(ctx, Outcome{Status: Succeeded, Result: "stale"}), ErrLease)
				return true
			}
			must(t, l.execute(ctx))
		}
		_, err = w.deliver(ctx)
		must(t, err)
		return scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts") == 2
	})
}

func TestProcessesAcceptAndTakeOver(t *testing.T) {
	db, name := fresh(t)
	dir := t.TempDir()
	exe, err := os.Executable()
	must(t, err)
	launch := func(prefix string, n int) map[string]*exec.Cmd {
		cmds := make(map[string]*exec.Cmd)
		for i := range n {
			role := prefix + strconv.Itoa(i)
			cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestProcessHelper$", "-test.timeout=20s")
			cmd.Env = []string{"GIN_JOBS_TEST_SOCKET=" + os.Getenv("GIN_JOBS_TEST_SOCKET"), "JOBS_HELPER_DB=" + name, "JOBS_HELPER_DIR=" + dir, "JOBS_HELPER_ROLE=" + role, "GORACE=atexit_sleep_ms=0"}
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out
			must(t, cmd.Start())
			t.Cleanup(func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
				if !cmd.ProcessState.Success() {
					t.Errorf("child %s failed: %s", role, out.String())
				}
			})
			cmds[role] = cmd
		}
		for role := range cmds {
			waitUntil(t, func() bool { return exists(filepath.Join(dir, role)) })
		}
		must(t, os.WriteFile(filepath.Join(dir, "go-"+prefix), nil, 0600))
		return cmds
	}
	for _, cmd := range launch("a", 2) {
		must(t, cmd.Wait())
	}
	op, err := Lookup(db, sample("fixed"))
	must(t, err)
	for _, role := range []string{"a0", "a1"} {
		b, err := os.ReadFile(filepath.Join(dir, "result-"+role))
		must(t, err)
		eq(t, string(b), op.ID)
	}
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 1)
	workers := launch("w", 3)
	waitUntil(t, func() bool { return scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts") == 2 })
	owner, err := os.ReadFile(filepath.Join(dir, "owner"))
	must(t, err)
	must(t, workers[string(owner)].Process.Signal(syscall.SIGCONT))
	for _, cmd := range workers {
		must(t, cmd.Wait())
	}
	op, err = Lookup(db, sample("fixed"))
	must(t, err)
	eq(t, op.Result, "result-fixed")
	eq(t, scalar[int](t, db, "SELECT COUNT(DISTINCT holder) FROM job_attempts"), 2)
	eq(t, scalar[string](t, db, "SELECT GROUP_CONCAT(outcome ORDER BY generation) FROM job_attempts"), "lost,succeeded")
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 3)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM outbox_events"), 1)
	t.Logf("a0/a1 -> %s, fixed v1, %s paused, generations 1 lost/2 succeeded, results=1 events=1 receipts=2", op.ID, owner)
}

func TestAutomaticRenewal(t *testing.T) {
	db, _ := fresh(t)
	id := queue(t, db, "slow")
	entered := make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	w := worker(db, func(ctx context.Context, j Work) Outcome {
		close(entered)
		select {
		case <-time.After(900 * time.Millisecond):
		case <-ctx.Done():
		}
		return success(ctx, j)
	})
	w.leaseTime = 400 * time.Millisecond
	done := make(chan error, 1)
	go func() { _, err := w.RunJob(ctx, id); done <- err }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	other := worker(db, success)
	for range 6 {
		time.Sleep(100 * time.Millisecond)
		ran, err := other.RunJob(ctx, id)
		must(t, err)
		eq(t, ran, false)
	}
	must(t, <-done)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM job_attempts"), 1)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs"), Succeeded)
}

func TestKilledOwner(t *testing.T) {
	db, name := fresh(t)
	id := queue(t, db, "hard-stop")
	dir := t.TempDir()
	exe, err := os.Executable()
	must(t, err)
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestProcessHelper$")
	cmd.Env = []string{"GIN_JOBS_TEST_SOCKET=" + os.Getenv("GIN_JOBS_TEST_SOCKET"), "JOBS_HELPER_DB=" + name, "JOBS_HELPER_DIR=" + dir, "JOBS_HELPER_ROLE=w0"}
	must(t, os.WriteFile(filepath.Join(dir, "go-w"), nil, 0600))
	must(t, cmd.Start())
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	waitUntil(t, func() bool { return exists(filepath.Join(dir, "owner")) })
	must(t, cmd.Process.Kill())
	if cmd.Wait() == nil {
		t.Fatal("expected abrupt exit")
	}
	next := worker(db, success)
	waitUntil(t, func() bool { ran, err := next.RunJob(t.Context(), id); must(t, err); return ran })
	eq(t, scalar[int](t, db, "SELECT generation FROM jobs"), 2)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 1)
}
