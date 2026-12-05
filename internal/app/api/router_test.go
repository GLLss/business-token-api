package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"business-token-api/internal/config"
	"business-token-api/internal/health"
	"business-token-api/internal/logging"
)

func TestHealthRouterResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{Environment: "test", PostgresURL: "postgres://localhost:5432", RedisURL: "redis://localhost:6379", MQURL: "localhost:9092"}
	router := NewRouter(cfg, logging.New(&testWriter{}, "error"), nil, nil, nil, nil, nil, nil, nil, nil, nil, "", fakeChecker)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/internal/health", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recorder.Code)
	}
	var report health.Report
	if err := json.Unmarshal(recorder.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Process.Service != "api" || report.Process.PID == 0 || report.Process.StartedAt == "" {
		t.Fatalf("incomplete process info: %+v", report)
	}
	if report.ConfigFingerprint == "" {
		t.Fatal("config fingerprint is empty")
	}
	if recorder.Header().Get("X-Request-ID") == "" || recorder.Header().Get("X-Trace-ID") == "" {
		t.Fatal("request or trace ID header is empty")
	}
}

func TestHealthRouterReturnsUnavailableOnWarn(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{Environment: "test"}
	router := NewRouter(cfg, logging.New(&testWriter{}, "error"), nil, nil, nil, nil, nil, nil, nil, nil, nil, "", warnChecker)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/internal/health", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", recorder.Code)
	}
}

func TestExtractHostPort(t *testing.T) {
	if got := extractHostPort("postgres://localhost:5432/db"); got != "localhost:5432" {
		t.Fatalf("unexpected host port: %s", got)
	}
}

func warnChecker(context.Context, string, string, map[string]health.Probe) health.Report {
	return health.Report{Status: health.StatusWarn}
}
