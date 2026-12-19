package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"gin-admin-api/internal/bootstrap"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.New()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "initialize application: %v\n", err)
		os.Exit(1)
	}
	if err := app.Run(ctx); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "run application: %v\n", err)
		os.Exit(1)
	}
}
