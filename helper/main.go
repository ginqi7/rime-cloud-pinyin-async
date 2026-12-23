package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: cloud_pinyin_async_helper <rime-user-directory>")
		os.Exit(2)
	}

	directory, err := filepath.Abs(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid Rime user directory: %v\n", err)
		os.Exit(1)
	}

	service, err := newService(directory)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot initialize helper: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := service.run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "helper failed: %v\n", err)
		os.Exit(1)
	}
}
