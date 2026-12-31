package jobs

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"time"

	"gorm.io/gorm"
)

type Work struct {
	ID, OperationID, Kind, Target, Version, Capability string
	Generation                                         uint64
	Attempt                                            int
	ExternalID                                         string
	lease                                              *lease
}

type lease struct {
	worker  *Worker
	work    Work
	format  int
	durable bool
}

type Outcome struct {
	Status, Result, Reason string
	// Apply runs inside the final guarded transaction. Revalidate and lock
	// business state here, and include any corresponding outbox events.
	Apply func(tx *gorm.DB) error
	// ApplySuccess replaces Apply for a provisional success. A nonempty
	// rejection reason commits the business writes as Failed, without a
	// success result. An error always rolls back the entire transaction.
	ApplySuccess func(tx *gorm.DB) (rejection string, err error)
	RetryAfter   time.Duration
}

type Handler func(context.Context, Work) Outcome

var readCommitted = &sql.TxOptions{Isolation: sql.LevelReadCommitted}

// Claims take the budget lock exclusively. Renewals share it until commit
// so a count cannot observe a superseded deadline during a renewal.
func (w *Worker) claim(ctx context.Context, id string) (*lease, error) {
	if len(w.handlers) == 0 {
		return nil, nil
	}
	var found *lease
	err := w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var capacity int64
		if err := scanOne(tx.Raw("SELECT concurrency FROM job_limits WHERE kind='' FOR UPDATE"), &capacity); err != nil {
			return err
		}
		var running int
		if err := scanOne(tx.Raw("SELECT COUNT(*) FROM jobs WHERE status='running' AND ready_at>"+clock), &running); err != nil {
			return err
		}
		if int64(running) >= capacity {
			return nil
		}
		formats := w.jobFormats()
		q := `SELECT j.id,j.operation_id FROM jobs j JOIN job_operations o ON o.id=j.operation_id AND o.finished_at IS NULL
 WHERE (j.kind,j.format,j.capability) IN ? AND j.ready_at<=` + clock + `
 AND NOT EXISTS (SELECT 1 FROM job_limits l WHERE l.kind=j.kind AND l.concurrency<=
 (SELECT COUNT(*) FROM jobs a WHERE a.kind=j.kind AND a.status='running' AND a.ready_at>` + clock + `))`
		args := []any{formats}
		if id != "" {
			q += " AND j.id=?"
			args = append(args, id)
		}
		var candidates []struct{ ID, OperationID string }
		if err := tx.Raw(q+" ORDER BY j.ready_at,j.id LIMIT 1 FOR UPDATE OF o SKIP LOCKED", args...).Scan(&candidates).Error; err != nil {
			return err
		}
		for _, c := range candidates {
			l := &lease{worker: w}
			j := &l.work
			err := scanOne(tx.Raw(`SELECT id,operation_id,kind,format,target,version,capability,generation,executions,durable,COALESCE(external_id,'')
 FROM jobs WHERE id=? AND ready_at<=`+clock+` FOR UPDATE`, c.ID), &j.ID, &j.OperationID, &j.Kind, &l.format, &j.Target, &j.Version, &j.Capability, &j.Generation, &j.Attempt, &l.durable, &j.ExternalID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			claim := "first"
			if j.Generation > 0 {
				claim = "retry"
			}
			if j.ExternalID != "" {
				claim = "lookup"
			}
			lost := tx.Exec("UPDATE job_attempts SET outcome='lost',finished_at="+clock+" WHERE job_id=? AND generation=? AND finished_at IS NULL", j.ID, j.Generation)
			if lost.Error != nil {
				return lost.Error
			}
			if lost.RowsAffected > 0 {
				claim = "takeover"
			}
			j.Generation++
			res := tx.Exec(`UPDATE jobs j JOIN job_operations o ON o.id=j.operation_id
 SET j.holder=?,j.generation=?,j.status='running',j.changed_at=`+clock+`,j.ready_at=`+clock+`+?,
 o.status=IF(j.external_id IS NULL,'running','reconciling')
 WHERE j.id=? AND (o.deadline IS NULL OR o.deadline>`+clock+`)`, w.id, j.Generation, w.leaseTime.Microseconds(), j.ID)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return terminate(tx, j.OperationID, Expired)
			}
			err = tx.Exec(`INSERT INTO job_attempts(job_id,generation,holder,started_at,external_id,outcome,claim_reason)
 SELECT id,generation,holder,`+clock+`,external_id,IF(external_id IS NULL,'claimed','checking'),? FROM jobs WHERE id=?`, claim, j.ID).Error
			if err != nil {
				return err
			}
			found = l
			break
		}
		return nil
	}, readCommitted)
	if err != nil {
		return nil, err
	}
	return found, nil
}

const joinOperation = "jobs j JOIN job_operations o ON o.id=j.operation_id"
const guard = `
 WHERE j.id=? AND j.holder=? AND j.generation=? AND j.status='running'
 AND j.ready_at>` + clock + ` AND (o.deadline IS NULL OR o.deadline>` + clock + `) AND o.finished_at IS NULL`

func (l *lease) args() []any { return []any{l.work.ID, l.worker.id, l.work.Generation} }

// Lock in operation -> job order, then take a fresh DB timestamp. The guard is
// evaluated again by the final write even if Apply had to wait on a domain lock.
func (l *lease) hold(ctx context.Context, fn func(*gorm.DB, string) error) error {
	return l.guarded(ctx, false, fn)
}

var errRenewBusy = errors.New("jobs: renewal row busy")

func (l *lease) guarded(ctx context.Context, renewing bool, fn func(*gorm.DB, string) error) error {
	return Transaction(l.worker.db.WithContext(ctx), func(tx *gorm.DB) error {
		suffix := " FOR UPDATE"
		if renewing {
			// Never queue behind a business write while holding the shared budget.
			suffix += " SKIP LOCKED"
			var total int
			if err := scanOne(tx.Raw("SELECT concurrency FROM job_limits WHERE kind='' FOR SHARE"), &total); err != nil {
				return err
			}
		}
		var id, external string
		lock := func(query, key string) error {
			err := scanOne(tx.Raw(query+suffix, key), &id)
			if renewing && errors.Is(err, sql.ErrNoRows) {
				return errRenewBusy
			}
			return err
		}
		if err := lock("SELECT id FROM job_operations WHERE id=?", l.work.OperationID); err != nil {
			return err
		}
		if err := lock("SELECT id FROM jobs WHERE id=?", l.work.ID); err != nil {
			return err
		}
		err := scanOne(tx.Raw("SELECT COALESCE(j.external_id,'') FROM "+joinOperation+guard, l.args()...), &external)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrLease
		}
		if err != nil {
			return err
		}
		return fn(tx, external)
	}, readCommitted)
}

func (l *lease) update(tx *gorm.DB, set string, args ...any) error {
	query := "UPDATE " + joinOperation + " SET " + set + guard
	res := tx.Exec(query, append(args, l.args()...)...)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLease
	}
	return nil
}

func (l *lease) renew(ctx context.Context) error {
	deadline := time.Now().Add(l.worker.leaseTime / 3)
	for {
		err := l.guarded(ctx, true, func(tx *gorm.DB, _ string) error {
			return l.update(tx, "j.ready_at="+clock+"+?", l.worker.leaseTime.Microseconds())
		})
		if !errors.Is(err, errRenewBusy) {
			return err
		}
		if !time.Now().Before(deadline) {
			return ErrLease
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(25*time.Millisecond, l.worker.leaseTime/12)):
		}
	}
}

func (l *lease) start(ctx context.Context) error {
	err := l.hold(ctx, func(tx *gorm.DB, external string) error {
		if external != "" {
			return nil
		}
		res := tx.Exec(`UPDATE job_attempts SET execution_at=`+clock+`,outcome='executing'
 WHERE job_id=? AND generation=? AND execution_at IS NULL`, l.work.ID, l.work.Generation)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrLease
		}
		return l.update(tx, "j.executions=j.executions+1")
	})
	if err == nil && l.work.ExternalID == "" {
		l.work.Attempt++
	}
	return err
}

// MarkExternal commits the intent before sending. ExternalID on any later
// attempt forces lookup of the same order and disallows a second intent.
func (w Work) MarkExternal(ctx context.Context, externalID string) error {
	if externalID == "" || w.lease == nil {
		return ErrInvalid
	}
	l := w.lease
	return l.hold(ctx, func(tx *gorm.DB, external string) error {
		if external != "" {
			return ErrConflict
		}
		if err := tx.Exec("UPDATE job_attempts SET external_id=?,intent_at="+clock+",outcome='sending' WHERE job_id=? AND generation=?", externalID, l.work.ID, l.work.Generation).Error; err != nil {
			return err
		}
		return l.update(tx, "j.external_id=?", externalID)
	})
}

func retryDelay(attempt int) time.Duration {
	base := 2 * time.Second
	if attempt > 1 {
		base = 10 * time.Second
	}
	return base + rand.N(base/5)
}

func (l *lease) finish(ctx context.Context, o Outcome) error {
	return l.hold(ctx, func(tx *gorm.DB, external string) error {
		j := l.work
		var next any
		switch o.Status {
		case Succeeded, Failed, Cancelled:
		case Retry:
			if o.RetryAfter <= 0 {
				o.RetryAfter = retryDelay(j.Attempt)
			}
			if external != "" {
				o.Status = Reconciling
			} else if !l.durable && j.Attempt >= 3 {
				o.Status = Reconciling
				o.RetryAfter = 0
			}
			if o.RetryAfter > 0 {
				next = o.RetryAfter.Microseconds()
			}
		case Reconciling:
			if external != "" && o.RetryAfter > 0 {
				next = o.RetryAfter.Microseconds()
			}
		default:
			return ErrInvalid
		}
		if o.ApplySuccess != nil {
			if o.Status != Succeeded || o.Apply != nil {
				return ErrInvalid
			}
			var rejection string
			if err := invoke(func() error {
				var err error
				rejection, err = o.ApplySuccess(tx)
				return err
			}); err != nil {
				return err
			}
			if rejection != "" {
				o.Status, o.Reason, o.Result = Failed, rejection, ""
			}
		} else if o.Apply != nil {
			if err := invoke(func() error { return o.Apply(tx) }); err != nil {
				return err
			}
		}
		if err := tx.Exec("UPDATE job_attempts SET outcome=?,reason=?,finished_at="+clock+" WHERE job_id=? AND generation=?", o.Status, o.Reason, j.ID, j.Generation).Error; err != nil {
			return err
		}
		if err := l.update(tx, "j.changed_at="+clock+",j.finished_at=IF(? IN ('failed','succeeded','cancelled'),"+clock+",NULL),j.status=?,j.result=?,j.reason=?,j.ready_at="+clock+"+?,j.holder=''", o.Status, o.Status, o.Result, o.Reason, next); err != nil {
			return err
		}
		if next != nil {
			notifyAfterCommit(tx)
		}
		return summarize(tx, j.OperationID)
	})
}

// Serialize sibling completions with the operation lock. A batch has one
// aggregate state, but each item retains its own result reference.
func summarize(tx *gorm.DB, id string) error {
	return tx.Exec(`UPDATE job_operations o JOIN (
 SELECT operation_id, COUNT(*) n, MAX(result) ref,
 SUM(status='running') active, SUM(status='queued') waiting,
 SUM(status='retrying') retries,SUM(status='reconciling') checking,
 SUM(status='succeeded') ok,SUM(status='failed') failures
 FROM jobs WHERE operation_id=? GROUP BY operation_id
 ) s ON s.operation_id=o.id
 SET o.status=CASE WHEN checking>0 THEN 'reconciling' WHEN active>0 THEN 'running'
 WHEN retries>0 THEN 'retrying' WHEN waiting>0 THEN 'queued'
 WHEN ok=n THEN 'succeeded' WHEN ok>0 THEN 'partial' WHEN failures>0 THEN 'failed' ELSE 'cancelled' END,
 o.result=IF(n=1,ref,''),o.finished_at=IF(active+waiting+retries+checking=0,`+clock+`,NULL)`, id).Error
}

func (w *Worker) jobFormats() [][]any {
	var formats [][]any
	for k := range w.handlers {
		for _, c := range w.capabilities {
			formats = append(formats, []any{k.kind, k.format, c})
		}
	}
	return formats
}
