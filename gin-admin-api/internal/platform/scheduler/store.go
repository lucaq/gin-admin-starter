package scheduler

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/gorm"
)

const dbClock = "CAST(UNIX_TIMESTAMP(CURRENT_TIMESTAMP(6))*1000000 AS SIGNED)"

func writerNow(tx *gorm.DB) (time.Time, error) {
	var micros int64
	err := tx.Raw("SELECT " + dbClock).Scan(&micros).Error
	return time.UnixMicro(micros).UTC(), err
}

// Sample ownership after waiting for the plan row and again at publication.
// An expired process must not use the business pool to act as leader.
func fence(ctx context.Context, tx *gorm.DB, p *plan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.Mode != Singleton {
		return nil
	}
	term, ok := ctx.(*termContext)
	if !ok {
		return ErrPlan
	}
	var held bool
	if err := tx.Raw("SELECT COALESCE(IS_USED_LOCK("+schedulerLock+")=?,0)", term.owner).Scan(&held).Error; err != nil {
		return err
	}
	if !held {
		return errors.New("scheduler: session lost")
	}
	return ctx.Err()
}

// Reconcile definitions on every replica, including followers. A conflict
// is sticky until an explicit migration resolves the deployed definitions.
func (p *plan) reconcile(tx *gorm.DB, now time.Time) error {
	first := p.next(now)
	if first.IsZero() {
		return ErrPlan
	}
	return tx.Exec(`INSERT INTO scheduled_tasks(name,scope_key,definition_hash,schedule_spec,timezone,misfire,next_at,mode,job_kind,capability)
 VALUES(?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE conflicted=(conflicted OR definition_hash<>?),
 mode=IF(conflicted,mode,COALESCE(mode,?)), job_kind=IF(conflicted,job_kind,COALESCE(job_kind,?)),
 capability=IF(conflicted,capability,COALESCE(capability,?))`,
		p.Name, p.scope, p.hash[:], p.spec, p.location.String(), p.Misfire, first.UnixMicro(), p.Mode, p.JobKind, p.Capability, p.hash[:], p.Mode, p.JobKind, p.Capability).Error
}

// SetEnabled is an internal lifecycle operation. Serialize it with triggers
// so even a stop/start between scans never replays the disabled window.
func (r *Registry) SetEnabled(ctx context.Context, name, scope string, enabled bool) error {
	return r.store.Transaction(ctx, func(tx *gorm.DB) error { return r.SetEnabledTx(tx, name, scope, enabled) })
}

func (r *Registry) SetEnabledTx(tx *gorm.DB, name, scope string, enabled bool) error {
	p := r.plans[name+"\x00"+scope]
	if p == nil {
		return ErrPlan
	}

	var row struct {
		Enabled, Conflicted bool
		DefinitionHash      []byte
	}
	res := tx.Raw("SELECT enabled,conflicted,definition_hash FROM scheduled_tasks WHERE name=? AND scope_key=? FOR UPDATE", name, scope).Scan(&row)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 || row.Conflicted || !bytes.Equal(row.DefinitionHash, p.hash[:]) {
		return ErrPlan
	}
	if row.Enabled == enabled {
		return nil
	}
	var next any
	if enabled {
		now, err := writerNow(tx)
		if err != nil {
			return err
		}
		at := p.next(now)
		if at.IsZero() {
			return ErrPlan
		}
		next = at.UnixMicro()
	}
	return tx.Exec("UPDATE scheduled_tasks SET enabled=?,next_at=? WHERE name=? AND scope_key=?", enabled, next, name, scope).Error
}

func (r *Registry) step(ctx context.Context, p *plan) (time.Duration, error) {
	var local int64
	var conflicted bool
	var delay time.Duration
	err := r.store.Transaction(ctx, func(tx *gorm.DB) error {
		now, err := writerNow(tx)
		if err != nil {
			return err
		}
		if err = p.reconcile(tx, now); err != nil {
			return err
		}
		var row struct {
			Enabled, Conflicted bool
			NextAt              sql.NullInt64
		}
		res := tx.Raw("SELECT enabled,conflicted,next_at FROM scheduled_tasks WHERE name=? AND scope_key=? FOR UPDATE", p.Name, p.scope).Scan(&row)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrPlan
		}
		if row.Conflicted {
			conflicted = true
			return nil
		}
		if err = fence(ctx, tx, p); err != nil {
			return err
		}
		if !row.Enabled {
			// Other replicas can re-enable this plan. Recheck before the
			// shortest interval's 500 ms misfire tolerance elapses.
			delay = 250 * time.Millisecond
			return nil
		}
		if !row.NextAt.Valid {
			return ErrPlan
		}
		now, err = writerNow(tx)
		if err != nil {
			return err
		}
		next := time.UnixMicro(row.NextAt.Int64).UTC()
		if next.After(now) {
			delay = next.Sub(now)
			return nil
		}
		var last time.Time
		for range 50 {
			start := next
			at, reason, err := p.due(start, now)
			if err != nil {
				return err
			}
			if err = fence(ctx, tx, p); err != nil {
				return err
			}
			var op any
			status := "skipped"
			if reason != "skip" {
				if p.Run != nil {
					local = at.UnixMicro()
					status = "started"
				} else {
					id, err := r.store.Dispatch(tx, Trigger{p.Name, p.scope, p.JobKind, p.Capability, p.Format, at})
					if err != nil {
						return err
					}
					op = id
					status = "queued"
				}
			}
			if err = tx.Exec(`INSERT INTO scheduled_task_runs(name,scope_key,planned_at,range_start,triggered_at,trigger_reason,worker_id,status,operation_id)
 VALUES(?,?,?,?,`+dbClock+`,?,?,?,?)`, p.Name, p.scope, at.UnixMicro(), start.UnixMicro(), reason, r.cfg.ID, status, op).Error; err != nil {
				return err
			}
			last = at
			next = p.next(at)
			if next.IsZero() {
				return ErrPlan
			}
			if next.After(now) {
				break
			}
		}
		delay = next.Sub(now)
		if delay <= 0 {
			delay = 100 * time.Millisecond
		}
		res = tx.Exec(`UPDATE scheduled_tasks SET last_at=?,next_at=? WHERE name=? AND scope_key=? AND enabled AND next_at=? AND definition_hash=?`, last.UnixMicro(), next.UnixMicro(), p.Name, p.scope, row.NextAt.Int64, p.hash[:])
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrPlan
		}
		return fence(ctx, tx, p)
	})
	if err != nil {
		return 0, err
	}
	if conflicted {
		return 0, ErrPlan
	}
	if local != 0 {
		if err = ctx.Err(); err != nil {
			return 0, err
		}
		start := time.Now()
		status := runLocal(ctx, p.Run)
		delay -= time.Since(start)
		err = r.store.Transaction(ctx, func(tx *gorm.DB) error {
			return tx.Exec("UPDATE scheduled_task_runs SET status=?,finished_at="+dbClock+" WHERE name=? AND scope_key=? AND planned_at=? AND worker_id=?", status, p.Name, p.scope, local, r.cfg.ID).Error
		})
	}
	return min(delay, 30*time.Second), err
}

func runLocal(ctx context.Context, run func(context.Context) error) (status string) {
	defer func() {
		if recover() != nil {
			status = "failed"
		}
	}()
	if run(ctx) != nil {
		return "failed"
	}
	return "succeeded"
}

// Normal dispatch jitter is not a misfire. Coalesce at the last scheduled
// instant, never at the restart time. Bound sparse cron traversal with a
// backwards search for the first predecessor window.
func (p *plan) due(first, now time.Time) (time.Time, string, error) {
	if now.Sub(first) < min(time.Second, p.next(first).Sub(first)/2) {
		return first, "scheduled", nil
	}
	if p.Misfire == CatchUp {
		return first, "catch_up", nil
	}
	last := first
	if p.cron == nil {
		last = first.Add(now.Sub(first) / p.Schedule.Interval * p.Schedule.Interval)
	} else {
		lo, hi := first.Unix(), now.Unix()
		for lo < hi {
			mid := lo + (hi-lo)/2
			next := p.next(time.Unix(mid, 0))
			if next.IsZero() || next.After(now) {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		last = time.Unix(lo, 0).UTC()
	}
	if p.Misfire == Skip {
		return last, "skip", nil
	}
	return last, "once", nil
}
