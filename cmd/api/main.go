package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"business-token-api/internal/app/api"
)

func main() {
	bootstrap := api.NewBootstrap()
	server, err := bootstrap.Start()
	if err != nil {
		bootstrap.Logger.Error("api startup failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}

	serverErrors := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-quit:
	case err := <-serverErrors:
		bootstrap.Logger.Error("api server failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := api.Shutdown(ctx, server, bootstrap.Logger); err != nil {
		bootstrap.Logger.Error("api shutdown failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	if bootstrap.Relay != nil {
		bootstrap.Relay.Stop()
	}
	if bootstrap.Database != nil {
		_ = bootstrap.Database.Close()
	}
	if bootstrap.Redis != nil {
		_ = bootstrap.Redis.Close()
	}
}
