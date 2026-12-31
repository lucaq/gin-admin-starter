package jobs

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"
)

// Only the owning module knows which different keys identify the same fixed
// input. This test-only object also models visibility and optimistic revision.
func TestBusinessUniquenessRevisionAndRevocation(t *testing.T) {
	db, name := fresh(t)
	second := openTest(t, name)
	must(t, db.Exec(`CREATE TABLE samples (
 id VARCHAR(40) PRIMARY KEY, owner VARCHAR(40), visible BOOLEAN,
 revision INT, operation_id VARCHAR(40) NOT NULL DEFAULT '')`).Error)
	must(t, db.Exec("INSERT INTO samples(id,owner,visible,revision) VALUES ('first','123',1,1),('another','123',1,1)").Error)
	conflict := errors.New("stale revision")
	check := func(tx *gorm.DB, r Request) (string, int, error) {
		var id string
		var revision int
		if r.Domain != "member" {
			return "", 0, gorm.ErrRecordNotFound
		}
		err := scanOne(tx.Raw("SELECT operation_id,revision FROM samples WHERE id=? AND owner=? AND visible FOR UPDATE", r.Target, r.Subject), &id, &revision)
		if err != nil {
			return "", 0, gorm.ErrRecordNotFound
		}
		return id, revision, nil
	}
	accept := func(db *gorm.DB, r Request) (Operation, error) {
		var op Operation
		err := db.Transaction(func(tx *gorm.DB) error {
			previous, revision, err := check(tx, r)
			if err != nil {
				return err
			}
			op, err = Lookup(tx, r)
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if revision != 1 {
				return conflict
			}
			if previous != "" {
				op, err = Status(tx, r.Domain, r.Subject, previous)
				return err
			}
			op, _, err = Accept(tx, r)
			if err != nil {
				return err
			}
			if err = tx.Exec("UPDATE samples SET operation_id=? WHERE id=?", op.ID, r.Target).Error; err != nil {
				return err
			}
			_, err = Enqueue(tx, op.ID, Task{Kind: "check", Target: r.Target, Version: r.Version})
			return err
		})
		return op, err
	}
	a := sample("first")
	b := a
	b.Key = "new-key"
	type response struct {
		op  Operation
		err error
	}
	results := make(chan response, 2)
	for conn, req := range map[*gorm.DB]Request{db: a, second: b} {
		go func() { o, err := accept(conn, req); results <- response{o, err} }()
	}
	x, y := <-results, <-results
	must(t, x.err)
	must(t, y.err)
	eq(t, x.op.ID, y.op.ID)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 1)
	if _, err := Lookup(db, a); errors.Is(err, gorm.ErrRecordNotFound) {
		a = b
	}
	w := worker(db, func(ctx context.Context, job Work) Outcome {
		return Outcome{Status: Succeeded, Result: "private", Apply: func(tx *gorm.DB) error {
			res := tx.Exec("UPDATE samples SET revision=2 WHERE id=? AND visible AND revision=1 AND operation_id=?", job.Target, job.OperationID)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return ErrLease
			}
			return nil
		}}
	})
	run(t, w, true)
	original, err := accept(second, a)
	must(t, err)
	eq(t, original.Result, "private")
	old := a
	old.Key = "stale"
	_, err = accept(second, old)
	eq(t, err, conflict)
	_, err = accept(second, sample("another"))
	must(t, err)
	l := take(t, w, "")
	must(t, db.Exec("UPDATE samples SET visible=false").Error)
	eq(t, l.execute(t.Context()), ErrLease)
	eq(t, scalar[int](t, db, "SELECT revision FROM samples WHERE id='another'"), 1)
	hidden, err := accept(second, a)
	eq(t, err, gorm.ErrRecordNotFound)
	eq(t, hidden.ID, "")
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 2)
}
