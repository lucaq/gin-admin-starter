package jobs

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
)

type handlerKey struct {
	kind   string
	format int
}

type Worker struct {
	capabilities          []string
	timeout               time.Duration
	listener              listener
	db                    *gorm.DB
	id                    string
	leaseTime, poll, idle time.Duration
	slots                 chan struct{}
	handlers              map[handlerKey]Handler
	consumers             map[consumerKey]func(*gorm.DB, Event) error
	sequence              atomic.Uint64
}

func NewWorker(db *gorm.DB) *Worker {
	return &Worker{db: db, capabilities: []string{""}, timeout: 5 * time.Minute, id: newID("wrk_"), leaseTime: 30 * time.Second, poll: 500 * time.Millisecond, idle: 30 * time.Second,
		slots: make(chan struct{}, 2), handlers: make(map[handlerKey]Handler),
		consumers: make(map[consumerKey]func(*gorm.DB, Event) error)}
}

// Handle and Consume must finish registration before any runner starts.
func (w *Worker) Handle(kind string, format int, h Handler) {
	k := handlerKey{kind, format}
	if kind == "" || format < 1 || h == nil || w.handlers[k] != nil {
		panic("jobs: invalid or duplicate handler")
	}
	w.handlers[k] = h
}

// Run drains the writer before sleeping. Cancellation stops polling and
// signals handlers. Uncommitted work remains recoverable by lease expiry.
func (w *Worker) Run(ctx context.Context) error {
	return w.Drain(ctx, ctx)
}

// Drain stops claiming as soon as intake ends. In-flight jobs may finish
// until execution is cancelled. Event transactions roll back on intake stop.
func (w *Worker) Drain(ctx, execution context.Context) error {
	if !w.Registered() {
		return ErrInvalid
	}
	var wg sync.WaitGroup
	s := streamFor(w.db)
	l := &w.listener
	for range cap(w.slots) {
		wake := make(chan struct{}, 1)
		l.wake = append(l.wake, wake)
		wg.Go(func() {
			for ctx.Err() == nil {
				ran, err := w.run(ctx, execution, "")
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					// Avoid leaking an arbitrary handler/SQL error (or payload) to logs.
					slog.WarnContext(ctx, "worker cycle failed", "worker", w.id, "lease_lost", errors.Is(err, ErrLease))
				} else if ran {
					continue
				}
				delay := w.poll
				if err == nil && s != nil && !l.down.Load() {
					delay = w.nextCheck(ctx)
				}
				select {
				case <-wake:
				case <-ctx.Done():
					return
				case <-time.After(delay):
				}
			}
		})
	}
	if s != nil {
		wg.Go(func() { l.read(ctx, s, w.poll) })
	}
	wg.Go(func() { w.monitor(ctx) })
	wg.Wait()
	return nil
}

func (w *Worker) RunOnce(ctx context.Context) (bool, error) { return w.run(ctx, ctx, "") }

// RunJob lets an immediate post-commit attempt compete with background workers.
// It never bypasses backoff, format matching, lease or execution budgets.
func (w *Worker) RunJob(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, ErrInvalid
	}
	return w.run(ctx, ctx, id)
}

func (w *Worker) run(ctx, execution context.Context, id string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	select {
	case w.slots <- struct{}{}:
		defer func() { <-w.slots }()
	default:
		return false, nil
	}
	eventsFirst := id == "" && w.sequence.Add(1)%2 == 0
	if id == "" {
		if ran, err := w.expire(ctx); ran || err != nil {
			return ran, err
		}
		if eventsFirst {
			if ran, err := w.deliver(ctx); ran || err != nil {
				return ran, err
			}
		}
	}
	l, err := w.claim(ctx, id)
	if err != nil {
		return false, err
	}
	if l != nil {
		err := l.execute(execution)
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "job interrupted", "operation", l.work.OperationID, "job", l.work.ID, "generation", l.work.Generation, "handler_panic", errors.Is(err, errHandlerPanic))
		}
		return true, err
	}
	if id == "" && !eventsFirst {
		return w.deliver(ctx)
	}
	return false, nil
}

var errHandlerPanic = errors.New("jobs: handler panicked")

// Keep a broken handler from taking unrelated work down with it. The payload of
// a panic may contain private input. Roll back a failed Apply, and leave that
// lease for takeover through the normal durable budget / external intent path.
func invoke(fn func() error) (err error) {
	defer func() {
		if recover() != nil {
			err = errHandlerPanic
		}
	}()
	return fn()
}

func (l *lease) execute(ctx context.Context) error {
	if l.work.ExternalID == "" && !l.durable && l.work.Attempt >= 3 {
		return l.finish(ctx, Outcome{Status: Reconciling, Reason: "budget_exhausted"})
	}
	if err := l.start(ctx); err != nil {
		return err
	}
	child, cancel := context.WithTimeout(ctx, l.worker.timeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(l.worker.leaseTime / 3)
		defer ticker.Stop()
		for {
			select {
			case <-child.Done():
				done <- nil
				return
			case <-ticker.C:
				if err := l.renew(child); err != nil {
					cancel()
					done <- err
					return
				}
			}
		}
	}()
	work := l.work
	work.lease = l
	var outcome Outcome
	handlerErr := invoke(func() error {
		outcome = l.worker.handlers[handlerKey{work.Kind, l.format}](child, work)
		return nil
	})
	deadline, _ := child.Deadline()
	timedOut := !time.Now().Before(deadline) || errors.Is(child.Err(), context.DeadlineExceeded)
	cancel()
	if err := <-done; err != nil && !errors.Is(err, context.Canceled) && !timedOut {
		return err
	}
	if timedOut {
		return l.finish(ctx, Outcome{Status: Retry, Reason: "execution_timeout"})
	}
	if handlerErr != nil {
		return errors.Join(handlerErr, l.finish(ctx, Outcome{Status: Retry, Reason: "handler_panic"}))
	}
	return l.finish(ctx, outcome)
}

func (w *Worker) expire(ctx context.Context) (bool, error) {
	var id string
	err := w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		err := scanOne(tx.Raw(`SELECT id FROM job_operations WHERE finished_at IS NULL AND deadline<=`+clock+`
 ORDER BY deadline LIMIT 1 FOR UPDATE SKIP LOCKED`), &id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return terminate(tx, id, Expired)
	}, readCommitted)
	return id != "", err
}

func (w *Worker) monitor(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		var overdue, lost, checking, pending, stalled, oldest int64
		err := scanOne(w.db.WithContext(ctx).Raw(`SELECT
 (SELECT COUNT(*) FROM job_operations WHERE finished_at IS NULL AND deadline<=`+clock+`),
 (SELECT COUNT(*) FROM jobs WHERE status='running' AND ready_at<=`+clock+`),
 (SELECT COUNT(*) FROM jobs WHERE status='reconciling'),
 (SELECT COUNT(*) FROM event_deliveries WHERE ready_at IS NOT NULL),
 (SELECT COUNT(*) FROM event_deliveries WHERE reason='needs_review' OR ready_at<`+clock+`-60000000),
 COALESCE((SELECT (`+clock+`-MIN(ready_at)) DIV 1000000 FROM jobs WHERE ready_at<=`+clock+`),0)`), &overdue, &lost, &checking, &pending, &stalled, &oldest)
		if ctx.Err() != nil {
			return
		}
		level := slog.LevelInfo
		if err != nil || overdue+lost+checking+stalled > 0 || oldest > 60 {
			level = slog.LevelWarn
		}
		slog.Log(ctx, level, "worker heartbeat", "worker", w.id, "db_ok", err == nil, "expired", overdue, "lost", lost, "checking", checking, "deliveries", pending, "stalled", stalled, "oldest_due_seconds", oldest)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
