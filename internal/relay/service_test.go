package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"business-token-api/internal/identity"
	"business-token-api/internal/logging"
)

type memoryStore struct {
	logs chan identity.RequestLog
}

func (s *memoryStore) AuthenticateAPIKey(context.Context, string) (identity.APIKey, identity.User, string, error) {
	return identity.APIKey{ID: 1, UserID: 10}, identity.User{ID: 10, Email: "user@test", DisplayName: "User"}, "user", nil
}

func (s *memoryStore) GetModel(context.Context, string) (identity.Model, error) {
	return identity.Model{ID: 1, Name: "gpt-4o-mini", Status: "active"}, nil
}

func (s *memoryStore) Reserve(context.Context, int64, string, int64) error { return nil }

func (s *memoryStore) RecordRequest(_ context.Context, log identity.RequestLog) error {
	s.logs <- log
	return nil
}

type fixedAdapter struct {
	status int
	body   string
	err    error
}

func (a fixedAdapter) Call(context.Context, ChatRequest) (*http.Response, error) {
	if a.err != nil {
		return nil, a.err
	}
	return &http.Response{StatusCode: a.status, Body: io.NopCloser(strings.NewReader(a.body))}, nil
}

func newTestService(adapter Adapter) *Service {
	store := &memoryStore{logs: make(chan identity.RequestLog, 1)}
	service := NewService(store, adapter, nil, nil, logging.New(io.Discard, "error"))
	service.Start()
	return service
}

func waitLog(t *testing.T, service *Service) identity.RequestLog {
	t.Helper()
	select {
	case log := <-service.store.(*memoryStore).logs:
		return log
	case <-time.After(time.Second):
		t.Fatal("request log was not written")
		return identity.RequestLog{}
	}
}

func TestRelayChatSuccess(t *testing.T) {
	body := `{"id":"chatcmpl","object":"chat.completion","choices":[],"usage":{"prompt_tokens":12,"completion_tokens":8,"total_tokens":20}}`
	service := newTestService(fixedAdapter{status: http.StatusOK, body: body})
	defer service.Stop()

	result := service.RelayChat(context.Background(), "sk-test", ChatRequest{Model: "gpt-4o-mini", Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, "request-1", "trace-1")
	log := waitLog(t, service)

	if result.HTTPStatus != http.StatusOK || !strings.Contains(string(result.Body), `"total_tokens":20`) {
		t.Fatalf("unexpected result: %d %s", result.HTTPStatus, result.Body)
	}
	if log.Status != "success" || log.TotalTokens != 20 || log.LatencyMS < 0 {
		t.Fatalf("unexpected log: %+v", log)
	}
}

func TestRelayChatUpstreamError(t *testing.T) {
	service := newTestService(fixedAdapter{status: http.StatusTooManyRequests, body: `{"error":{"message":"rate limited"}}`})
	defer service.Stop()

	result := service.RelayChat(context.Background(), "sk-test", ChatRequest{Model: "gpt-4o-mini", Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, "request-2", "trace-2")
	log := waitLog(t, service)

	if result.HTTPStatus != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", result.HTTPStatus)
	}
	if log.Status != "error" || !strings.Contains(log.Error, "rate limited") {
		t.Fatalf("unexpected log: %+v", log)
	}
}

func TestRelayChatCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := newTestService(fixedAdapter{err: context.Canceled})
	defer service.Stop()

	result := service.RelayChat(ctx, "sk-test", ChatRequest{Model: "gpt-4o-mini", Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, "request-3", "trace-3")
	log := waitLog(t, service)

	if result.HTTPStatus != 499 {
		t.Fatalf("expected 499, got %d", result.HTTPStatus)
	}
	if log.Status != "canceled" {
		t.Fatalf("expected canceled log, got %+v", log)
	}
}

func TestRelayChatInvalidAPIKey(t *testing.T) {
	store := &memoryStore{logs: make(chan identity.RequestLog, 1)}
	service := NewService(unauthorizedStore{store}, fixedAdapter{}, nil, nil, logging.New(io.Discard, "error"))
	result := service.RelayChat(context.Background(), "bad-key", ChatRequest{Model: "gpt-4o-mini"}, "request-4", "trace-4")
	if result.HTTPStatus != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", result.HTTPStatus)
	}
}

type unauthorizedStore struct {
	*memoryStore
}

type streamBuffer struct {
	bytes.Buffer
}

func (b *streamBuffer) Flush() {}

func TestRelayStreamSuccess(t *testing.T) {
	body := "data: {\"choices\":[{\"delta\":{\"content\":\"he\"}}]}\n\ndata: {\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":8,\"total_tokens\":20}}\n\ndata: [DONE]\n\n"
	service := newTestService(fixedAdapter{status: http.StatusOK, body: body})
	defer service.Stop()
	output := &streamBuffer{}
	result := service.RelayStream(context.Background(), "sk-test", ChatRequest{Model: "gpt-4o-mini", Messages: []ChatMessage{{Role: "user", Content: "hi"}}, Stream: true}, "stream-1", "trace", output)
	log := waitLog(t, service)
	if result.HTTPStatus != http.StatusOK || log.Status != "success" || log.TotalTokens != 20 || log.FirstTokenLatencyMS == nil {
		t.Fatalf("unexpected stream result/log: %+v %+v", result, log)
	}
	if !strings.Contains(output.String(), "data: [DONE]") {
		t.Fatalf("SSE output incomplete: %q", output.String())
	}
	if got := service.StreamMetrics(); got.Active != 0 || got.Peak != 1 || got.Total != 1 {
		t.Fatalf("stream connection leaked: %+v", got)
	}
}

func TestRelayStreamPartialSuccess(t *testing.T) {
	body := "data: {\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":8,\"total_tokens\":20}}\n\n"
	service := newTestService(fixedAdapter{status: http.StatusOK, body: body})
	defer service.Stop()
	result := service.RelayStream(context.Background(), "sk-test", ChatRequest{Model: "gpt-4o-mini", Messages: []ChatMessage{{Role: "user", Content: "hi"}}, Stream: true}, "stream-2", "trace", &streamBuffer{})
	log := waitLog(t, service)
	if result.HTTPStatus != http.StatusOK || log.Status != "partial_success" || !log.UpstreamDisconnected {
		t.Fatalf("unexpected partial stream: %+v %+v", result, log)
	}
}

func TestRelayStreamBillingUncertain(t *testing.T) {
	body := "data: [DONE]\n\n"
	service := newTestService(fixedAdapter{status: http.StatusOK, body: body})
	defer service.Stop()
	result := service.RelayStream(context.Background(), "sk-test", ChatRequest{Model: "gpt-4o-mini", Messages: []ChatMessage{{Role: "user", Content: "hi"}}, Stream: true}, "stream-3", "trace", &streamBuffer{})
	log := waitLog(t, service)
	if result.HTTPStatus != http.StatusOK || log.Status != "billing_uncertain" || log.TotalTokens != 0 {
		t.Fatalf("unexpected uncertain stream: %+v %+v", result, log)
	}
}

func (unauthorizedStore) AuthenticateAPIKey(context.Context, string) (identity.APIKey, identity.User, string, error) {
	return identity.APIKey{}, identity.User{}, "", errors.New("invalid api key")
}
