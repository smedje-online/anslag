package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/smedje-online/anslag/internal/cli"
	"github.com/smedje-online/anslag/internal/verification"
)

func main() {
	if code, worker := verification.OutputWorker(os.Args[1:]); worker {
		os.Exit(code)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.RunTerminal(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
