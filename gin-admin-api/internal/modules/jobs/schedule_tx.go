package jobs

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"time"

	"gorm.io/gorm"
)

// ScheduleTransaction bounds row locks even when a scheduler is suspended
// while holding the plan row. A lost election connection alone cannot release
// a transaction on the writer pool. Restore the session before reuse.
func (q Queue) ScheduleTransaction(ctx context.Context, fn func(*gorm.DB) error) error {
	if q.db == nil {
		return ErrDisabled
	}
	return q.db.WithContext(ctx).Connection(func(db *gorm.DB) error {
		conn, ok := db.Statement.ConnPool.(*sql.Conn)
		if !ok {
			return ErrTransaction
		}
		var old int64
		if err := conn.QueryRowContext(ctx, "SELECT @@session.wait_timeout").Scan(&old); err != nil {
			return err
		}
		defer func() {
			restore, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if _, err := conn.ExecContext(restore, "SET SESSION wait_timeout=?", old); err != nil {
				_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			}
		}()
		if _, err := conn.ExecContext(ctx, "SET SESSION wait_timeout=9"); err != nil {
			return err
		}
		return Transaction(db, fn)
	})
}
