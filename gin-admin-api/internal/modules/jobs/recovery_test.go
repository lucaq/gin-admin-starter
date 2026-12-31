package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"
)

func forceDue(t *testing.T, db *gorm.DB, id string) {
	t.Helper()
	must(t, db.Exec("UPDATE jobs SET ready_at="+clock+" WHERE id=? AND ready_at IS NOT NULL", id).Error)
}

func take(t *testing.T, w *Worker, id string) *lease {
	t.Helper()
	l, err := w.claim(t.Context(), id)
	must(t, err)
	if l == nil {
		t.Fatal("expected a lease")
	}
	return l
}

func TestFencesAndRollback(t *testing.T) {
	db, _ := fresh(t)
	ctx := t.Context()
	w := worker(db, success)
	id := queue(t, db, "rollback")
	first := take(t, w, id)
	must(t, first.renew(ctx))
	eq(t, scalar[int](t, db, "SELECT executions FROM jobs"), 0)
	run(t, worker(db, success), false)
	forceDue(t, db, id)
	eq(t, first.renew(ctx), ErrLease)
	eq(t, first.finish(ctx, success(ctx, first.work)), ErrLease)
	second := take(t, worker(db, success), id)
	must(t, second.start(ctx))
	eq(t, second.work.Attempt, 1)
	errStop := errors.New("stop before commit")
	outcome := success(ctx, second.work)
	apply := outcome.Apply
	outcome.Apply = func(tx *gorm.DB) error {
		if err := apply(tx); err != nil {
			return err
		}
		return errStop
	}
	eq(t, second.finish(ctx, outcome), errStop)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 0)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM outbox_events"), 0)
	forceDue(t, db, id)
	run(t, w, true)
	eq(t, second.finish(ctx, Outcome{Status: Failed}), ErrLease)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 1)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM outbox_events"), 1)
	eq(t, scalar[int](t, db, "SELECT executions FROM jobs"), 2)
	eq(t, scalar[int](t, db, "SELECT generation FROM jobs"), 3)
}

func TestApplySuccessRejectOrRollback(t *testing.T) {
	db, _ := fresh(t)
	ctx := t.Context()
	id := queue(t, db, "recheck")
	l := take(t, worker(db, success), id)
	must(t, l.start(ctx))
	out := Outcome{Status: Succeeded, Reason: "success", Result: "provisional"}
	const release = "INSERT INTO effects(name) VALUES ('release')"
	out.ApplySuccess = func(tx *gorm.DB) (string, error) {
		if err := tx.Exec(release).Error; err != nil {
			return "", err
		}
		// A real SQL failure after the business write must override rejection.
		return "revoked", tx.Exec(release).Error
	}
	if err := l.finish(ctx, out); err == nil {
		t.Fatal("duplicate insert committed")
	}
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 0)
	eq(t, scalar[string](t, db, "SELECT status FROM job_operations WHERE finished_at IS NULL"), Running)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs"), Running)
	eq(t, scalar[string](t, db, "SELECT outcome FROM job_attempts WHERE finished_at IS NULL"), "executing")

	out.ApplySuccess = func(tx *gorm.DB) (string, error) { return "revoked", tx.Exec(release).Error }
	must(t, l.finish(ctx, out))
	eq(t, l.finish(ctx, success(ctx, l.work)), ErrLease)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 1)
	eq(t, scalar[string](t, db, "SELECT status FROM job_operations WHERE finished_at IS NOT NULL AND result=''"), Failed)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE reason='revoked' AND result=''"), Failed)
	eq(t, scalar[string](t, db, "SELECT outcome FROM job_attempts WHERE reason='revoked' AND finished_at IS NOT NULL"), Failed)
}

func TestRetryBudgetAcrossRestarts(t *testing.T) {
	db, _ := fresh(t)
	for _, tc := range []struct {
		key     string
		stop    int
		status  string
		durable bool
	}{
		{"short", 3, Succeeded, false}, {"unavailable", 3, Reconciling, false}, {"invalid", 1, Failed, false}, {"cleanup", 5, Succeeded, true},
	} {
		_, id, err := submit(db, sample(tc.key), Task{Kind: "check", Durable: tc.durable})
		must(t, err)
		for n := 1; n <= tc.stop; n++ {
			w := worker(db, func(ctx context.Context, j Work) Outcome {
				eq(t, j.Attempt, n)
				if tc.status == Failed {
					return Outcome{Status: Failed, Reason: "invalid"}
				}
				if tc.status == Succeeded && n == tc.stop {
					return success(ctx, j)
				}
				return Outcome{Status: Retry, Reason: "read_error"}
			})
			run(t, w, true)
			run(t, w, false)
			forceDue(t, db, id)
		}
		run(t, worker(db, success), false)
		op, err := Lookup(db, sample(tc.key))
		must(t, err)
		eq(t, op.Status, tc.status)
		eq(t, scalar[int](t, db, "SELECT executions FROM jobs WHERE id=?", id), tc.stop)
	}
	// Third actual attempt died, before any result could be submitted.
	id := queue(t, db, "crashed")
	for range 3 {
		l := take(t, worker(db, success), id)
		must(t, l.start(t.Context()))
		forceDue(t, db, id)
	}
	run(t, worker(db, success), true)
	eq(t, scalar[int](t, db, "SELECT executions FROM jobs WHERE id=?", id), 3)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE id=?", id), Reconciling)
}

func TestIntentAndLookupOnly(t *testing.T) {
	db, _ := fresh(t)
	ctx := t.Context()
	for _, phase := range []string{"intent", "sent", "received"} {
		id := queue(t, db, phase)
		sends := 0
		remoteID := "order-" + phase
		l := take(t, worker(db, success), id)
		must(t, l.start(ctx))
		j := l.work
		j.lease = l
		must(t, j.MarkExternal(ctx, remoteID))
		eq(t, j.MarkExternal(ctx, "second"), ErrConflict)
		if phase != "intent" {
			sends++
		}
		if phase == "received" {
			abort := errors.New("lost local confirmation")
			eq(t, l.finish(ctx, Outcome{Status: Succeeded, Apply: func(*gorm.DB) error { return abort }}), abort)
		}
		forceDue(t, db, id)
		run(t, worker(db, func(ctx context.Context, w Work) Outcome {
			if w.ExternalID == "" {
				sends++
			}
			eq(t, w.ExternalID, remoteID)
			eq(t, w.MarkExternal(ctx, "duplicate"), ErrConflict)
			if phase == "intent" {
				return Outcome{Status: Reconciling, Reason: "cannot_verify"}
			}
			return success(ctx, w)
		}), true)
		eq(t, l.finish(ctx, success(ctx, j)), ErrLease)
		run(t, worker(db, success), false)
		op, err := Lookup(db, sample(phase))
		must(t, err)
		if phase == "intent" {
			eq(t, op.Status, Reconciling)
			eq(t, sends, 0)
		} else {
			eq(t, op.Status, Succeeded)
			eq(t, sends, 1)
		}
		eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM job_attempts WHERE external_id=?", remoteID), 2)
		eq(t, scalar[int](t, db, "SELECT executions FROM jobs WHERE id=?", id), 1)
	}
}

func TestCancellationDeadlineAndPartial(t *testing.T) {
	db, _ := fresh(t)
	ctx := t.Context()
	w := worker(db, success)
	id := queue(t, db, "cancel")
	l := take(t, w, id)
	must(t, db.Transaction(func(tx *gorm.DB) error { return Cancel(tx, l.work.OperationID) }))
	eq(t, l.finish(ctx, success(ctx, l.work)), ErrLease)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE id=?", id), Cancelled)

	id = queue(t, db, "done")
	run(t, w, true)
	op, err := Lookup(db, sample("done"))
	must(t, err)
	must(t, db.Transaction(func(tx *gorm.DB) error { return Cancel(tx, op.ID) }))
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE id=?", id), Succeeded)

	// Commit waits on a locked business row until after the DB deadline.
	id = queue(t, db, "late")
	l = take(t, w, id)
	must(t, l.start(ctx))
	blocker := db.Begin()
	must(t, blocker.Error)
	defer blocker.Rollback()
	must(t, blocker.Exec("UPDATE effects SET n=3 WHERE name='done'").Error)
	must(t, db.Exec("UPDATE job_operations SET deadline="+clock+"+300000 WHERE id=?", l.work.OperationID).Error)
	entered := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		result <- l.finish(ctx, Outcome{Status: Succeeded, Apply: func(tx *gorm.DB) error {
			close(entered)
			return tx.Exec("UPDATE effects SET n=2 WHERE name='done'").Error
		}})
	}()
	select {
	case <-entered:
	case err = <-result:
		t.Fatalf("commit did not wait: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("timeout")
	}
	time.Sleep(350 * time.Millisecond)
	must(t, blocker.Rollback().Error)
	eq(t, <-result, ErrLease)
	eq(t, scalar[int](t, db, "SELECT n FROM effects WHERE name='done'"), 1)
	run(t, w, true)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE id=?", id), Expired)

	var batch Operation
	must(t, db.Transaction(func(tx *gorm.DB) error {
		var err error
		batch, _, err = Accept(tx, sample("batch"))
		if err != nil {
			return err
		}
		for _, item := range []string{"part1", "part2"} {
			if _, err = Enqueue(tx, batch.ID, Task{Kind: "check", Target: item}); err != nil {
				return err
			}
		}
		return nil
	}))
	run(t, w, true)
	must(t, db.Transaction(func(tx *gorm.DB) error { return Cancel(tx, batch.ID) }))
	eq(t, scalar[string](t, db, "SELECT status FROM job_operations WHERE id=?", batch.ID), Partial)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs WHERE operation_id=? AND status='succeeded'", batch.ID), 1)
}

func TestCapacityShutdownAndVersions(t *testing.T) {
	db, _ := fresh(t)
	must(t, db.Exec("INSERT INTO job_limits(kind,concurrency,paused) VALUES ('check',1,true)").Error)
	_, _, err := submit(db, sample("pause"), Task{Kind: "check"})
	eq(t, err, ErrPaused)
	_, err = Lookup(db, sample("pause"))
	eq(t, err, gorm.ErrRecordNotFound)
	_, _, err = submit(db, sample("other"), Task{Kind: "different", Format: 2})
	must(t, err)
	_, _, err = submit(db, sample("cleanup"), Task{Kind: "check", Durable: true})
	must(t, err)
	must(t, db.Exec("UPDATE job_limits SET paused=false WHERE kind='check'").Error)
	id := queue(t, db, "short")
	w := worker(db, success)
	l := take(t, w, id)
	run(t, w, false)
	must(t, db.Exec("UPDATE job_limits SET concurrency=1 WHERE kind=''").Error)
	w.Handle("different", 2, success)
	run(t, w, false)
	must(t, l.execute(t.Context()))
	run(t, w, true)
	run(t, w, true)
	run(t, w, false)

	entered := make(chan struct{})
	id = queue(t, db, "shutdown")
	stopping := worker(db, func(ctx context.Context, j Work) Outcome {
		close(entered)
		<-ctx.Done()
		return success(ctx, j)
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- stopping.Run(ctx) }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no work")
	}
	cancel()
	must(t, <-done)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE id=?", id), Running)
	forceDue(t, db, id)
	run(t, w, true)
	eq(t, scalar[string](t, db, "SELECT status FROM jobs WHERE id=?", id), Succeeded)
}

func TestHandlerPanicIsolation(t *testing.T) {
	db, _ := fresh(t)
	id := queue(t, db, "fault")
	queue(t, db, "healthy")
	ctx := t.Context()
	w := worker(db, func(ctx context.Context, j Work) Outcome {
		if j.ID != id {
			return success(ctx, j)
		}
		if j.Attempt == 1 {
			panic("synthetic")
		}
		if j.Attempt == 2 {
			return Outcome{Status: Succeeded, Apply: func(tx *gorm.DB) error {
				if err := tx.Exec("INSERT INTO effects(name) VALUES ('aborted')").Error; err != nil {
					return err
				}
				panic("synthetic")
			}}
		}
		return success(ctx, j)
	})
	for range 2 {
		_, err := w.RunJob(ctx, id)
		if !errors.Is(err, errHandlerPanic) {
			t.Fatalf("expected isolated panic, got %v", err)
		}
		forceDue(t, db, id)
	}
	run(t, w, true)
	run(t, w, true)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 2)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs WHERE status='succeeded'"), 2)
	w.Consume("notice", "done", 1, func(*gorm.DB, Event) error { panic("synthetic") })
	_, err := w.RunOnce(ctx)
	eq(t, err, errHandlerPanic)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts"), 0)
}
