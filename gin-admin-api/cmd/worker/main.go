package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"gin-admin-api/internal/bootstrap"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := bootstrap.RunWorker(ctx, version, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
