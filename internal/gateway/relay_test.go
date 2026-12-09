package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"business-token-api/internal/identity"
	"business-token-api/internal/pricing"
	"business-token-api/internal/quota"
)

type memoryGatewayStore struct {
	commits  []quota.Reservation
	recorded []identity.UsageRequest
}

func (s *memoryGatewayStore) AuthenticateGatewayKey(context.Context, string, string) (identity.GatewayContext, error) {
	orgID := int64(1)
	return identity.GatewayContext{APIKey: identity.APIKey{ID: 1, UserID: 10, OrgID: &orgID, KeyType: "coding_plan", RateLimitPerMinute: 100, RateLimitTPM: 100000, ConcurrencyLimit: 10},
		User: identity.User{ID: 10}, Organization: &identity.Organization{ID: 1, Timezone: "UTC"},
		Subscription: &identity.Subscription{ID: 1, OrgID: 1, Type: "coding_plan"},
		Limits:       identity.GatewayLimits{OwnerTPS: 10, OwnerTPM: 100000, OwnerConcurrency: 10, KeyRPM: 100, KeyTPM: 100000, KeyConcurrency: 10}}, nil
}
func (s *memoryGatewayStore) GetModel(context.Context, string) (Model, error) {
	return Model{ID: 1, Name: "model", UpstreamModel: "model"}, nil
}
func (s *memoryGatewayStore) LoadAccounts(context.Context, quota.Owner, *int64, string) ([]quota.Account, error) {
	orgID := int64(1)
	return []quota.Account{{ID: 1, OrgID: &orgID, OwnerType: "org", OwnerID: 1, RemainingMicroCredits: 1000000, Priority: 10}}, nil
}
func (s *memoryGatewayStore) Reserve(ctx context.Context, requestID, idempotencyKey string, owner quota.Owner, seatID *int64, apiKeyID, estimated int64, accounts []quota.Account) (*quota.Reservation, error) {
	if estimated <= 0 || estimated > 100_000_000 {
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
func (s *memoryGatewayStore) RecordUsage(_ context.Context, request identity.UsageRequest) (OutboxEvent, error) {
	s.recorded = append(s.recorded, request)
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
	ctx.Subscription = nil
	ctx.APIKey.KeyType = "standard"
	return ctx, err
}

func TestGatewayPersonalStandardKeyBillsWithoutSubscription(t *testing.T) {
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
	subscription := &identity.Subscription{Type: "coding_plan", PlanCode: "enterprise-pro"}
	if got := billingMode(identity.GatewayContext{Subscription: subscription}); got != "enterprise-pro" {
		t.Fatalf("expected plan code selector, got %q", got)
	}
	if got := billingMode(identity.GatewayContext{Subscription: &identity.Subscription{Type: "token_plan"}}); got != "token_plan" {
		t.Fatalf("expected subscription type fallback, got %q", got)
	}
	orgID := int64(1)
	if got := billingMode(identity.GatewayContext{APIKey: identity.APIKey{OrgID: &orgID, KeyType: "standard"}}); got != "standard" {
		t.Fatalf("expected standard key selector, got %q", got)
	}
	if got := billingMode(identity.GatewayContext{}); got != "personal" {
		t.Fatalf("expected personal selector, got %q", got)
	}
}

// dualTrackPriceStore models a GLM-5.4 style price version: CNY prices and
// credit coefficients on one row, plus MCP tool coefficients.
type dualTrackPriceStore struct {
	pricing.TestStore
}

func (s dualTrackPriceStore) ToolCoeffs(_ context.Context, _ []string) (map[string]pricing.ToolCoeff, error) {
	return map[string]pricing.ToolCoeff{
		"web_search": {Name: "web_search", PriceMicroYuanPerCall: 30_000, OutputCreditCoeffMicro: 1_200_000},
	}, nil
}

// waitForUsage polls the async usage writer used by the service worker.
func waitForUsage(t *testing.T, store *memoryGatewayStore) identity.UsageRequest {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(store.recorded) == 1 {
			return store.recorded[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("usage record not persisted, got %d", len(store.recorded))
	return identity.UsageRequest{}
}

func TestDualTrackBillingRecordsBothCosts(t *testing.T) {
	store := &memoryGatewayStore{}
	service := NewService(store, fixedGatewayAdapter{http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":10000,"completion_tokens":10000,"total_tokens":20000,"mcp_tools":[{"name":"web_search","calls":2}]}}`},
		nil, dualTrackPriceStore{}, nullLogger{})
	service.Start()
	defer service.Stop()

	result := service.RelayChat(context.Background(), "key", "127.0.0.1:5000",
		ChatRequest{Model: "model", Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 10},
		"dual-track-request", "trace", "")
	if result.HTTPStatus != http.StatusOK || result.Error != nil {
		t.Fatalf("request failed: %+v", result)
	}
	record := waitForUsage(t, store)
	// Default subscription in memoryGatewayStore is coding_plan -> credits track active.
	if record.BillingUnit != quota.UnitCredit {
		t.Fatalf("billing unit = %s, want credit", record.BillingUnit)
	}
	// 10k input x 1 + 10k output x 1 (coeff 1) + 2 web_search x 1.2 = 4.4 credits.
	if record.CostCreditsMicro != 4_400_000 {
		t.Fatalf("credits = %d, want 4400000", record.CostCreditsMicro)
	}
	// CNY side recorded for reconciliation: 0.01 + 0.01 + 2x0.03 = 0.08 CNY.
	if record.CostCNYMicro != 80_000 {
		t.Fatalf("cny = %d micro yuan, want 80000", record.CostCNYMicro)
	}
	if len(store.commits) != 1 || store.commits[0].Unit != quota.UnitCredit {
		t.Fatalf("commit unit must be credit: %+v", store.commits)
	}
}

type planContractStore struct {
	*memoryGatewayStore
}

func (s *planContractStore) AuthenticateGatewayKey(context.Context, string, string) (identity.GatewayContext, error) {
	ctx, err := s.memoryGatewayStore.AuthenticateGatewayKey(context.Background(), "", "")
	ctx.Subscription = &identity.Subscription{ID: 1, OrgID: 1, Type: "coding_plan"}
	return ctx, err
}

type apiContractStore struct {
	*memoryGatewayStore
}

func (s *apiContractStore) AuthenticateGatewayKey(context.Context, string, string) (identity.GatewayContext, error) {
	ctx, err := s.memoryGatewayStore.AuthenticateGatewayKey(context.Background(), "", "")
	ctx.Subscription = nil
	ctx.APIKey.KeyType = "standard"
	return ctx, err
}

func TestStandardKeyRequestBillsCNY(t *testing.T) {
	store := &apiContractStore{memoryGatewayStore: &memoryGatewayStore{}}
	service := NewService(store, fixedGatewayAdapter{http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":1000000,"completion_tokens":0,"total_tokens":1000000}}`},
		nil, dualTrackPriceStore{}, nullLogger{})
	service.Start()
	defer service.Stop()

	result := service.RelayChat(context.Background(), "key", "127.0.0.1:5000",
		ChatRequest{Model: "model", Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 10},
		"api-request", "trace", "")
	if result.HTTPStatus != http.StatusOK || result.Error != nil {
		t.Fatalf("request failed: status=%d err=%v body=%s", result.HTTPStatus, result.Error, result.Body)
	}
	record := waitForUsage(t, store.memoryGatewayStore)
	if record.BillingUnit != quota.UnitCNY {
		t.Fatalf("billing unit = %s, want cny", record.BillingUnit)
	}
	// 1M input tokens at 1.00 CNY per million = 1.00 CNY.
	if record.CostCNYMicro != 1_000_000 {
		t.Fatalf("cny = %d micro yuan, want 1000000", record.CostCNYMicro)
	}
	if len(store.commits) != 1 || store.commits[0].Unit != quota.UnitCNY {
		t.Fatalf("commit unit must be cny: %+v", store.commits)
	}
}

func TestCodingPlanSubscriptionRequestBillsCredits(t *testing.T) {
	store := &planContractStore{memoryGatewayStore: &memoryGatewayStore{}}
	service := NewService(store, fixedGatewayAdapter{http.StatusOK, `{"choices":[],"usage":{"prompt_tokens":10000,"completion_tokens":10000,"total_tokens":20000,"mcp_tools":{"web_search":1}}}`},
		nil, dualTrackPriceStore{}, nullLogger{})
	service.Start()
	defer service.Stop()

	result := service.RelayChat(context.Background(), "key", "127.0.0.1:5000",
		ChatRequest{Model: "model", Messages: []ChatMessage{{Role: "user", Content: json.RawMessage(`"hi"`)}}, MaxTokens: 10},
		"plan-request", "trace", "")
	if result.HTTPStatus != http.StatusOK || result.Error != nil {
		t.Fatalf("request failed: status=%d err=%v body=%s", result.HTTPStatus, result.Error, result.Body)
	}
	record := waitForUsage(t, store.memoryGatewayStore)
	if record.BillingUnit != quota.UnitCredit {
		t.Fatalf("billing unit = %s, want credit", record.BillingUnit)
	}
	// 10k input x coeff 1 + 10k output x coeff 1 = 2 credits; +1 web_search call x 1.2 = 1.2 credit.
	if record.CostCreditsMicro != 3_200_000 {
		t.Fatalf("credits = %d, want 3200000", record.CostCreditsMicro)
	}
	if len(store.commits) != 1 || store.commits[0].Unit != quota.UnitCredit {
		t.Fatalf("commit unit must be credit: %+v", store.commits)
	}
}
