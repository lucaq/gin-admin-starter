package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"gin-admin-api/internal/config"
)

// Driver messages may include values even with parameterized SQL logging.
// Retain duration and category without formatting queries or driver errors.
type dbLogger struct {
	log   *slog.Logger
	level logger.LogLevel
}

func (l dbLogger) LogMode(level logger.LogLevel) logger.Interface { l.level = level; return l }
func (l dbLogger) Info(context.Context, string, ...any)           {}
func (l dbLogger) Warn(ctx context.Context, _ string, _ ...any) {
	if l.level >= logger.Warn {
		l.log.WarnContext(ctx, "database warning")
	}
}
func (l dbLogger) Error(ctx context.Context, _ string, _ ...any) {
	if l.level >= logger.Error {
		l.log.ErrorContext(ctx, "database error")
	}
}
func (l dbLogger) Trace(ctx context.Context, start time.Time, _ func() (string, int64), err error) {
	elapsed := time.Since(start)
	if err != nil && l.level >= logger.Error {
		l.log.WarnContext(ctx, "database statement failed", "duration", elapsed)
	} else if elapsed > time.Second && l.level >= logger.Warn {
		l.log.WarnContext(ctx, "slow database statement", "duration", elapsed)
	}
}

func Open(ctx context.Context, cfg config.DatabaseConfig, log *slog.Logger) (*gorm.DB, error) {
	gormLogger := dbLogger{log, logger.Warn}
	db, err := gorm.Open(mysql.Open(cfg.DSN), &gorm.Config{
		Logger:                                   gormLogger,
		DisableForeignKeyConstraintWhenMigrating: true,
		SkipDefaultTransaction:                   false,
		PrepareStmt:                              true,
	})
	if err != nil {
		return nil, fmt.Errorf("open MySQL: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("obtain database handle: %w", err)
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	pingContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingContext); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping MySQL: %w", err)
	}
	log.InfoContext(ctx, "connected to MySQL")
	return db, nil
}

func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func Ping(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database is not configured")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}
