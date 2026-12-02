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
