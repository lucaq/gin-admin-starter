package jobs

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestQueueSubmitScopeAndTimeout(t *testing.T) {
	db, _ := fresh(t)
	ctx := t.Context()
	r := sample("scoped")
	task := Task{Kind: "check", Capability: "store:a"}
	_, _, err := NewQueue(db, false).Submit(ctx, r, task)
	eq(t, err, ErrDisabled)
	q := NewQueue(db, true)
	op, created, err := q.Submit(ctx, r, task)
	must(t, err)
	eq(t, created, true)
	second, created, err := q.Submit(ctx, r, task)
	must(t, err)
	eq(t, created, false)
	eq(t, second.ID, op.ID)
	_, _, err = q.Submit(ctx, r, Task{Kind: "check"})
	eq(t, err, ErrConflict)
	run(t, worker(db, success), false)
	w := worker(db, func(ctx context.Context, w Work) Outcome {
		eq(t, w.Capability, "store:a")
		<-ctx.Done()
		return success(ctx, w)
	})
	w.capabilities = append(w.capabilities, "store:a")
	w.timeout = 25 * time.Millisecond
	run(t, w, true)
	eq(t, scalar[int](t, db, "SELECT count(*) FROM effects"), 0)
	eq(t, scalar[string](t, db, "SELECT reason FROM jobs"), "execution_timeout")
	actual, err := q.Lookup(ctx, r, task)
	must(t, err)
	eq(t, actual.Status, Retry)
}

func TestDownstreamRollbackAndRecovery(t *testing.T) {
	db, _ := fresh(t)
	queue(t, db, "source")
	run(t, worker(db, success), true)
	w := NewWorker(db)
	failed := errors.New("synthetic")
	w.Consume("index", "done", 1, func(tx *gorm.DB, e Event) error {
		op, _, err := Accept(tx, sample("child"))
		if err != nil {
			return err
		}
		if _, err = Enqueue(tx, op.ID, Task{Target: "child", Kind: "check"}); err != nil {
			return err
		}
		return failed
	})
	_, err := w.RunOnce(t.Context())
	eq(t, err, failed)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 1)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts"), 0)
	must(t, db.Exec("UPDATE event_deliveries SET ready_at=0").Error)
	failed = nil
	run(t, w, true)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 2)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts"), 1)
}

func TestDrainAndUnknownExternal(t *testing.T) {
	for _, stopEarly := range []bool{false, true} {
		db, _ := fresh(t)
		id := queue(t, db, "drain")
		intake, stopIntake := context.WithCancel(t.Context())
		execution, stopExecution := context.WithCancel(t.Context())
		entered, release := make(chan struct{}), make(chan struct{})
		w := worker(db, func(ctx context.Context, j Work) Outcome {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
			}
			return success(ctx, j)
		})
		w.slots = make(chan struct{}, 1)
		done := make(chan error, 1)
		go func() { done <- w.Drain(intake, execution) }()
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("no handler")
		}
		stopIntake()
		if stopEarly {
			stopExecution()
		} else {
			close(release)
		}
		must(t, <-done)
		stopExecution()
		if stopEarly {
			eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 0)
			forceDue(t, db, id)
			run(t, worker(db, success), true)
		}
		eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 1)
	}
	db, _ := fresh(t)
	id := queue(t, db, "unknown")
	l := take(t, worker(db, success), id)
	must(t, l.start(t.Context()))
	j := l.work
	j.lease = l
	forceDue(t, db, id)
	eq(t, j.MarkExternal(t.Context(), "not-sent"), ErrLease)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs WHERE external_id IS NOT NULL"), 0)
}

func TestExternalIntentStillNeedsReview(t *testing.T) {
	for _, expired := range []bool{false, true} {
		db, _ := fresh(t)
		r := sample("pending")
		id := queue(t, db, r.Key)
		l := take(t, worker(db, success), id)
		must(t, l.start(t.Context()))
		j := l.work
		j.lease = l
		must(t, j.MarkExternal(t.Context(), "outgoing"))
		if expired {
			must(t, db.Exec("UPDATE job_operations SET deadline="+clock).Error)
		}
		must(t, db.Transaction(func(tx *gorm.DB) error { return Cancel(tx, l.work.OperationID) }))
		review, err := DeliveryNeedsReview(db, Event{}, "consumer", r)
		must(t, err)
		eq(t, review, true)
		eq(t, l.finish(t.Context(), success(t.Context(), j)), ErrLease)
		run(t, worker(db, success), false)
	}
}

func TestConsumerDisconnect(t *testing.T) {
	db, name := fresh(t)
	peer := openTest(t, name)
	queue(t, db, "source")
	run(t, worker(db, success), true)
	w := NewWorker(db)
	first := true
	w.Consume("index", "done", 1, func(tx *gorm.DB, e Event) error {
		op, _, err := Accept(tx, sample("child"))
		if err != nil {
			return err
		}
		if _, err = Enqueue(tx, op.ID, Task{Kind: "check", Target: "child"}); err != nil {
			return err
		}
		if first {
			first = false
			id := scalar[int](t, tx, "SELECT CONNECTION_ID()")
			return peer.Exec(fmt.Sprintf("KILL CONNECTION %d", id)).Error
		}
		return nil
	})
	if _, err := w.RunOnce(t.Context()); err == nil {
		t.Fatal("unexpected commit")
	}
	eq(t, scalar[int](t, peer, "SELECT COUNT(*) FROM jobs"), 1)
	eq(t, scalar[int](t, peer, "SELECT COUNT(*) FROM event_receipts"), 0)
	run(t, w, true)
	eq(t, scalar[int](t, peer, "SELECT COUNT(*) FROM jobs"), 2)
	eq(t, scalar[int](t, peer, "SELECT COUNT(*) FROM event_receipts"), 1)
}
