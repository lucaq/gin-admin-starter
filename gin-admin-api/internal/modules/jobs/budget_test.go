package jobs

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

// The old deadline passes while a renewal UPDATE is still uncommitted.
// A non-locking count alone sees the old expiry, allowing another claim.
func TestRenewAcrossOriginalExpiry(t *testing.T) {
	for _, kind := range []string{"", "check"} {
		t.Run("limit_"+kind, func(t *testing.T) {
			db, name := fresh(t)
			peer := openTest(t, name)
			must(t, db.Exec("INSERT INTO job_limits(kind,concurrency) VALUES(?,1) ON DUPLICATE KEY UPDATE concurrency=1", kind).Error)
			id := queue(t, db, "renew")
			other := queue(t, db, "other")
			w := worker(db, success)
			w.leaseTime = 500 * time.Millisecond
			l := take(t, w, id)
			w.leaseTime = 10 * time.Second
			updated, release := make(chan struct{}), make(chan struct{})
			must(t, db.Callback().Raw().After("gorm:raw").Register("hold-renewal", func(tx *gorm.DB) {
				if strings.Contains(tx.Statement.SQL.String(), "SET j.ready_at=") {
					close(updated)
					<-release
				}
			}))
			done := make(chan error, 1)
			go func() { done <- l.renew(t.Context()) }()
			select {
			case <-updated:
			case <-time.After(2 * time.Second):
				close(release)
				t.Fatal("renewal missing")
			}
			waitUntil(t, func() bool { return scalar[int](t, peer, "SELECT ready_at<="+clock+" FROM jobs WHERE id=?", id) == 1 })
			result := make(chan error, 1)
			go func() { _, err := worker(peer, success).claim(t.Context(), other); result <- err }()
			select {
			case err := <-result:
				close(release)
				must(t, <-done)
				must(t, err)
			case <-time.After(200 * time.Millisecond):
				close(release)
				must(t, <-done)
				must(t, <-result)
			}
			eq(t, scalar[int](t, peer, "SELECT COUNT(*) FROM jobs WHERE status='running' AND ready_at>"+clock), 1)
		})
	}
}

func TestSkipLockedBatch(t *testing.T) {
	db, name := fresh(t)
	peer := openTest(t, name)
	must(t, db.Transaction(func(tx *gorm.DB) error {
		op, _, err := Accept(tx, sample("batch"))
		if err != nil {
			return err
		}
		for i := range 20 {
			if _, err = Enqueue(tx, op.ID, Task{Kind: "check", Target: string(rune('a' + i))}); err != nil {
				return err
			}
		}
		return nil
	}))
	queue(t, db, "unrelated")
	batchID := scalar[string](t, db, "SELECT id FROM job_operations WHERE target='batch'")
	must(t, db.Transaction(func(tx *gorm.DB) error {
		var id string
		if err := scanOne(tx.Raw("SELECT id FROM job_operations WHERE id=? FOR UPDATE", batchID), &id); err != nil {
			return err
		}
		run(t, worker(peer, success), true)
		return nil
	}))
	eq(t, scalar[string](t, db, "SELECT name FROM effects"), "unrelated")
}

// An in-flight business write holds the operation row. Its sibling's
// renewal must release the shared budget while waiting for that row.
func TestRenewContention(t *testing.T) {
	db, name := fresh(t)
	renewDB, peer := openTest(t, name), openTest(t, name)
	id, other := queue(t, db, "blocked"), queue(t, db, "available")
	w := worker(renewDB, success)
	w.leaseTime = 6 * time.Second
	l := take(t, w, id)
	attempted := make(chan struct{})
	var once sync.Once
	must(t, renewDB.Callback().Row().After("gorm:row").Register("budget-observed", func(tx *gorm.DB) {
		if strings.Contains(tx.Statement.SQL.String(), "FOR SHARE") {
			once.Do(func() { close(attempted) })
		}
	}))
	done := make(chan error, 1)
	err := db.Transaction(func(tx *gorm.DB) error {
		var locked string
		if err := scanOne(tx.Raw("SELECT id FROM job_operations WHERE id=? FOR UPDATE", l.work.OperationID), &locked); err != nil {
			return err
		}
		go func() { done <- l.renew(t.Context()) }()
		select {
		case <-attempted:
		case <-time.After(time.Second):
			t.Fatal("renewal never locked budget")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
		defer cancel()
		next, err := worker(peer, success).claim(ctx, other)
		if err == nil && next == nil {
			t.Fatal("unrelated task not claimed")
		}
		return err
	})
	must(t, err)
	must(t, <-done)
}
