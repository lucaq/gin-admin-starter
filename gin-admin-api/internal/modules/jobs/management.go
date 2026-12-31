package jobs

import (
	"gorm.io/gorm"
	"sort"
	"strconv"
)

func (w *Worker) Formats() []string {
	out := []string{}
	for k := range w.handlers {
		out = append(out, k.kind+"@"+strconv.Itoa(k.format))
	}
	sort.Strings(out)
	return out
}

// Management methods run inside the caller's transaction after the parent
// operation and affected rows have been locked and the policy has approved.
func Advance(tx *gorm.DB, id string, lookup bool) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	condition := "j.status='retrying' AND j.external_id IS NULL AND (j.durable OR j.executions<3) AND j.ready_at>" + clock
	if lookup {
		condition = "j.status='reconciling' AND j.external_id IS NOT NULL AND (j.ready_at IS NULL OR j.ready_at>" + clock + ")"
	}
	r := tx.Exec("UPDATE jobs j JOIN job_operations o ON o.id=j.operation_id SET j.ready_at="+clock+",j.changed_at="+clock+" WHERE j.id=? AND o.finished_at IS NULL AND (o.deadline IS NULL OR o.deadline>"+clock+") AND "+condition, id)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrInvalid
	}
	notifyAfterCommit(tx)
	return nil
}

func CloseExhausted(tx *gorm.DB, id, op string) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	r := tx.Exec("UPDATE jobs j JOIN job_operations o ON o.id=j.operation_id SET j.status='failed',j.changed_at="+clock+",j.finished_at="+clock+" WHERE j.id=? AND j.operation_id=? AND j.external_id IS NULL AND NOT j.durable AND j.status='reconciling' AND j.executions>=3 AND j.ready_at IS NULL AND o.finished_at IS NULL AND (o.deadline IS NULL OR o.deadline>"+clock+")", id, op)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrInvalid
	}
	return summarize(tx, op)
}

func Redeliver(tx *gorm.DB, event, consumer string) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	r := tx.Exec(`UPDATE event_deliveries d SET reason='',ready_at=`+clock+` WHERE event_id=? AND consumer=? AND reason='needs_review' AND ready_at IS NULL AND NOT EXISTS (SELECT 1 FROM event_receipts r WHERE r.event_id=d.event_id AND r.consumer=d.consumer)`, event, consumer)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrInvalid
	}
	notifyAfterCommit(tx)
	return nil
}

const Inherit = 4294967295

func ChangeLimit(tx *gorm.DB, kind string, capacity int64, paused bool) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	if (kind == "" && (paused || capacity == Inherit)) || capacity < 1 || (capacity > 10000 && capacity != Inherit) {
		return ErrInvalid
	}
	return tx.Exec(`INSERT INTO job_limits(kind,concurrency,paused,management_version) VALUES (?,?,?,1)
 ON DUPLICATE KEY UPDATE concurrency=?,paused=?,management_version=management_version+1`, kind, capacity, paused, capacity, paused).Error
}
