package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/member"
	"gin-admin-api/internal/platform/database"
	"gin-admin-api/internal/platform/logger"
	"golang.org/x/term"
)

func run() error {
	if len(os.Args) < 2 || os.Args[1] != "create" {
		return fmt.Errorf("usage: go run ./cmd/member create --username <name>")
	}
	flags := flag.NewFlagSet("create", flag.ContinueOnError)
	username := flags.String("username", "", "member username")
	if e := flags.Parse(os.Args[2:]); e != nil {
		return e
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return fmt.Errorf("interactive terminal required")
	}
	fmt.Fprint(os.Stderr, "New member password: ")
	password, e := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if e != nil {
		return e
	}
	cfg, e := config.Load()
	if e != nil {
		return e
	}
	ctx := context.Background()
	db, e := database.Open(ctx, cfg.Database, logger.New(cfg.App.Environment))
	if e != nil {
		return e
	}
	defer database.Close(db)
	if _, e := member.CreateAccount(ctx, db, *username, string(password)); e != nil {
		return fmt.Errorf("create member failed")
	}
	fmt.Println("member account created")
	return nil
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
