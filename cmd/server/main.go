// Command server menjalankan HTTP + WebSocket server Nalar CBT.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"nalar/internal/config"
	"nalar/internal/logx"
	"nalar/internal/server"
)

// version diisi saat build (-ldflags "-X main.version=...").
var version = "dev"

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
	log.Info("nalar server mulai", "version", version, "env", string(cfg.Env), "addr", cfg.HTTP.Addr())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := server.New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer app.Close()

	return app.Run(ctx)
}
