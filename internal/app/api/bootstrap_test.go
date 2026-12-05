package api

import (
	"context"
	"testing"

	"business-token-api/internal/config"
	"business-token-api/internal/health"
	"business-token-api/internal/logging"
)

func TestNewRouter(t *testing.T) {
	cfg := &config.Config{Environment: "test"}
	router := NewRouter(cfg, logging.New(&testWriter{}, "error"), nil, nil, nil, nil, nil, nil, nil, nil, nil, "", fakeChecker)
	if router == nil {
		t.Fatal("router is nil")
	}
}

type testWriter struct{}

func (w *testWriter) Write(p []byte) (int, error) { return len(p), nil }

func fakeChecker(context.Context, string, string, map[string]health.Probe) health.Report {
	return health.Report{Status: health.StatusPass}
}
