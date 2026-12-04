package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "local")
	t.Setenv("HTTP_PORT", "18080")
	t.Setenv("WORKER_INTERVAL", "1s")
	t.Setenv("SHUTDOWN_WAIT", "1s")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPPort != 18080 {
		t.Fatalf("expected 18080, got %d", cfg.HTTPPort)
	}
	if cfg.WorkerInterval != time.Second {
		t.Fatalf("expected 1s, got %s", cfg.WorkerInterval)
	}
}
