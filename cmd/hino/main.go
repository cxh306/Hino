package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"hino/internal/cli"
)

func main() {
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer cancel()
	// A process signal must also unblock chat while it is waiting for stdin.
	if len(os.Args) > 1 && os.Args[1] == "chat" {
		stop := context.AfterFunc(ctx, func() { _ = os.Stdin.Close() })
		defer stop()
	}

	err := cli.Run(
		ctx,
		os.Args[1:],
		os.Stdout,
		os.Stderr,
	)

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		cancel()
		os.Exit(1)
	}
}
