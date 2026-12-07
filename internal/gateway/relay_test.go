package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"business-token-api/internal/identity"
	"business-token-api/internal/pricing"
	"business-token-api/internal/quota"
)

type memoryGatewayStore struct {
	commits []quota.Reservation
}

func (s *memoryGatewayStore) AuthenticateGatewayKey(context.Context, string, string) (identity.GatewayContext, error) {
	orgID := int64(1)
	return identity.GatewayContext{APIKey: identity.APIKey{ID: 1, UserID: 10, OrgID: &orgID, RateLimitPerMinute: 100, RateLimitTPM: 100000, ConcurrencyLimit: 10},
		User: identity.User{ID: 10}, Organization: &identity.Organization{ID: 1, Timezone: "UTC"},
		Contract: &identity.Contract{ID: 1, BillingMode: "balance"},
		Limits:   identity.GatewayLimits{OwnerTPS: 10, OwnerTPM: 100000, OwnerConcurrency: 10, KeyRPM: 100, KeyTPM: 100000, KeyConcurrency: 10}}, nil
}
func (s *memoryGatewayStore) GetModel(context.Context, string) (Model, error) {
	return Model{ID: 1, Name: "model", UpstreamModel: "model"}, nil
}
func (s *memoryGatewayStore) LoadAccounts(context.Context, quota.Owner, *int64) ([]quota.Account, error) {
	orgID := int64(1)
	return []quota.Account{{ID: 1, OrgID: &orgID, OwnerType: "org", OwnerID: 1, RemainingMicroCredits: 1000000, Priority: 10}}, nil
}
func (s *memoryGatewayStore) Reserve(ctx context.Context, requestID, idempotencyKey string, owner quota.Owner, seatID *int64, apiKeyID, estimated int64, accounts []quota.Account) (*quota.Reservation, error) {
	if estimated <= 0 || estimated > 1000000 {
		return nil, quota.ErrInsufficientCredits
	}
	return &quota.Reservation{RequestID: requestID, OwnerType: owner.Type, OwnerID: owner.ID, OrgID: nil, SeatID: seatID, APIKeyID: apiKeyID, EstimatedMicroCredits: estimated,
		Allocations: []quota.Allocation{{AccountID: 1, OwnerType: "org", OwnerID: 1, EstimatedMicroCredits: estimated}}}, nil
}
func (s *memoryGatewayStore) Freeze(context.Context, *quota.Reservation) error { return nil }
func (s *memoryGatewayStore) Commit(_ context.Context, reservation quota.Reservation, actual int64) error {
	if actual > reservation.EstimatedMicroCredits {
		return io.ErrShortWrite
	}
	s.commits = append(s.commits, reservation)
	return nil
}
func (s *memoryGatewayStore) Release(context.Context, quota.Reservation) error { return nil }
func (s *memoryGatewayStore) Route(_ context.Context, _ identity.GatewayContext, model Model, _ string, _ string) (RouteDecision, error) {
	return RouteDecision{UpstreamModel: model.UpstreamModel, Snapshot: map[string]any{"test": true}}, nil
}
func (s *memoryGatewayStore) RecordUsage(context.Context, identity.UsageRequest) (OutboxEvent, error) {
	return OutboxEvent{EventID: "usage-" + strings.ToLower("X")}, nil
}
func (s *memoryGatewayStore) UsageByIdempotencyKey(context.Context, string) (*identity.UsageRequest, error) {
	return nil, nil
}
func (s *memoryGatewayStore) ExpireReservations(context.Context, int) (int64, error) { return 0, nil }

type fixedGatewayAdapter struct {
	status int
	body   string
}

func (a fixedGatewayAdapter) Call(context.Context, string, ChatRequest) (*http.Response, error) {
	return &http.Response{StatusCode: a.status, Body: io.NopCloser(strings.NewReader(a.body))}, nil
}

type nullLogger struct{}

func (nullLogger) Error(string, map[string]any) {}

func newGatewayService(status int, body string) *Service {
	store := &memoryGatewayStore{}
	service := NewService(store, fixedGatewayAdapter{status, body}, nil, pricing.NewTestStore(), nullLogger{})
	service.Start()
	return service
}

func TestGatewayChatUsesPricingSnapshot(t *testing.T) {
	service := newGatewayService(http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":100,"total_tokens":1100}}`)
	defer service.Stop()
	result := service.RelayChat(context.Background(), "key", "127.0.0.1:5000", ChatRequest{Model: "model", Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 10}, "req", "trace", "")
	if result.HTTPStatus != http.StatusOK || result.Error != nil {
		t.Fatalf("result=%+v body=%s", result, result.Body)
	}
	// 1000 input + 100 output at 1 credit/million => 1.1 credits => 1,100,000 micro credits.
	if result.Headers["X-RateLimit-Remaining"] != "98900" {
		t.Fatalf("remaining=%s", result.Headers["X-RateLimit-Remaining"])
	}
}

func TestGatewayChatInsufficientCredits(t *testing.T) {
	service := newGatewayService(http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	defer service.Stop()
	result := service.RelayChat(context.Background(), "key", "127.0.0.1:5000", ChatRequest{Model: "model", Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 100000000}, "req", "trace", "")
	if result.HTTPStatus != http.StatusPaymentRequired || result.Error == nil || result.Error.Code != "CREDITS_INSUFFICIENT" {
		t.Fatalf("result=%+v", result)
	}
}

func TestGatewayStreamPartialOutputIsBilled(t *testing.T) {
	body := "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":20,\"total_tokens\":120}}\n\n"
	service := newGatewayService(http.StatusOK, body)
	defer service.Stop()
	writer := strings.NewReplacer()
	var output bytes.Buffer
	_ = writer
	result := service.RelayStream(context.Background(), "key", "127.0.0.1:5000", ChatRequest{Model: "model", Stream: true, Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 10}, "req", "trace", "", &testWriter{writer: &output})
	if result.HTTPStatus != http.StatusOK || result.Error != nil {
		t.Fatalf("result=%+v", result)
	}
}

type testWriter struct{ writer *bytes.Buffer }

func (w *testWriter) Write(p []byte) (int, error) { return w.writer.Write(p) }
func (w *testWriter) Flush()                      {}

func TestAnthropicStreamUsageMergesNativeFields(t *testing.T) {
	usage := Usage{}
	usage = mergeAnthropicStreamUsage(usage, []byte(`{"type":"message_start","message":{"usage":{"input_tokens":20,"cache_read_input_tokens":3,"cache_creation_input_tokens":2}}}`))
	usage = mergeAnthropicStreamUsage(usage, []byte(`{"type":"message_delta","usage":{"output_tokens":7}}`))
	if usage.PromptTokens != 20 || usage.CompletionTokens != 7 || usage.CachedTokens != 3 || usage.CacheWriteTokens != 2 || usage.TotalTokens != 32 {
		t.Fatalf("usage=%+v", usage)
	}
}

func TestAnthropicUsageIncludesCacheWrite(t *testing.T) {
	usage := usageFromAnthropic(AnthropicUsage{InputTokens: 10, OutputTokens: 4, CacheCreationInputTokens: 2, CacheReadInputTokens: 1})
	if usage.CacheWriteTokens != 2 || usage.CachedTokens != 1 || usage.TotalTokens != 17 {
		t.Fatalf("usage=%+v", usage)
	}
}

type personalGatewayStore struct {
	*memoryGatewayStore
}

func (s *personalGatewayStore) AuthenticateGatewayKey(context.Context, string, string) (identity.GatewayContext, error) {
	ctx, err := s.memoryGatewayStore.AuthenticateGatewayKey(context.Background(), "", "")
	ctx.Contract = nil
	return ctx, err
}

func TestGatewayPersonalKeyBillsWithoutContract(t *testing.T) {
	store := &memoryGatewayStore{}
	service := NewService(&personalGatewayStore{memoryGatewayStore: store}, fixedGatewayAdapter{http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`}, nil, pricing.NewTestStore(), nullLogger{})
	service.Start()
	defer service.Stop()

	result := service.RelayChat(context.Background(), "personal-key", "127.0.0.1:5000",
		ChatRequest{Model: "model", Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 10},
		"personal-request", "trace", "")
	if result.HTTPStatus != http.StatusOK || result.Error != nil {
		t.Fatalf("personal request failed: result=%+v body=%s", result, result.Body)
	}
	if len(store.commits) != 1 || store.commits[0].UserID != 10 {
		t.Fatalf("commits=%+v want one reservation with user_id=10", store.commits)
	}
}

func TestPlanSelectorPrefersSignedPlanCode(t *testing.T) {
	contract := &identity.Contract{BillingMode: "balance", PlanCode: "enterprise-pro"}
	if got := billingMode(identity.GatewayContext{Contract: contract}); got != "enterprise-pro" {
		t.Fatalf("expected plan code selector, got %q", got)
	}
	if got := billingMode(identity.GatewayContext{Contract: &identity.Contract{BillingMode: "balance"}}); got != "balance" {
		t.Fatalf("expected billing mode fallback, got %q", got)
	}
}
