// Command worker menjalankan job latar Nalar CBT (flush jawaban, auto-submit,
// partisi bulanan, Koreksi AI).
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"nalar/internal/config"
	"nalar/internal/logx"
	"nalar/internal/worker/jalan"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logx.New(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return jalan.Jalankan(ctx, cfg, log)
}
