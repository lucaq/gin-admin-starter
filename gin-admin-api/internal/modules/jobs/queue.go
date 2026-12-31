package jobs

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
)

var ErrDisabled = errors.New("jobs: disabled")

// Queue owns the application's write boundary. Reuse the transaction passed
// to the callback for domain writes and all lower-level queue operations.
type Queue struct{ db *gorm.DB }

func NewQueue(db *gorm.DB, enabled bool) Queue {
	if !enabled {
		return Queue{}
	}
	return Queue{db: db}
}

func (q Queue) Transaction(ctx context.Context, fn func(*gorm.DB) error) error {
	if q.db == nil {
		return ErrDisabled
	}
	return Transaction(q.db.WithContext(ctx), fn)
}

// SingleRequest includes scheduling and routing in the idempotency fingerprint.
// Use the same absolute availability time on every retry.
func SingleRequest(r Request, task Task) Request {
	if task.Format == 0 {
		task.Format = 1
	}
	if task.Target == "" {
		task.Target = r.Target
	}
	if task.Version == "" {
		task.Version = r.Version
	}
	r.Params = []any{r.Params, task.Kind, task.Format, task.Target, task.Version, task.Capability, task.Durable, micros(task.AvailableAt)}
	return r
}

func (q Queue) Submit(ctx context.Context, r Request, task Task) (Operation, bool, error) {
	var op Operation
	var created bool
	err := q.Transaction(ctx, func(tx *gorm.DB) error {
		var err error
		op, created, err = Accept(tx, SingleRequest(r, task))
		if err != nil || !created {
			return err
		}
		if task.Target == "" {
			task.Target = r.Target
		}
		if task.Version == "" {
			task.Version = r.Version
		}
		_, err = Enqueue(tx, op.ID, task)
		return err
	})
	if err != nil {
		return Operation{}, false, err
	}
	return op, created, nil
}

func (q Queue) Lookup(ctx context.Context, r Request, task Task) (Operation, error) {
	if q.db == nil {
		return Operation{}, ErrDisabled
	}
	return Lookup(q.db.WithContext(ctx), SingleRequest(r, task))
}

type Options struct {
	Concurrency                int
	Lease, Poll, Idle, Timeout time.Duration
	Capabilities               []string
}

func NewConfiguredWorker(db *gorm.DB, o Options) (*Worker, error) {
	if db == nil || o.Concurrency < 1 || o.Concurrency > 1024 || o.Poll <= 0 || o.Idle < o.Poll || o.Lease < 30*time.Millisecond || o.Timeout <= 0 {
		return nil, ErrInvalid
	}
	w := NewWorker(db)
	w.leaseTime, w.idle, w.poll, w.timeout = o.Lease, o.Idle, o.Poll, o.Timeout
	w.slots = make(chan struct{}, o.Concurrency)
	w.capabilities = append(w.capabilities, o.Capabilities...)
	return w, nil
}

func (w *Worker) ID() string { return w.id }

func (w *Worker) Registered() bool { return len(w.handlers)+len(w.consumers) > 0 }

func (w *Worker) Stats() (int, string) {
	if streamFor(w.db) == nil || w.listener.down.Load() {
		return len(w.slots), "poll"
	}
	return len(w.slots), "stream"
}
