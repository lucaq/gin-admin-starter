package scheduler

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"sync/atomic"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
)

type scheduler struct {
	redis         *redis.Client
	key, dsn      string
	log           *slog.Logger
	ttl, interval time.Duration
	role          func(string)
}

const (
	schedulerTTL  = 9 * time.Second
	renewEvery    = 1500 * time.Millisecond
	electionRetry = time.Second
	checkTimeout  = 650 * time.Millisecond
	// Exceeds a full cycle, including both bounded checks. A fresh owner
	// must outwait any local proof still held by a disconnected predecessor.
	localTerm = 3500 * time.Millisecond
)

// Use the same command for acquisition and renewal. Otherwise a Redis
// account allowed SET but denied EVAL could acquire, fail verification and
// then lock out every scanner for the full TTL, indefinitely.
var keepScheduler = redis.NewScript(`
local current = redis.call("GET", KEYS[1])
if current == ARGV[1] then
    return redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
if not current and ARGV[3] == "1" then
    redis.call("SET", KEYS[1], ARGV[1], "PX", ARGV[2])
    return 1
end
return 0`)

var releaseScheduler = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
    return redis.call("DEL", KEYS[1])
end
return 0`)

// The same nonblocking writer lock protects both elected and degraded terms.
// Keep it on a private session, never in the business pool. Closing the session
// releases its locks even after an ambiguous reply. A suspended process also
// loses the session via the server's idle timeout.
const schedulerLock = "SHA2(CONCAT('gin:scheduler:',DATABASE()),256)"

func (s scheduler) acquire(ctx context.Context, db *sql.DB) (*sql.Conn, error) {
	bounded, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	c, err := db.Conn(bounded)
	if err != nil {
		return nil, err
	}
	if _, err = c.ExecContext(bounded, "SET SESSION wait_timeout=9"); err == nil {
		var acquired bool
		err = c.QueryRowContext(bounded, "SELECT GET_LOCK("+schedulerLock+",0)").Scan(&acquired)
		if err == nil && acquired {
			return c, nil
		}
	}
	_ = c.Close()
	return nil, err
}

func (s scheduler) run(ctx context.Context, tasks func(context.Context)) {
	db, err := sql.Open("mysql", s.dsn)
	if err != nil {
		s.log.Error("worker scheduler database unavailable")
		return
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	for ctx.Err() == nil {
		s.attempt(ctx, db, tasks)
		select {
		case <-ctx.Done():
			return
		case <-time.After(electionRetry):
		}
	}
}

// A negative decision is authoritative. On a script error only a proven
// foreign token vetoes the MySQL-guarded fallback. GET alone never grants
// leadership or authorizes a write. A healthy term cannot reclaim a lost key.
func (s scheduler) elect(ctx context.Context, token string, mayAcquire bool) (bool, error) {
	bounded, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	grant, err := keepScheduler.Run(bounded, s.redis, []string{s.key}, token, s.ttl.Milliseconds(), mayAcquire).Int()
	if err == nil {
		return grant == 1, nil
	}
	if bounded.Err() == nil {
		current, readErr := s.redis.Get(bounded, s.key).Result()
		if readErr == nil && current != token {
			return false, nil
		}
	}
	return false, err
}

func (s scheduler) release(token string) {
	bounded, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	_ = releaseScheduler.Run(bounded, s.redis, []string{s.key}, token).Err()
}

// A stopped process can resume a due scan before its renewal goroutine
// runs. Check the local monotonic budget at every batch boundary too.
type termContext struct {
	context.Context
	cancel  context.CancelFunc
	renewed atomic.Pointer[time.Time]
	owner   uint64
}

func (t *termContext) Err() error {
	if time.Since(*t.renewed.Load()) >= localTerm {
		t.cancel()
	}
	return t.Context.Err()
}

func (s scheduler) attempt(ctx context.Context, db *sql.DB, tasks func(context.Context)) {
	// Keep healthy followers off the writer. A miss permits contention,
	// not a grant. Only the lock holder may put a token in an empty key:
	// a recovering peer must not fence the active MySQL-only scanner.
	bounded, stop := context.WithTimeout(ctx, checkTimeout)
	exists, err := s.redis.Exists(bounded, s.key).Result()
	stop()
	if ctx.Err() != nil || (err == nil && exists != 0) {
		return
	}
	conn, err := s.acquire(ctx, db)
	if err != nil {
		s.log.Warn("worker scheduler lock unavailable")
		return
	}
	if conn == nil {
		return
	}
	defer conn.Close()
	token := rand.Text()
	start := time.Now()
	elected, err := s.elect(ctx, token, true)
	if err == nil && !elected {
		return
	}
	defer s.release(token)
	if ctx.Err() != nil || time.Since(start) >= s.ttl {
		return
	}
	// KILL CONNECTION releases GET_LOCK immediately without stopping the
	// old process. Both directions of a Redis partition must observe this
	// grace period, then verify both authorities again before the first scan.
	select {
	case <-ctx.Done():
		return
	case <-time.After(localTerm):
	}
	if time.Since(start) >= s.ttl {
		return
	}
	start = time.Now()
	if !s.verify(ctx, conn, token, &elected) || time.Since(start) >= localTerm {
		return
	}
	s.log.Info("worker scheduler started", "degraded", !elected)
	child, cancel := context.WithCancel(ctx)
	term := &termContext{Context: child, cancel: cancel}
	check, finish := context.WithTimeout(child, checkTimeout)
	err = conn.QueryRowContext(check, "SELECT CONNECTION_ID()").Scan(&term.owner)
	finish()
	if err != nil || time.Since(start) >= localTerm {
		cancel()
		return
	}
	term.renewed.Store(&start)
	if s.role != nil {
		defer s.role("follower")
		s.updateRole(elected)
	}
	done := make(chan struct{})
	go func() { defer close(done); tasks(term) }()
	defer func() {
		cancel()
		<-done
		s.log.Info("worker scheduler stopped")
	}()
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-child.Done():
			return
		case <-done:
			return
		case <-ticker.C:
		}
		next := time.Now()
		if term.Err() != nil || !s.verify(child, conn, token, &elected) || term.Err() != nil {
			return
		}
		term.renewed.Store(&next)
		if s.role != nil {
			s.updateRole(elected)
		}
	}
}

func (s scheduler) verify(ctx context.Context, conn *sql.Conn, token string, elected *bool) bool {
	if !sessionHeld(ctx, conn) {
		return false
	}
	granted, err := s.elect(ctx, token, !*elected)
	if err == nil && !granted {
		return false
	}
	if granted != *elected {
		if s.role != nil && *elected {
			s.updateRole(granted)
		}
		s.log.Info("worker scheduler Redis mode changed", "degraded", !granted)
	}
	*elected = granted
	return ctx.Err() == nil
}

func sessionHeld(ctx context.Context, conn *sql.Conn) bool {
	bounded, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	var held bool
	return conn.QueryRowContext(bounded, "SELECT IS_USED_LOCK("+schedulerLock+")=CONNECTION_ID()").Scan(&held) == nil && held
}

func (s scheduler) updateRole(ok bool) {
	if ok {
		s.role("leader")
	} else {
		s.role("degraded")
	}
}
