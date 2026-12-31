package jobs

import (
	"context"
	"database/sql"
	"errors"

	"gorm.io/gorm"
)

// Event carries references, never a request body or credentials. Consumers is
// the fixed recipient list supplied at issuance, not part of the delivered data.
type Event struct {
	ID, OperationID, Kind, Target string
	Revision                      uint64
	Format                        int
	Consumers                     []string
}

func Emit(tx *gorm.DB, e Event) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	if e.Target == "" || e.Kind == "" || e.Format < 0 {
		return ErrInvalid
	}
	if e.ID == "" {
		e.ID = newID("evt_")
	}
	if e.Format == 0 {
		e.Format = 1
	}
	if err := tx.Exec(`INSERT INTO outbox_events (id,operation_id,kind,format,target,revision,occurred_at)
 VALUES (?,?,?,?,?,?,`+clock+`)`, e.ID, e.OperationID, e.Kind, e.Format, e.Target, e.Revision).Error; err != nil {
		return err
	}
	if len(e.Consumers) > 0 {
		notifyAfterCommit(tx)
	}
	for _, name := range e.Consumers {
		if name == "" {
			return ErrInvalid
		}
		if err := tx.Exec("INSERT INTO event_deliveries (event_id,consumer,ready_at) VALUES (?,?,"+clock+")", e.ID, name).Error; err != nil {
			return err
		}
	}
	return nil
}

type consumerKey struct {
	name, kind string
	format     int
}

// DeliveryNeedsReview checks a pending delivery whose consumer enqueues a
// dedicated operation. Before consumption there is no downstream job. Once
// external intent is recorded, only receipt reconciliation is safe.
func DeliveryNeedsReview(db *gorm.DB, e Event, consumer string, downstream Request) (bool, error) {
	key, _, err := downstream.hashes()
	if err != nil {
		return false, err
	}
	var review bool
	err = scanOne(db.Raw(`SELECT EXISTS (
 SELECT 1 FROM outbox_events e JOIN event_deliveries d ON d.event_id=e.id
 WHERE e.kind=? AND e.target=? AND e.revision=? AND d.consumer=? AND d.reason='needs_review'
) OR EXISTS (
 SELECT 1 FROM job_operations o JOIN jobs j ON j.operation_id=o.id
 WHERE o.domain=? AND o.subject=? AND o.action=? AND o.key_hash=?
 AND j.target=? AND j.version=? AND (j.status=? OR (j.status IN (?,?,?) AND j.external_id IS NOT NULL))
)`, e.Kind, e.Target, e.Revision, consumer, downstream.Domain, downstream.Subject,
		downstream.Action, key, downstream.Target, downstream.Version, Reconciling, Running, Cancelled, Expired), &review)
	return review, err
}

// Consume registers local transactional effects only. The owner checks object
// revision and reads current state on gaps. For remote effects enqueue a job.
func (w *Worker) Consume(name, kind string, format int, fn func(*gorm.DB, Event) error) {
	k := consumerKey{name, kind, format}
	if name == "" || kind == "" || format < 1 || fn == nil || w.consumers[k] != nil {
		panic("jobs: invalid or duplicate consumer")
	}
	w.consumers[k] = fn
}

// A locked delivery is the sole right to commit one local effect. No external
// calls are made under the lock, so disconnect rolls the entire delivery back.
func (w *Worker) deliver(ctx context.Context) (bool, error) {
	if len(w.consumers) == 0 {
		return false, nil
	}
	formats := w.eventFormats()
	var ran bool
	var handlerErr error
	err := Transaction(w.db.WithContext(ctx), func(tx *gorm.DB) error {
		var e Event
		var name string
		var attempts int
		err := scanOne(tx.Raw(`SELECT e.id,e.operation_id,e.kind,e.format,e.target,e.revision,d.consumer,d.attempts
 FROM event_deliveries d JOIN outbox_events e ON d.event_id=e.id
 WHERE d.ready_at<=`+clock+` AND (d.consumer,e.kind,e.format) IN ?
 ORDER BY d.ready_at,d.event_id,d.consumer LIMIT 1 FOR UPDATE OF d SKIP LOCKED`, formats),
			&e.ID, &e.OperationID, &e.Kind, &e.Format, &e.Target, &e.Revision, &name, &attempts)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ran = true
		var done bool
		if err = scanOne(tx.Raw("SELECT EXISTS(SELECT 1 FROM event_receipts WHERE event_id=? AND consumer=?)", e.ID, name), &done); err != nil {
			return err
		}
		var delay any
		reason := ""
		if !done {
			if err = tx.SavePoint("before_effect").Error; err != nil {
				return err
			}
			var wake bool
			child := tx.WithContext(context.WithValue(tx.Statement.Context, wakeKey{}, &wake))
			handlerErr = invoke(func() error { return w.consumers[consumerKey{name, e.Kind, e.Format}](child, e) })
			if handlerErr == nil && wake {
				notifyAfterCommit(tx)
			}
			if handlerErr != nil {
				if err = tx.RollbackTo("before_effect").Error; err != nil {
					return err
				}
				reason = "consumer_failed"
				if attempts < 4 {
					delay = retryDelay(attempts + 1).Microseconds()
				} else {
					reason = "needs_review"
				}
			} else if err = tx.Exec("INSERT INTO event_receipts (event_id,consumer,processed_at) VALUES (?,?,"+clock+")", e.ID, name).Error; err != nil {
				return err
			}
		}
		if delay != nil {
			notifyAfterCommit(tx)
		}
		return tx.Exec("UPDATE event_deliveries SET attempts=attempts+1,reason=?,ready_at="+clock+"+? WHERE event_id=? AND consumer=?", reason, delay, e.ID, name).Error
	}, readCommitted)
	if err != nil {
		return ran, err
	}
	return ran, handlerErr
}

func (w *Worker) eventFormats() [][]any {
	var formats [][]any
	for k := range w.consumers {
		formats = append(formats, []any{k.name, k.kind, k.format})
	}
	return formats
}
