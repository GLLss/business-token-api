package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"business-token-api/internal/app/worker"
)

func main() {
	bootstrap := worker.NewBootstrap()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := bootstrap.Start(ctx)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, timeout := context.WithTimeout(context.Background(), 20*time.Second)
	defer timeout()
	if err := worker.Shutdown(shutdownCtx, runner, bootstrap.Logger); err != nil {
		bootstrap.Logger.Error("worker shutdown failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
}
