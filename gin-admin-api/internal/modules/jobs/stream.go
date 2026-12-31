package jobs

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// The DB handle is shared by the admitting services and immediate runners.
// Associate notifications with that writer, never a process-global singleton.
type stream struct {
	client *redis.Client
	key    string
}

const streamPlugin = "jobs.wakeup"

func (s *stream) Name() string { return streamPlugin }

func (s *stream) Initialize(*gorm.DB) error { return nil }

// BindStream is called once before sharing the DB with any API or Worker.
func BindStream(db *gorm.DB, client *redis.Client, prefix string) error {
	return db.Use(&stream{client, prefix + "jobs:wakeup"})
}

func streamFor(db *gorm.DB) *stream {
	s, _ := db.Plugins[streamPlugin].(*stream)
	return s
}

type wakeKey struct{}

// Transaction wraps the outer business transaction. A batch needs just one
// hint, and a rolled-back transaction needs none. Never turn a lost hint into
// an admission failure or replay an ambiguous commit.
func Transaction(db *gorm.DB, fn func(*gorm.DB) error, opts ...*sql.TxOptions) error {
	s := streamFor(db)
	if s == nil {
		return db.Transaction(fn, opts...)
	}
	var wake bool
	ctx := context.WithValue(db.Statement.Context, wakeKey{}, &wake)
	err := db.WithContext(ctx).Transaction(fn, opts...)
	if err == nil && wake {
		if requireTx(db) == nil {
			notifyAfterCommit(db)
			return nil
		}
		bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), 200*time.Millisecond)
		defer cancel()
		if s.client.XAdd(bounded, &redis.XAddArgs{Stream: s.key, MaxLen: 256, Approx: true, Values: []any{"wake", "1"}}).Err() != nil {
			slog.WarnContext(ctx, "job notification unavailable")
		}
	}
	return err
}

func notifyAfterCommit(tx *gorm.DB) {
	if wake, ok := tx.Statement.Context.Value(wakeKey{}).(*bool); ok {
		*wake = true
	}
}

// One blocking reader per instance. Independent cursors broadcast to every
// capable worker, including those with different handler formats. Reading the
// bounded backlog also closes the startup scan / first XREAD race.
type listener struct {
	wake []chan struct{}
	down atomic.Bool
}

// A read-only replica or a node refusing writes under memory pressure
// may keep answering XREAD successfully. Probe XADD itself on a separate
// one-entry key. Never wake the business stream or include payloads.
func (s *stream) probe(ctx context.Context) error {
	bounded, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	key := s.key + ":probe"
	_, err := s.client.Pipelined(bounded, func(p redis.Pipeliner) error {
		p.XAdd(bounded, &redis.XAddArgs{Stream: key, MaxLen: 1, Values: []any{"ok", "1"}})
		p.Expire(bounded, key, 10*time.Second)
		return nil
	})
	return err
}

func (l *listener) read(ctx context.Context, s *stream, poll time.Duration) {
	cursor := "0-0"
	var probeAt time.Time
	for ctx.Err() == nil {
		var err error
		var streams []redis.XStream
		if time.Now().After(probeAt) {
			err = s.probe(ctx)
			if err == nil {
				probeAt = time.Now().Add(2 * time.Second)
			}
		}
		if err == nil {
			bounded, cancel := context.WithTimeout(ctx, 2*time.Second)
			streams, err = s.client.XRead(bounded, &redis.XReadArgs{Streams: []string{s.key, cursor}, Block: time.Second}).Result()
			cancel()
		}
		if ctx.Err() != nil {
			return
		}
		down := err != nil && !errors.Is(err, redis.Nil)
		changed := l.down.Swap(down) != down
		if changed {
			slog.InfoContext(ctx, "job wakeup mode changed", "polling", down)
		}
		for _, batch := range streams {
			for _, msg := range batch.Messages {
				cursor = msg.ID
			}
		}
		if changed || len(streams) > 0 {
			for _, wake := range l.wake {
				select {
				case wake <- struct{}{}:
				default:
				}
			}
		}
		if down {
			cursor = "0-0"
			probeAt = time.Time{}
			select {
			case <-ctx.Done():
				return
			case <-time.After(poll):
			}
		}
	}
}

// Schedule against the writer's clock, including work whose execution lease
// will expire. Ready rows may be locked or capacity constrained, so back off
// briefly instead of spinning. Unknown formats must not force constant polls.
func (w *Worker) nextCheck(ctx context.Context) time.Duration {
	queries := []string{"SELECT MIN(deadline) AS due FROM job_operations WHERE finished_at IS NULL AND deadline IS NOT NULL"}
	var args []any
	if len(w.handlers) > 0 {
		queries = append(queries, "SELECT MIN(ready_at) FROM jobs WHERE (kind,format,capability) IN ? AND ready_at IS NOT NULL")
		args = append(args, w.jobFormats())
	}
	if len(w.consumers) > 0 {
		queries = append(queries, "SELECT MIN(d.ready_at) FROM event_deliveries d JOIN outbox_events e ON d.event_id=e.id WHERE (d.consumer,e.kind,e.format) IN ? AND d.ready_at IS NOT NULL")
		args = append(args, w.eventFormats())
	}
	var delay sql.NullInt64
	start := time.Now()
	q := "SELECT MIN(due)-" + clock + " FROM (" + strings.Join(queries, " UNION ALL ") + ") schedule"
	if err := scanOne(w.db.WithContext(ctx).Raw(q, args...), &delay); err != nil {
		return w.poll
	}
	if !delay.Valid || delay.Int64 >= w.idle.Microseconds() {
		return w.idle
	}
	if delay.Int64 <= 0 {
		return w.poll
	}
	return max(time.Millisecond, time.Duration(delay.Int64)*time.Microsecond-time.Since(start))
}
