package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"

	"gin-admin-api/internal/config"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "migration failed: %v\n", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	command := "up"
	if len(arguments) > 0 {
		command = arguments[0]
	}
	allowedCommands := map[string]bool{
		"up": true, "up-by-one": true, "status": true, "version": true,
		"down": true, "redo": true, "reset": true,
	}
	if !allowedCommands[command] {
		return fmt.Errorf("unsupported command %q", command)
	}
	if destructiveMigrationForbidden(os.Getenv("APP_ENV"), command) {
		return errors.New("destructive migration commands are disabled in production")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", cfg.DatabaseDSNForMigration())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.PingContext(context.Background()); err != nil {
		return err
	}
	if err := goose.SetDialect("mysql"); err != nil {
		return err
	}
	return goose.RunContext(context.Background(), command, db, "migrations")
}

func destructiveMigrationForbidden(environment, command string) bool {
	if !strings.EqualFold(strings.TrimSpace(environment), "production") {
		return false
	}
	return command != "up" && command != "status" && command != "version"
}
