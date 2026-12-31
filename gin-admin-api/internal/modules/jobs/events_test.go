package jobs

import (
	"errors"
	"testing"

	"gorm.io/gorm"
)

func TestIndependentDeliveryAndLostAck(t *testing.T) {
	db, _ := fresh(t)
	queue(t, db, "fixed")
	w := worker(db, success)
	run(t, w, true)
	rejected := errors.New("notice failed")
	fail := true
	for _, name := range []string{"index", "notice"} {
		w.Consume(name, "done", 1, func(tx *gorm.DB, e Event) error {
			if err := tx.Exec("INSERT INTO effects(name) VALUES (?)", name).Error; err != nil {
				return err
			}
			if name == "notice" && fail {
				return rejected
			}
			return nil
		})
	}
	// Both consumers may be scheduled first. A failure affects one delivery.
	var failures int
	for range 2 {
		ran, err := w.RunOnce(t.Context())
		if errors.Is(err, rejected) {
			failures++
		} else {
			must(t, err)
		}
		eq(t, ran, true)
	}
	eq(t, failures, 1)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects WHERE name='notice'"), 0)
	eq(t, scalar[string](t, db, "SELECT consumer FROM event_receipts"), "index")
	fail = false
	// Force both deliveries to reappear, including the one with a receipt.
	must(t, db.Exec("UPDATE event_deliveries SET ready_at="+clock).Error)
	run(t, w, true)
	run(t, w, true)
	run(t, w, false)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM effects"), 3)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts"), 2)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_deliveries WHERE ready_at IS NOT NULL"), 0)
}

func TestRevisionGapVersionAndPoisonEvent(t *testing.T) {
	db, _ := fresh(t)
	op, _, err := submit(db, sample("revision"), Task{})
	must(t, err)
	w := NewWorker(db)
	must(t, db.Exec("INSERT INTO effects(name,n) VALUES ('origin',5),('copy',1)").Error)
	emit := func(rev uint64, format int) error {
		return db.Transaction(func(tx *gorm.DB) error {
			return Emit(tx, Event{OperationID: op.ID, Kind: "revision", Target: "doc", Revision: rev, Format: format, Consumers: []string{"copy"}})
		})
	}
	apply := func(tx *gorm.DB, e Event) error {
		var current uint64
		if err := scanOne(tx.Raw("SELECT n FROM effects WHERE name='copy' FOR UPDATE"), &current); err != nil {
			return err
		}
		if e.Revision <= current {
			return nil
		}
		next := e.Revision
		if next > current+1 {
			if err := scanOne(tx.Raw("SELECT n FROM effects WHERE name='origin'"), &next); err != nil {
				return err
			}
		}
		return tx.Exec("UPDATE effects SET n=? WHERE name='copy'", next).Error
	}
	w.Consume("copy", "revision", 1, apply)
	must(t, emit(4, 2))
	run(t, w, false)
	id := scalar[string](t, db, "SELECT id FROM outbox_events")
	must(t, emit(2, 1))
	run(t, w, true)
	eq(t, scalar[int](t, db, "SELECT n FROM effects WHERE name='copy'"), 2)
	w.Consume("copy", "revision", 2, apply)
	run(t, w, true)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts WHERE event_id=?", id), 1)
	eq(t, scalar[int](t, db, "SELECT n FROM effects WHERE name='copy'"), 5)
	must(t, emit(3, 1))
	run(t, w, true)
	eq(t, scalar[int](t, db, "SELECT n FROM effects WHERE name='copy'"), 5)
	if emit(3, 2) == nil {
		t.Fatal("same fact issued twice")
	}
	poison := errors.New("invalid revision")
	w.Consume("copy", "revision", 3, func(*gorm.DB, Event) error { return poison })
	must(t, emit(6, 3))
	for range 5 {
		must(t, db.Exec("UPDATE event_deliveries SET ready_at="+clock+" WHERE ready_at IS NOT NULL").Error)
		_, err = w.RunOnce(t.Context())
		eq(t, err, poison)
	}
	run(t, w, false)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_deliveries WHERE reason='needs_review' AND ready_at IS NULL"), 1)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM event_receipts"), 3)
}
