package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestIDGeneratesTraceID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestID())
	router.GET("/ok", func(c *gin.Context) {
		if c.GetString("request_id") == "" {
			t.Fatal("request_id is empty")
		}
		if c.GetString("trace_id") == "" {
			t.Fatal("trace_id is empty")
		}
		c.Status(http.StatusOK)
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ok", nil))

	if recorder.Header().Get("X-Request-ID") == "" {
		t.Fatal("X-Request-ID header is empty")
	}
	if recorder.Header().Get("X-Trace-ID") == "" {
		t.Fatal("X-Trace-ID header is empty")
	}
}

func TestRequestIDAcceptsIncomingTraceID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestID())
	router.GET("/ok", func(c *gin.Context) {
		if got := c.GetString("trace_id"); got != "trace-123" {
			t.Fatalf("expected trace-123, got %s", got)
		}
		c.Status(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/ok", nil)
	request.Header.Set("X-Trace-ID", "trace-123")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if got := recorder.Header().Get("X-Trace-ID"); got != "trace-123" {
		t.Fatalf("expected trace-123, got %s", got)
	}
}

func TestRequestIDAcceptsW3CTraceParent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(RequestID())
	router.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
	traceID := strings.Repeat("a", 32)
	request := httptest.NewRequest(http.MethodGet, "/ok", nil)
	request.Header.Set("traceparent", "00-"+traceID+"-0123456789abcdef-01")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if got := recorder.Header().Get("X-Trace-ID"); got != traceID {
		t.Fatalf("expected W3C trace ID, got %s", got)
	}
}
