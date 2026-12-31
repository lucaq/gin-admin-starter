// Package jobs persists operations, fenced background work and local outbox
// deliveries on the same MySQL writer as the owning business module.
package jobs

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
)

const (
	Queued      = "queued"
	Running     = "running"
	Retry       = "retrying"
	Reconciling = "reconciling"
	Succeeded   = "succeeded"
	Failed      = "failed"
	Cancelled   = "cancelled"
	Expired     = "expired"
	Partial     = "partial"

	// MySQL evaluates the clock at statement start. Lock first and issue a
	// separate guarded UPDATE after all other potentially blocking writes.
	clock = "CAST(UNIX_TIMESTAMP(CURRENT_TIMESTAMP(6))*1000000 AS SIGNED)"
)

var (
	ErrConflict    = errors.New("IDEMPOTENCY_CONFLICT")
	ErrInvalid     = errors.New("jobs: invalid input or state")
	ErrTransaction = errors.New("jobs: transaction required")
	ErrLease       = errors.New("jobs: execution no longer authorized")
	ErrPaused      = errors.New("jobs: new admissions paused")
)

func newID(prefix string) string {
	var b [16]byte
	rand.Read(b[:])
	return prefix + hex.EncodeToString(b[:])
}

func requireTx(tx *gorm.DB) error {
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return ErrTransaction
	}
	return nil
}

// Request must be built after authentication and authorization. Params contains
// normalized business input only. Neither Params nor Key is stored verbatim.
type Request struct {
	Domain, Subject, Action, Key, Target, Version, RequestID string
	Params                                                   any
	Deadline                                                 *time.Time
}

type Operation struct {
	ID, Status, Result string
	Deadline           *time.Time
}

func micros(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMicro()
}

func (r Request) hashes() ([]byte, []byte, error) {
	if r.Domain == "" || r.Subject == "" || r.Action == "" || r.Key == "" || len(r.Key) > 191 || r.Target == "" {
		return nil, nil, ErrInvalid
	}
	// V1 uses Go's sorted JSON map keys and preserves slice order. A deadline
	// assigned by the server belongs to the first acceptance, not to retries.
	data, err := json.Marshal([]any{r.Target, r.Version, r.Params})
	if err != nil {
		return nil, nil, ErrInvalid
	}
	key, fp := sha256.Sum256([]byte(r.Key)), sha256.Sum256(data)
	return key[:], fp[:], nil
}

// Accept reserves the key in the caller's transaction. Only the winner may
// mutate the business object, then Complete or Enqueue before committing.
// All errors must abort the transaction, including an error from Apply.
func Accept(tx *gorm.DB, r Request) (Operation, bool, error) {
	if err := requireTx(tx); err != nil {
		return Operation{}, false, err
	}
	key, fp, err := r.hashes()
	if err != nil {
		return Operation{}, false, err
	}
	id := newID("op_")
	// A competing INSERT waits for commit/rollback. A locking current read below
	// also sees the winner if the caller already established an older RR snapshot.
	err = tx.Exec(`INSERT INTO job_operations
 (id,domain,subject,action,key_hash,fingerprint,rules_version,request_id,target,version,status,accepted_at,deadline)
 VALUES (?,?,?,?,?,?,1,?,?,?, 'queued',`+clock+`,?) ON DUPLICATE KEY UPDATE id=id`,
		id, r.Domain, r.Subject, r.Action, key, fp, r.RequestID, r.Target, r.Version, micros(r.Deadline)).Error
	if err != nil {
		return Operation{}, false, err
	}
	op, err := lookup(tx, r, key, fp, " FOR UPDATE")
	return op, op.ID == id && err == nil, err
}

// Lookup recovers an ambiguous commit from the writer. A failed lookup must
// never authorize a new key. Check current access again before exposing results.
func Lookup(db *gorm.DB, r Request) (Operation, error) {
	key, fp, err := r.hashes()
	if err != nil {
		return Operation{}, err
	}
	return lookup(db, r, key, fp, "")
}

func lookup(db *gorm.DB, r Request, key, fp []byte, lock string) (Operation, error) {
	var stored []byte
	var rules int
	row := db.Raw(`SELECT id,status,result,deadline,fingerprint,rules_version FROM job_operations
 WHERE domain=? AND subject=? AND action=? AND key_hash=?`+lock, r.Domain, r.Subject, r.Action, key)
	op, err := readOperation(row, &stored, &rules)
	if err != nil {
		return Operation{}, err
	}
	if rules != 1 || !bytes.Equal(stored, fp) {
		return Operation{}, ErrConflict
	}
	return op, nil
}

// Status scopes internal references to a stable identity. Resource visibility,
// including revocation, must additionally be checked by the owning module.
func Status(db *gorm.DB, domain, subject, id string) (Operation, error) {
	return readOperation(db.Raw("SELECT id,status,result,deadline FROM job_operations WHERE domain=? AND subject=? AND id=?", domain, subject, id))
}

func readOperation(row *gorm.DB, extra ...any) (Operation, error) {
	var op Operation
	var deadline sql.NullInt64
	err := scanOne(row, append([]any{&op.ID, &op.Status, &op.Result, &deadline}, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return Operation{}, gorm.ErrRecordNotFound
	}
	if err != nil {
		return Operation{}, err
	}
	if deadline.Valid {
		t := time.UnixMicro(deadline.Int64).UTC()
		op.Deadline = &t
	}
	return op, nil
}

type Task struct {
	Kind, Target, Version, Capability string
	Format                            int
	// Durable is for repeatable obligations such as cleanup, never an
	// authorization to repeat an external call of unknown outcome.
	Durable     bool
	AvailableAt *time.Time
}

func Enqueue(tx *gorm.DB, operationID string, task Task) (string, error) {
	if err := requireTx(tx); err != nil {
		return "", err
	}
	if task.Kind == "" || task.Target == "" || task.Format < 0 {
		return "", ErrInvalid
	}
	if task.Format == 0 {
		task.Format = 1
	}
	var paused bool
	err := scanOne(tx.Raw("SELECT paused FROM job_limits WHERE kind=? FOR SHARE", task.Kind), &paused)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if paused && !task.Durable {
		return "", ErrPaused
	}
	id := newID("job_")
	res := tx.Exec(`INSERT INTO jobs (id,operation_id,kind,format,target,version,capability,durable,status,changed_at,ready_at)
 SELECT ?,id,?,?,?,?,?,?,'queued',`+clock+`,COALESCE(?,`+clock+`) FROM job_operations
 WHERE id=? AND status='queued' AND (deadline IS NULL OR deadline>`+clock+`)`,
		id, task.Kind, task.Format, task.Target, task.Version, task.Capability, task.Durable, micros(task.AvailableAt), operationID)
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected != 1 {
		return "", ErrInvalid
	}
	notifyAfterCommit(tx)
	return id, nil
}

func Complete(tx *gorm.DB, operationID, result string) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	res := tx.Exec(`UPDATE job_operations SET status='succeeded',result=?,finished_at=`+clock+`
 WHERE id=? AND status='queued' AND (deadline IS NULL OR deadline>`+clock+`)
 AND NOT EXISTS (SELECT 1 FROM jobs WHERE operation_id=?)`, result, operationID, operationID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrInvalid
	}
	return nil
}

// Cancel stops pending items only. Completed effects cannot be undone by
// cancellation. Explicit cancellation after the deadline records expiry.
func Cancel(tx *gorm.DB, operationID string) error {
	if err := requireTx(tx); err != nil {
		return err
	}
	var finished bool
	err := scanOne(tx.Raw("SELECT finished_at IS NOT NULL FROM job_operations WHERE id=? FOR UPDATE", operationID), &finished)
	if err != nil || finished {
		return err
	}
	return terminate(tx, operationID, Cancelled)
}

func terminate(tx *gorm.DB, id, status string) error {
	if err := scanOne(tx.Raw("SELECT IF(deadline<="+clock+",'expired',?) FROM job_operations WHERE id=? FOR UPDATE", status, id), &status); err != nil {
		return err
	}
	if err := tx.Exec(`UPDATE jobs j JOIN job_attempts a ON a.job_id=j.id AND a.generation=j.generation
 SET a.finished_at=`+clock+`,a.outcome=? WHERE j.operation_id=? AND a.finished_at IS NULL`, status, id).Error; err != nil {
		return err
	}
	if err := tx.Exec(`UPDATE jobs SET changed_at=`+clock+`,finished_at=`+clock+`,status=?,holder='',ready_at=NULL
 WHERE operation_id=? AND status IN ('queued','running','retrying','reconciling')`, status, id).Error; err != nil {
		return err
	}
	return tx.Exec(`UPDATE job_operations SET status=IF(EXISTS(SELECT 1 FROM jobs WHERE operation_id=? AND status='succeeded'),'partial',?),
 finished_at=`+clock+` WHERE id=?`, id, status, id).Error
}

// GORM's prepared QueryRowContext can return an empty sql.Row on prepare
// errors. Rows surfaces that error instead of panicking or reporting absence.
func scanOne(query *gorm.DB, dest ...any) error {
	rows, err := query.Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return err
		}
		return sql.ErrNoRows
	}
	if err = rows.Scan(dest...); err != nil {
		return err
	}
	return rows.Close()
}
