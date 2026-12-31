package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/database"
	platformlogger "gin-admin-api/internal/platform/logger"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "admin command failed: %v\n", err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	if len(arguments) == 0 || arguments[0] != "bootstrap" {
		return errors.New("usage: go run ./cmd/admin bootstrap --username <name> --nickname <display name>")
	}
	flags := flag.NewFlagSet("bootstrap", flag.ContinueOnError)
	username := flags.String("username", "", "administrator username")
	nickname := flags.String("nickname", "Administrator", "administrator display name")
	if err := flags.Parse(arguments[1:]); err != nil {
		return err
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := platformlogger.New(cfg.App.Environment)
	db, err := database.Open(context.Background(), cfg.Database, log)
	if err != nil {
		return err
	}
	defer database.Close(db)
	if err := service.BootstrapAdmin(context.Background(), db, service.BootstrapAdminInput{
		Username: *username, Password: password, Nickname: *nickname,
	}, cfg.Admin.Auth.PasswordMinLen); err != nil {
		return err
	}
	fmt.Println("super administrator created; password was not logged or stored in command history")
	return nil
}

func readPassword() (string, error) {
	if value := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"); value != "" {
		return value, nil
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprint(os.Stderr, "New administrator password: ")
		bytes, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(bytes), err
	}
	reader := bufio.NewReader(os.Stdin)
	value, err := reader.ReadString('\n')
	return strings.TrimSuffix(strings.TrimSuffix(value, "\n"), "\r"), err
}
