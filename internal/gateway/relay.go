package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"business-token-api/internal/identity"
	"business-token-api/internal/pricing"
	"business-token-api/internal/quota"
	"business-token-api/internal/ratelimit"
)

const (
	ProtocolOpenAICompatible = "openai_compatible"
	ProtocolAnthropic        = "anthropic"
)

type ChatMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content,omitempty"`
}

type ToolDefinition struct {
	Type     string          `json:"type"`
	Function json.RawMessage `json:"function,omitempty"`
}

type ChatRequest struct {
	Model         string           `json:"model"`
	Messages      []ChatMessage    `json:"messages"`
	Stream        bool             `json:"stream,omitempty"`
	MaxTokens     int              `json:"max_tokens,omitempty"`
	Temperature   *float64         `json:"temperature,omitempty"`
	Tools         []ToolDefinition `json:"tools,omitempty"`
	ToolChoice    json.RawMessage  `json:"tool_choice,omitempty"`
	StreamOptions map[string]any   `json:"stream_options,omitempty"`
}

type UsageDetails struct {
	CachedTokens int64 `json:"cached_tokens"`
}

type Usage struct {
	PromptTokens           int64                `json:"prompt_tokens"`
	CompletionTokens       int64                `json:"completion_tokens"`
	TotalTokens            int64                `json:"total_tokens"`
	PromptTokensDetails    *UsageDetails        `json:"prompt_tokens_details,omitempty"`
	CompletionTokenDetails *UsageDetails        `json:"completion_tokens_details,omitempty"`
	CachedTokens           int64                `json:"cached_tokens"`
	CacheWriteTokens       int64                `json:"cache_write_tokens"`
	ToolTokens             int64                `json:"tool_tokens"`
	MCPTools               pricing.ToolCallList `json:"mcp_tools,omitempty"`
}

type ChatResponse struct {
	ID      string       `json:"id,omitempty"`
	Object  string       `json:"object,omitempty"`
	Created int64        `json:"created,omitempty"`
	Model   string       `json:"model,omitempty"`
	Choices []any        `json:"choices,omitempty"`
	Usage   Usage        `json:"usage"`
	Error   *OpenAIError `json:"error,omitempty"`
}

type OpenAIError struct {
	Message string `json:"message"`
	Type    string `json:"type,omitempty"`
	Code    string `json:"code,omitempty"`
}

type Result struct {
	HTTPStatus int
	Body       []byte
	Headers    map[string]string
	Error      *identity.PolicyError
	RequestID  string
	TraceID    string
	Decision   RouteDecision
}

type Store interface {
	AuthenticateGatewayKey(ctx context.Context, plaintext, remoteAddr string) (identity.GatewayContext, error)
	GetModel(ctx context.Context, name string) (Model, error)
	LoadAccounts(ctx context.Context, owner quota.Owner, seatID *int64, unit string) ([]quota.Account, error)
	Reserve(ctx context.Context, requestID, idempotencyKey string, owner quota.Owner, seatID *int64, apiKeyID, estimated int64, accounts []quota.Account) (*quota.Reservation, error)
	Freeze(ctx context.Context, reservation *quota.Reservation) error
	Commit(ctx context.Context, reservation quota.Reservation, actual int64) error
	Release(ctx context.Context, reservation quota.Reservation) error
	Route(ctx context.Context, gateway identity.GatewayContext, model Model, region string, protocol string) (RouteDecision, error)
	RecordUsage(ctx context.Context, request identity.UsageRequest) (OutboxEvent, error)
	UsageByIdempotencyKey(ctx context.Context, key string) (*identity.UsageRequest, error)
}

type Adapter interface {
	Call(ctx context.Context, upstreamModel string, request ChatRequest) (*http.Response, error)
}

type AdapterFactory interface {
	AdapterFor(decision RouteDecision, defaultAdapter Adapter) Adapter
}

type Limiter interface {
	Allow(ctx context.Context, owner ratelimit.Scope, seatID *int64, apiKeyID, estimatedTokens int64, l ratelimit.GatewayLimits) error
	AdjustTPM(ctx context.Context, owner ratelimit.Scope, seatID *int64, apiKeyID, estimated, actual int64)
	ReleaseConcurrency(ctx context.Context, owner ratelimit.Scope, seatID *int64, apiKeyID int64)
}

type PriceStore interface {
	Price(ctx context.Context, model string, priceVersionID int64) (pricing.Price, error)
	Ratios(ctx context.Context, orgID int64, model, planSelector, seatSelector, scene string) ([]pricing.Ratio, error)
	ResolveScene(ctx context.Context, orgID int64, at time.Time) (pricing.SceneResolution, error)
	ToolCoeffs(ctx context.Context, names []string) (map[string]pricing.ToolCoeff, error)
}

type Metrics struct {
	Active int `json:"active"`
	Peak   int `json:"peak"`
	Total  int `json:"total"`
}

type Service struct {
	store                   Store
	defaultAdapter          Adapter
	defaultAnthropicAdapter *AnthropicAdapter
	factory                 AdapterFactory
	limiter                 Limiter
	prices                  PriceStore
	logger                  interface{ Error(string, map[string]any) }
	queue                   chan identity.UsageRequest
	stop                    chan struct{}
	done                    chan struct{}
	once                    sync.Once
	metricsMutex            sync.Mutex
	active, peak, total     int
}

func NewService(store Store, defaultAdapter Adapter, limiter Limiter, prices PriceStore, logger interface{ Error(string, map[string]any) }) *Service {
	return NewServiceWithAdapters(store, defaultAdapter, NewAnthropicAdapter("", "", 30*time.Second), limiter, prices, logger)
}

func NewServiceWithAdapters(store Store, defaultAdapter Adapter, anthropicAdapter *AnthropicAdapter, limiter Limiter, prices PriceStore, logger interface{ Error(string, map[string]any) }) *Service {
	return &Service{store: store, defaultAdapter: defaultAdapter, defaultAnthropicAdapter: anthropicAdapter, limiter: limiter, prices: prices, logger: logger,
		queue: make(chan identity.UsageRequest, 1024), stop: make(chan struct{}), done: make(chan struct{})}
}

func (s *Service) Start() {
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.stop:
				{
					for {
						select {
						case request := <-s.queue:
							s.write(request)
						default:
							return
						}
					}
				}
			case request := <-s.queue:
				s.write(request)
			}
		}
	}()
}

func (s *Service) Stop() { s.once.Do(func() { close(s.stop) }); <-s.done }

func (s *Service) StreamMetrics() Metrics {
	s.metricsMutex.Lock()
	defer s.metricsMutex.Unlock()
	return Metrics{s.active, s.peak, s.total}
}

func (s *Service) begin() {
	s.metricsMutex.Lock()
	defer s.metricsMutex.Unlock()
	s.active++
	s.total++
	if s.active > s.peak {
		s.peak = s.active
	}
}
func (s *Service) end() {
	s.metricsMutex.Lock()
	defer s.metricsMutex.Unlock()
	if s.active > 0 {
		s.active--
	}
}
func (s *Service) record(request identity.UsageRequest) {
	select {
	case s.queue <- request:
	default:
		s.logger.Error("usage request queue is full; persisting inline", map[string]any{"request_id": request.RequestID})
		s.write(request)
	}
}
func (s *Service) write(request identity.UsageRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := s.store.RecordUsage(ctx, request); err != nil {
		s.logger.Error("write usage request failed", map[string]any{"request_id": request.RequestID, "error": err.Error()})
	}
}

func policyResult(err error, requestID, traceID string) Result {
	var policy *identity.PolicyError
	if errors.As(err, &policy) {
		return Result{HTTPStatus: policy.Status, RequestID: requestID, TraceID: traceID,
			Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID},
			Error:   &identity.PolicyError{Status: policy.Status, Code: policy.Code, Message: policy.Message, RetryAfter: policy.RetryAfter}}
	}
	return Result{HTTPStatus: http.StatusInternalServerError, RequestID: requestID, TraceID: traceID, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID},
		Error: &identity.PolicyError{Status: 500, Code: "GATEWAY_ERROR", Message: "gateway internal error"}}
}

func gatewayResult(status int, code, message, requestID, traceID string) Result {
	err := &identity.PolicyError{Status: status, Code: code, Message: message}
	body, _ := json.Marshal(map[string]any{"error": OpenAIError{Message: message, Type: "gateway_error", Code: code}})
	return Result{HTTPStatus: status, Body: body, RequestID: requestID, TraceID: traceID,
		Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}, Error: err}
}

func (s *Service) resultHeaders(result *Result, orgID int64, estimated int64, limits ratelimit.GatewayLimits) {
	if result.Headers == nil {
		result.Headers = map[string]string{}
	}
	result.Headers["X-Gateway-Request-Id"] = result.RequestID
	result.Headers["X-Gateway-Trace-Id"] = result.TraceID
	result.Headers["X-RateLimit-Limit"] = strconv.FormatInt(limits.OwnerTPM, 10)
	remaining := limits.OwnerTPM - estimated
	if remaining < 0 {
		remaining = 0
	}
	result.Headers["X-RateLimit-Remaining"] = strconv.FormatInt(remaining, 10)
	result.Headers["X-RateLimit-Reset"] = strconv.FormatInt(time.Now().Truncate(time.Minute).Add(time.Minute).Unix(), 10)
}

func (s *Service) prepare(ctx context.Context, apiKey, clientIP string, request ChatRequest, requestID, traceID, idempotencyKey, protocol string) (identity.GatewayContext, Model, RouteDecision, ratelimit.GatewayLimits, *quota.Reservation, Result) {
	if idempotencyKey != "" {
		if _, err := s.store.UsageByIdempotencyKey(ctx, idempotencyKey); err == nil {
			return identity.GatewayContext{}, Model{}, RouteDecision{}, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "idempotency key already used", requestID, traceID)
		}
	}
	gatewayCtx, err := s.store.AuthenticateGatewayKey(ctx, apiKey, clientIP)
	if err != nil {
		return gatewayCtx, Model{}, RouteDecision{}, ratelimit.GatewayLimits{}, nil, policyResult(err, requestID, traceID)
	}
	model, err := s.store.GetModel(ctx, request.Model)
	if err != nil {
		return gatewayCtx, model, RouteDecision{}, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusBadRequest, "MODEL_NOT_ALLOWED", "model is not available", requestID, traceID)
	}
	if !modelAllowed(gatewayCtx.APIKey.AllowedModels, request.Model) {
		return gatewayCtx, model, RouteDecision{}, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusForbidden, "MODEL_NOT_ALLOWED", "model is not allowed for this API key", requestID, traceID)
	}
	if gatewayCtx.Contract != nil && len(gatewayCtx.Contract.PlanModels) > 0 && !modelAllowed(gatewayCtx.Contract.PlanModels, request.Model) {
		return gatewayCtx, model, RouteDecision{}, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusForbidden, "MODEL_NOT_ALLOWED", "model is not allowed for the signed plan", requestID, traceID)
	}
	decision, err := s.store.Route(ctx, gatewayCtx, model, clientRegion(clientIP), protocol)
	if errors.Is(err, ErrModelProtocolUnsupported) {
		return gatewayCtx, model, RouteDecision{}, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusBadRequest, "PROTOCOL_NOT_SUPPORTED", "model does not support request protocol", requestID, traceID)
	}
	if errors.Is(err, ErrNoProtocolRoute) {
		return gatewayCtx, model, RouteDecision{}, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusConflict, "MODEL_ROUTE_UNAVAILABLE", "model has no available channel for protocol", requestID, traceID)
	}
	if err != nil {
		return gatewayCtx, model, decision, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusInternalServerError, "ROUTE_ERROR", "model route unavailable", requestID, traceID)
	}
	if _, priceErr := s.prices.Price(ctx, model.Name, decision.PriceVersionID); priceErr != nil {
		return gatewayCtx, model, decision, ratelimit.GatewayLimits{}, nil, gatewayResult(http.StatusConflict, "PRICING_UNAVAILABLE", "model price version unavailable", requestID, traceID)
	}
	estimatedTokens := estimateTokens(request)
	owner := gatewayOwnerScope(gatewayCtx)
	limits := ratelimit.GatewayLimits{
		OwnerTPS: gatewayCtx.Limits.OwnerTPS, OwnerRPM: gatewayCtx.Limits.OwnerRPM, OwnerTPM: gatewayCtx.Limits.OwnerTPM, OwnerConcurrency: gatewayCtx.Limits.OwnerConcurrency,
		SeatTPS: gatewayCtx.Limits.SeatTPS, SeatTPM: gatewayCtx.Limits.SeatTPM, SeatConcurrency: gatewayCtx.Limits.SeatConcurrency,
		KeyRPM: gatewayCtx.Limits.KeyRPM, KeyTPM: gatewayCtx.Limits.KeyTPM, KeyConcurrency: gatewayCtx.Limits.KeyConcurrency,
	}
	unit := billingUnit(gatewayCtx)
	accounts, err := s.store.LoadAccounts(ctx, gatewayOwner(gatewayCtx), seatPointer(gatewayCtx.Seat), unit)
	if err != nil {
		return gatewayCtx, model, decision, limits, nil, gatewayResult(http.StatusInternalServerError, "QUOTA_ERROR", "quota unavailable", requestID, traceID)
	}
	estimatedCost := s.estimateCost(ctx, gatewayCtx, request, estimatedTokens, decision, unit)
	reservation, err := s.store.Reserve(ctx, requestID, idempotencyKey, gatewayOwner(gatewayCtx), seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, estimatedCost, accounts)
	if errors.Is(err, quota.ErrInsufficientCredits) {
		return gatewayCtx, model, decision, limits, nil, gatewayResult(http.StatusPaymentRequired, "CREDITS_INSUFFICIENT", "credits insufficient", requestID, traceID)
	}
	if err != nil {
		return gatewayCtx, model, decision, limits, nil, gatewayResult(http.StatusInternalServerError, "QUOTA_ERROR", "quota reservation failed", requestID, traceID)
	}
	reservation.UserID = gatewayCtx.User.ID
	reservation.Unit = unit
	if err := s.store.Freeze(ctx, reservation); err != nil {
		s.logger.Error("gateway quota freeze failed", map[string]any{"request_id": requestID, "error": err.Error()})
		_ = s.store.Release(ctx, *reservation)
		return gatewayCtx, model, decision, limits, nil, gatewayResult(http.StatusServiceUnavailable, "QUOTA_UNAVAILABLE", "quota service unavailable", requestID, traceID)
	}
	if s.limiter != nil {
		if err := s.limiter.Allow(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, estimatedTokens, limits); err != nil {
			_ = s.store.Release(ctx, *reservation)
			return gatewayCtx, model, decision, limits, nil, gatewayResult(http.StatusTooManyRequests, "RATE_LIMIT", "rate limit exceeded", requestID, traceID)
		}
	}
	return gatewayCtx, model, decision, limits, reservation, Result{}
}

func (s *Service) RelayChat(ctx context.Context, apiKey, clientIP string, request ChatRequest, requestID, traceID, idempotencyKey string) Result {
	if request.Stream {
		return gatewayResult(http.StatusBadRequest, "STREAM_REQUIRED", "use stream handler", requestID, traceID)
	}
	gatewayCtx, model, decision, limits, reservation, rejected := s.prepare(ctx, apiKey, clientIP, request, requestID, traceID, idempotencyKey, ProtocolOpenAICompatible)
	if rejected.Error != nil {
		return rejected
	}
	owner := gatewayOwnerScope(gatewayCtx)
	preResultHeaders(&rejected, reservation.EstimatedMicroCredits, limits)
	start := time.Now()
	adapter := s.defaultAdapter
	if decision.BaseURL != "" {
		adapter = NewOpenAICompatibleAdapter(decision.BaseURL, decision.APIKey, 30*time.Second)
	}
	response, err := adapter.Call(TraceContext(ctx, traceID), decision.UpstreamModel, request)
	latency := int(time.Since(start).Milliseconds())
	usageRequest := identity.UsageRequest{RequestID: requestID, IDempotencyKey: idempotencyKey, TraceID: traceID, OrgID: gatewayCtx.APIKey.OrgID,
		SeatID: seatPointer(gatewayCtx.Seat), UserID: gatewayCtx.User.ID, APIKeyID: gatewayCtx.APIKey.ID, ProjectID: gatewayCtx.APIKey.ProjectID,
		ModelID: model.ID, Model: model.Name, UpstreamModel: decision.UpstreamModel, RouteSnapshot: decision.Snapshot, Protocol: decision.Protocol, ChannelID: decision.ChannelID, BindingID: decision.BindingID, RatioMicro: decision.RatioMicro, PriceVersionID: decision.PriceVersionID, LatencyMS: latency}
	s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
	if err != nil {
		status := "error"
		code := "UPSTREAM_ERROR"
		httpStatus := http.StatusBadGateway
		if errors.Is(err, context.Canceled) {
			status = "canceled"
			code = "REQUEST_CANCELED"
			httpStatus = 499
		}
		usageRequest.Status = status
		usageRequest.ErrorCode = code
		usageRequest.Error = err.Error()
		usageRequest.BillingStatus = "not_applicable"
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		return gatewayResult(httpStatus, code, "model request failed", requestID, traceID)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if err != nil {
		usageRequest.Status = "error"
		usageRequest.ErrorCode = "UPSTREAM_READ_FAILED"
		usageRequest.Error = err.Error()
		usageRequest.UpstreamStatus = &response.StatusCode
		usageRequest.BillingStatus = "not_applicable"
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		return gatewayResult(http.StatusBadGateway, "UPSTREAM_READ_FAILED", "upstream response read failed", requestID, traceID)
	}
	chatResponse := ChatResponse{}
	parseErr := json.Unmarshal(body, &chatResponse)
	if response.StatusCode >= http.StatusBadRequest || parseErr != nil || response.StatusCode < http.StatusBadRequest && chatResponse.Usage.TotalTokens == 0 {
		message := "upstream error"
		if parseErr == nil && chatResponse.Error != nil {
			message = chatResponse.Error.Message
		}
		usageRequest.Status = "error"
		usageRequest.UpstreamStatus = &response.StatusCode
		usageRequest.ErrorCode = "UPSTREAM_ERROR"
		usageRequest.Error = message
		usageRequest.BillingStatus = "not_applicable"
		usageRequest.InputTokens = chatResponse.Usage.PromptTokens
		usageRequest.OutputTokens = chatResponse.Usage.CompletionTokens
		usageRequest.TotalTokens = chatResponse.Usage.TotalTokens
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		if response.StatusCode < http.StatusBadRequest {
			return gatewayResult(http.StatusBadGateway, "INVALID_UPSTREAM_RESPONSE", "invalid upstream response", requestID, traceID)
		}
		errorBody, _ := json.Marshal(map[string]any{"error": OpenAIError{Message: message, Type: "upstream_error", Code: "UPSTREAM_ERROR"}})
		return Result{HTTPStatus: response.StatusCode, Body: errorBody, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	usage := usageFromResponse(chatResponse.Usage)
	billing := s.calculate(ctx, gatewayCtx, model.Name, usage, decision)
	usageRequest.Status = "success"
	usageRequest.UpstreamStatus = &response.StatusCode
	usageRequest.InputTokens = usage.PromptTokens
	usageRequest.OutputTokens = usage.CompletionTokens
	usageRequest.CachedTokens = usage.CachedTokens
	usageRequest.CacheWriteTokens = usage.CacheWriteTokens
	usageRequest.ToolTokens = usage.ToolTokens
	usageRequest.TotalTokens = usage.TotalTokens
	billing.applyTo(&usageRequest)
	usageRequest.BillingStatus = "pending"
	if s.limiter != nil {
		s.limiter.AdjustTPM(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, estimateTokens(request), usage.TotalTokens)
	}
	if err := s.ensureReservation(ctx, gatewayCtx, reservation, billing.final); err != nil {
		usageRequest.Status = "billing_uncertain"
		usageRequest.ErrorCode = "QUOTA_TOPUP_FAILED"
		usageRequest.Error = err.Error()
		usageRequest.BillingStatus = "uncertain"
		s.record(usageRequest)
		return gatewayResult(http.StatusInternalServerError, "BILLING_ERROR", "billing finalization failed", requestID, traceID)
	}
	if reservation.EstimatedMicroCredits > 0 {
		reservation.Allocations = allocate(reservation.Allocations, billing.final)
	}
	if err := s.store.Commit(ctx, *reservation, billing.final); err != nil {
		usageRequest.Status = "billing_uncertain"
		usageRequest.ErrorCode = "BILLING_COMMIT_FAILED"
		usageRequest.Error = err.Error()
		usageRequest.BillingStatus = "uncertain"
		s.record(usageRequest)
		return gatewayResult(http.StatusInternalServerError, "BILLING_ERROR", "billing finalization failed", requestID, traceID)
	}
	usageRequest.BillingStatus = "committed"
	s.record(usageRequest)
	bodyCopy := make([]byte, len(body))
	copy(bodyCopy, body)
	return Result{HTTPStatus: http.StatusOK, Body: bodyCopy, RequestID: requestID, TraceID: traceID, Decision: decision,
		Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID,
			"X-RateLimit-Limit": strconv.FormatInt(limits.OwnerTPM, 10), "X-RateLimit-Remaining": strconv.FormatInt(maxInt64(limits.OwnerTPM-usage.TotalTokens, 0), 10),
			"X-RateLimit-Reset": strconv.FormatInt(time.Now().Truncate(time.Minute).Add(time.Minute).Unix(), 10)}}
}

func (s *Service) RelayStream(ctx context.Context, apiKey, clientIP string, request ChatRequest, requestID, traceID, idempotencyKey string, writer StreamWriter) Result {
	if !request.Stream {
		return gatewayResult(http.StatusBadRequest, "STREAM_REQUIRED", "stream must be true", requestID, traceID)
	}
	gatewayCtx, model, decision, limits, reservation, rejected := s.prepare(ctx, apiKey, clientIP, request, requestID, traceID, idempotencyKey, ProtocolOpenAICompatible)
	if rejected.Error != nil {
		return rejected
	}
	owner := gatewayOwnerScope(gatewayCtx)
	s.begin()
	defer s.end()
	_ = limits
	adapter := s.defaultAdapter
	if decision.BaseURL != "" {
		adapter = NewOpenAICompatibleAdapter(decision.BaseURL, decision.APIKey, 30*time.Second)
	}
	start := time.Now()
	response, err := adapter.Call(TraceContext(ctx, traceID), decision.UpstreamModel, request)
	usageRequest := identity.UsageRequest{RequestID: requestID, IDempotencyKey: idempotencyKey, TraceID: traceID, OrgID: gatewayCtx.APIKey.OrgID,
		SeatID: seatPointer(gatewayCtx.Seat), UserID: gatewayCtx.User.ID, APIKeyID: gatewayCtx.APIKey.ID, ProjectID: gatewayCtx.APIKey.ProjectID,
		ModelID: model.ID, Model: model.Name, UpstreamModel: decision.UpstreamModel, RouteSnapshot: decision.Snapshot, Protocol: decision.Protocol, ChannelID: decision.ChannelID, BindingID: decision.BindingID, RatioMicro: decision.RatioMicro, PriceVersionID: decision.PriceVersionID, Stream: true}
	if err != nil {
		s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
		status := "error"
		code := "UPSTREAM_ERROR"
		if errors.Is(err, context.Canceled) {
			status = "canceled"
			code = "REQUEST_CANCELED"
		}
		usageRequest.Status = status
		usageRequest.ErrorCode = code
		usageRequest.Error = err.Error()
		usageRequest.BillingStatus = "not_applicable"
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		if status == "canceled" {
			return gatewayResult(499, code, "request canceled by client", requestID, traceID)
		}
		return gatewayResult(http.StatusBadGateway, code, "model request failed", requestID, traceID)
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		message := "upstream error"
		chatResponse := ChatResponse{}
		if json.Unmarshal(body, &chatResponse) == nil && chatResponse.Error != nil {
			message = chatResponse.Error.Message
		}
		upstreamStatus := response.StatusCode
		usageRequest.Status = "error"
		usageRequest.UpstreamStatus = &upstreamStatus
		usageRequest.ErrorCode = "UPSTREAM_ERROR"
		usageRequest.Error = message
		usageRequest.LatencyMS = int(time.Since(start).Milliseconds())
		usageRequest.BillingStatus = "not_applicable"
		s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		bodyCopy, _ := json.Marshal(map[string]any{"error": OpenAIError{Message: message, Type: "upstream_error", Code: "UPSTREAM_ERROR"}})
		return Result{HTTPStatus: response.StatusCode, Body: bodyCopy, RequestID: requestID, TraceID: traceID, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	usage := Usage{}
	firstToken := -1
	receivedChunk := false
	completed := false
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		if firstToken < 0 {
			firstToken = int(time.Since(start).Milliseconds())
		}
		receivedChunk = true
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			completed = true
		} else if chunkUsage, err := parseStreamUsage([]byte(payload)); err == nil {
			usage = addUsage(usage, chunkUsage)
		}
		if _, err := writer.Write([]byte(line + "\n\n")); err != nil {
			s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
			upstreamStatus := response.StatusCode
			usageRequest.Status = "canceled"
			usageRequest.UpstreamStatus = &upstreamStatus
			usageRequest.ErrorCode = "CLIENT_DISCONNECTED"
			usageRequest.Error = err.Error()
			usageRequest.LatencyMS = int(time.Since(start).Milliseconds())
			usageRequest.FirstTokenLatencyMS = intPointer(firstToken)
			usageRequest.InputTokens = usage.PromptTokens
			usageRequest.OutputTokens = usage.CompletionTokens
			billing := s.calculate(ctx, gatewayCtx, model.Name, usage, decision)
			usageRequest.CachedTokens = usage.CachedTokens
			usageRequest.CacheWriteTokens = usage.CacheWriteTokens
			usageRequest.ToolTokens = usage.ToolTokens
			usageRequest.TotalTokens = usage.TotalTokens
			billing.applyTo(&usageRequest)
			usageRequest.BillingStatus = "pending"
			if usage.TotalTokens > 0 && reservation.EstimatedMicroCredits > 0 {
				reservation.Allocations = allocate(reservation.Allocations, billing.final)
				if err := s.store.Commit(ctx, *reservation, billing.final); err == nil {
					usageRequest.BillingStatus = "committed"
				}
			} else {
				_ = s.store.Release(ctx, *reservation)
				usageRequest.BillingStatus = "not_applicable"
			}
			s.record(usageRequest)
			return gatewayResult(499, "CLIENT_DISCONNECTED", "request canceled by client", requestID, traceID)
		}
		writer.Flush()
	}
	status := "success"
	errorCode := ""
	errorMessage := ""
	upstreamDisconnected := false
	if err := scanner.Err(); err != nil {
		upstreamDisconnected = true
		errorMessage = err.Error()
		status = streamEndStatus(receivedChunk, usage)
	} else if !completed {
		upstreamDisconnected = true
		errorMessage = "upstream stream ended before completion marker"
		status = streamEndStatus(receivedChunk, usage)
	}
	if status == "success" && usage.TotalTokens == 0 {
		status = "billing_uncertain"
		errorCode = "USAGE_MISSING"
		errorMessage = "stream completed without usage"
	}
	billing := s.calculate(ctx, gatewayCtx, model.Name, usage, decision)
	upstreamStatus := response.StatusCode
	usageRequest.Status = status
	usageRequest.UpstreamStatus = &upstreamStatus
	usageRequest.ErrorCode = errorCode
	usageRequest.Error = errorMessage
	usageRequest.LatencyMS = int(time.Since(start).Milliseconds())
	usageRequest.FirstTokenLatencyMS = intPointer(firstToken)
	usageRequest.UpstreamDisconnected = upstreamDisconnected
	usageRequest.InputTokens = usage.PromptTokens
	usageRequest.OutputTokens = usage.CompletionTokens
	usageRequest.CachedTokens = usage.CachedTokens
	usageRequest.CacheWriteTokens = usage.CacheWriteTokens
	usageRequest.ToolTokens = usage.ToolTokens
	usageRequest.TotalTokens = usage.TotalTokens
	billing.applyTo(&usageRequest)
	s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
	if s.limiter != nil {
		s.limiter.AdjustTPM(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, estimateTokens(request), usage.TotalTokens)
	}
	if status == "billing_uncertain" {
		usageRequest.BillingStatus = "uncertain"
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		return Result{HTTPStatus: http.StatusOK, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	if reservation.EstimatedMicroCredits > 0 {
		reservation.Allocations = allocate(reservation.Allocations, billing.final)
	}
	if err := s.store.Commit(ctx, *reservation, billing.final); err != nil {
		usageRequest.Status = "billing_uncertain"
		usageRequest.ErrorCode = "BILLING_COMMIT_FAILED"
		usageRequest.Error = err.Error()
		usageRequest.BillingStatus = "uncertain"
		s.record(usageRequest)
		return Result{HTTPStatus: http.StatusOK, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	usageRequest.BillingStatus = "committed"
	s.record(usageRequest)
	return Result{HTTPStatus: http.StatusOK, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
}

// requestBilling carries the dual-track cost of one request. unit selects the
// ledger that is actually charged; both unit costs are always recorded.
type requestBilling struct {
	unit         string
	base         int64
	final        int64
	costCNY      int64
	costCredits  int64
	priceVersion string
	ratioVersion string
	snapshot     map[string]any
}

func (b *requestBilling) applyTo(request *identity.UsageRequest) {
	if b == nil {
		return
	}
	request.BaseMicroCredits = b.base
	request.FinalMicroCredits = b.final
	request.BillingUnit = b.unit
	request.CostCNYMicro = b.costCNY
	request.CostCreditsMicro = b.costCredits
	request.PriceVersion = b.priceVersion
	request.RatioVersion = b.ratioVersion
	request.PriceSnapshot = b.snapshot
}

func toolNames(tools pricing.ToolCallList) []string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		if tool.Name != "" {
			names = append(names, tool.Name)
		}
	}
	return names
}

func (s *Service) calculate(ctx context.Context, gatewayCtx identity.GatewayContext, model string, usage Usage, decision RouteDecision) *requestBilling {
	price := pricing.Price{Version: "fallback-v1"}
	ratios := []pricing.Ratio{}
	if s.prices != nil {
		if loaded, err := s.prices.Price(ctx, model, decision.PriceVersionID); err == nil {
			price = loaded
		}
		planSelector := billingMode(gatewayCtx)
		seatSelector := "none"
		if gatewayCtx.Seat != nil {
			seatSelector = gatewayCtx.Seat.SeatType
		}
		resolution := s.sceneResolution(ctx, gatewayCtx)
		if loaded, err := s.prices.Ratios(ctx, orgIDValue(gatewayCtx), model, planSelector, seatSelector, resolution.Scene); err == nil {
			ratios = loaded
		}
		if decision.RatioMicro > 0 && decision.RatioMicro != pricing.MicroUnit {
			ratios = append(ratios, pricing.Ratio{Version: fmt.Sprintf("binding:%d:v%d", decision.BindingID, decision.RatioMicro), Scope: "channel_binding", Selector: strconv.FormatInt(decision.BindingID, 10), RatioMicro: decision.RatioMicro})
		}
	}
	tools := usage.MCPTools
	toolCoeffs, _ := s.prices.ToolCoeffs(ctx, toolNames(tools))
	tokenUsage := usageToPricing(usage)
	baseCNY, finalCNY := pricing.CalculateCNY(tokenUsage, tools, price, toolCoeffs, ratios)
	baseCredits, finalCredits := pricing.CalculateCredits(tokenUsage, tools, price, toolCoeffs, ratios)

	unit := billingUnit(gatewayCtx)
	base, final := baseCNY, finalCNY
	if unit == quota.UnitCredit {
		base, final = baseCredits, finalCredits
	}

	price.Version = pricing.Version(price, ratios)
	snapshot := pricing.Snapshot(price, ratios)
	if s.prices != nil {
		resolution := s.sceneResolution(ctx, gatewayCtx)
		snapshot["scene"] = resolution.Scene
		snapshot["scene_timezone"] = resolution.Timezone
		if resolution.ScheduleID > 0 {
			snapshot["scene_schedule_id"] = resolution.ScheduleID
		}
	}
	if len(tools) > 0 {
		snapshot["mcp_tools"] = tools
	}
	return &requestBilling{
		unit: unit, base: base, final: final,
		costCNY: finalCNY, costCredits: finalCredits,
		priceVersion: price.Version, ratioVersion: pricing.RatioVersion(ratios),
		snapshot: snapshot,
	}
}

// billingUnit selects the ledger unit for a request: API pay-as-you-go keys
// spend CNY from cash balances, Coding/Token plan keys spend credits.
func billingUnit(gateway identity.GatewayContext) string {
	if gateway.Contract != nil && gateway.Contract.BillingMode == "api" {
		return quota.UnitCNY
	}
	return quota.UnitCredit
}

func (s *Service) ensureReservation(ctx context.Context, gatewayCtx identity.GatewayContext, reservation *quota.Reservation, actual int64) error {
	if actual <= reservation.EstimatedMicroCredits {
		return nil
	}
	accounts, err := s.store.LoadAccounts(ctx, gatewayOwner(gatewayCtx), seatPointer(gatewayCtx.Seat), reservation.Unit)
	if err != nil {
		return err
	}
	additional, err := s.store.Reserve(ctx, reservation.RequestID+"-adjust", "", gatewayOwner(gatewayCtx), seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, actual-reservation.EstimatedMicroCredits, accounts)
	if err != nil {
		return err
	}
	if err := s.store.Freeze(ctx, additional); err != nil {
		return err
	}
	reservation.Allocations = append(reservation.Allocations, additional.Allocations...)
	reservation.EstimatedMicroCredits = actual
	return nil
}

func (s *Service) sceneResolution(ctx context.Context, gatewayCtx identity.GatewayContext) pricing.SceneResolution {
	resolution, err := s.prices.ResolveScene(ctx, orgIDValue(gatewayCtx), time.Now())
	if err != nil || resolution.Scene == "" {
		return pricing.SceneResolution{Scene: "chat"}
	}
	return resolution
}

func (s *Service) releaseConcurrency(ctx context.Context, owner ratelimit.Scope, seatID *int64, apiKeyID int64) {
	if s.limiter != nil {
		s.limiter.ReleaseConcurrency(ctx, owner, seatID, apiKeyID)
	}
}

func (s *Service) estimateCost(ctx context.Context, gatewayCtx identity.GatewayContext, request ChatRequest, estimatedTokens int64, decision RouteDecision, unit string) int64 {
	if s.prices == nil {
		return 0
	}
	price, err := s.prices.Price(ctx, request.Model, decision.PriceVersionID)
	if err != nil {
		return 0
	}
	resolution := s.sceneResolution(ctx, gatewayCtx)
	ratios, _ := s.prices.Ratios(ctx, orgIDValue(gatewayCtx), request.Model, billingMode(gatewayCtx), "none", resolution.Scene)
	if decision.RatioMicro > 0 && decision.RatioMicro != pricing.MicroUnit {
		ratios = append(ratios, pricing.Ratio{Version: "binding-estimate", Scope: "channel_binding", Selector: strconv.FormatInt(decision.BindingID, 10), RatioMicro: decision.RatioMicro})
	}
	usage := TokenEstimate{InputTokens: estimatedTokens / 2, OutputTokens: maxTokens(request)}
	if usage.InputTokens < usage.OutputTokens {
		usage.InputTokens = usage.OutputTokens
	}
	if unit == quota.UnitCNY {
		_, final := pricing.CalculateCNY(usage, nil, price, nil, ratios)
		return final
	}
	_, final := pricing.CalculateCredits(usage, nil, price, nil, ratios)
	return final
}

type TokenEstimate = pricing.TokenUsage
type StreamWriter interface {
	Write([]byte) (int, error)
	Flush()
}
type traceKey struct{}

func TraceContext(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceKey{}, traceID)
}
func TraceID(ctx context.Context) string { v, _ := ctx.Value(traceKey{}).(string); return v }

func modelAllowed(allowed []string, model string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, item := range allowed {
		if item == model {
			return true
		}
	}
	return false
}
func clientRegion(remoteAddr string) string { return "global" }
func maxTokens(request ChatRequest) int64 {
	if request.MaxTokens > 0 {
		return int64(request.MaxTokens)
	}
	return 4096
}
func estimateTokens(request ChatRequest) int64 {
	payload := mustJSON(request.Messages)
	return int64(len(payload)/4) + maxTokens(request)
}
func usageFromResponse(u Usage) Usage {
	usage := u
	if u.PromptTokensDetails != nil {
		usage.CachedTokens = u.PromptTokensDetails.CachedTokens
	}
	if u.CompletionTokenDetails != nil {
		usage.ToolTokens += u.CompletionTokenDetails.CachedTokens
	}
	return usage
}
func usageToPricing(u Usage) pricing.TokenUsage {
	return pricing.TokenUsage{InputTokens: u.PromptTokens, OutputTokens: u.CompletionTokens, CachedTokens: u.CachedTokens, CacheWriteTokens: u.CacheWriteTokens, ToolTokens: u.ToolTokens}
}
func addUsage(left, right Usage) Usage {
	left.PromptTokens += right.PromptTokens
	left.CompletionTokens += right.CompletionTokens
	left.TotalTokens += right.TotalTokens
	left.CachedTokens += right.CachedTokens
	left.CacheWriteTokens += right.CacheWriteTokens
	left.ToolTokens += right.ToolTokens
	left.MCPTools = append(left.MCPTools, right.MCPTools...)
	return left
}
func parseStreamUsage(body []byte) (Usage, error) {
	var chunk struct {
		Usage *Usage `json:"usage"`
	}
	if err := json.Unmarshal(body, &chunk); err != nil {
		return Usage{}, err
	}
	if chunk.Usage == nil {
		return Usage{}, nil
	}
	return *chunk.Usage, nil
}
func streamEndStatus(received bool, usage Usage) string {
	if received && usage.TotalTokens > 0 {
		return "partial_success"
	}
	return "billing_uncertain"
}
func allocate(allocations []quota.Allocation, actual int64) []quota.Allocation {
	left := actual
	result := make([]quota.Allocation, len(allocations))
	copy(result, allocations)
	for i := range result {
		if left <= 0 {
			result[i].ActualMicroCredits = 0
			continue
		}
		take := result[i].EstimatedMicroCredits
		if take > left {
			take = left
		}
		result[i].ActualMicroCredits = take
		left -= take
	}
	return result
}
func intPointer(v int) *int {
	if v < 0 {
		return nil
	}
	return &v
}
func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
func mustJSON(value any) []byte { data, _ := json.Marshal(value); return data }
func gatewayOwner(gateway identity.GatewayContext) quota.Owner {
	if gateway.APIKey.OrgID != nil {
		return quota.OrganizationOwner(*gateway.APIKey.OrgID)
	}
	return quota.UserOwner(gateway.User.ID)
}

func gatewayOwnerScope(gateway identity.GatewayContext) ratelimit.Scope {
	if gateway.APIKey.OrgID != nil {
		return ratelimit.OrganizationScope(*gateway.APIKey.OrgID)
	}
	return ratelimit.UserScope(gateway.User.ID)
}

func orgIDValue(gateway identity.GatewayContext) int64 {
	if gateway.APIKey.OrgID == nil {
		return 0
	}
	return *gateway.APIKey.OrgID
}

func billingMode(gateway identity.GatewayContext) string {
	if gateway.Contract == nil {
		return "personal"
	}
	if gateway.Contract.PlanCode != "" {
		return gateway.Contract.PlanCode
	}
	return gateway.Contract.BillingMode
}

func seatPointer(seat *identity.Seat) *int64 {
	if seat == nil {
		return nil
	}
	return &seat.ID
}

func preResultHeaders(result *Result, estimatedMicroCredits int64, limits ratelimit.GatewayLimits) {
	if result.Headers == nil {
		result.Headers = map[string]string{}
	}
	result.Headers["X-Gateway-Request-Id"] = result.RequestID
	result.Headers["X-Gateway-Trace-Id"] = result.TraceID
	result.Headers["X-RateLimit-Limit"] = strconv.FormatInt(limits.OwnerTPM, 10)
	result.Headers["X-RateLimit-Remaining"] = strconv.FormatInt(maxInt64(limits.OwnerTPM-estimatedMicroCredits, 0), 10)
	result.Headers["X-RateLimit-Reset"] = strconv.FormatInt(time.Now().Truncate(time.Minute).Add(time.Minute).Unix(), 10)
}

func (s *Service) AllowedModels(ctx context.Context, apiKey, clientIP string) ([]Model, *identity.PolicyError) {
	gatewayCtx, err := s.store.AuthenticateGatewayKey(ctx, apiKey, clientIP)
	if err != nil {
		var policy *identity.PolicyError
		if errors.As(err, &policy) {
			return nil, policy
		}
		return nil, &identity.PolicyError{Status: 401, Code: "KEY_INVALID", Message: "invalid API key"}
	}
	modelStore, ok := s.store.(*DBStore)
	if !ok {
		return nil, &identity.PolicyError{Status: 500, Code: "MODELS_UNAVAILABLE", Message: "model catalog unavailable"}
	}
	items, err := modelStore.AllowedModels(ctx, gatewayCtx)
	if err != nil {
		return nil, &identity.PolicyError{Status: 500, Code: "MODELS_UNAVAILABLE", Message: "model catalog unavailable"}
	}
	return items, nil
}

func (s *Service) RelayAnthropic(ctx context.Context, apiKey, clientIP string, request AnthropicRequest, requestID, traceID, idempotencyKey string) Result {
	if request.Stream {
		return gatewayResult(http.StatusBadRequest, "STREAM_REQUIRED", "use Anthropic stream handler", requestID, traceID)
	}
	estimate := chatRequestFromAnthropic(request)
	gatewayCtx, model, decision, limits, reservation, rejected := s.prepare(ctx, apiKey, clientIP, estimate, requestID, traceID, idempotencyKey, ProtocolAnthropic)
	if rejected.Error != nil {
		return rejected
	}
	owner := gatewayOwnerScope(gatewayCtx)
	preResultHeaders(&rejected, reservation.EstimatedMicroCredits, limits)
	start := time.Now()
	response, err := s.anthropicAdapter(decision).Call(TraceContext(ctx, traceID), decision.UpstreamModel, request)
	latency := int(time.Since(start).Milliseconds())
	usageRequest := identity.UsageRequest{RequestID: requestID, IDempotencyKey: idempotencyKey, TraceID: traceID,
		OrgID: gatewayCtx.APIKey.OrgID, SeatID: seatPointer(gatewayCtx.Seat), UserID: gatewayCtx.User.ID,
		APIKeyID: gatewayCtx.APIKey.ID, ProjectID: gatewayCtx.APIKey.ProjectID, ModelID: model.ID, Model: model.Name,
		UpstreamModel: decision.UpstreamModel, RouteSnapshot: decision.Snapshot, Protocol: decision.Protocol,
		ChannelID: decision.ChannelID, BindingID: decision.BindingID, RatioMicro: decision.RatioMicro,
		PriceVersionID: decision.PriceVersionID, LatencyMS: latency}
	s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
	if err != nil {
		return failedUpstreamResult(ctx, s, gatewayCtx, reservation, usageRequest, err, requestID, traceID)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if err != nil {
		usageRequest.Status = "error"
		usageRequest.ErrorCode = "UPSTREAM_READ_FAILED"
		usageRequest.Error = err.Error()
		usageRequest.UpstreamStatus = &response.StatusCode
		usageRequest.BillingStatus = "not_applicable"
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		return gatewayResult(http.StatusBadGateway, "UPSTREAM_READ_FAILED", "upstream response read failed", requestID, traceID)
	}
	anthropicResponse := AnthropicResponse{}
	parseErr := json.Unmarshal(body, &anthropicResponse)
	usage := usageFromAnthropic(anthropicResponse.Usage)
	if response.StatusCode >= http.StatusBadRequest || parseErr != nil || usage.TotalTokens == 0 {
		message := "upstream error"
		if parseErr == nil && anthropicResponse.Error != nil {
			message = anthropicResponse.Error.Message
		}
		usageRequest.Status = "error"
		usageRequest.UpstreamStatus = &response.StatusCode
		usageRequest.ErrorCode = "UPSTREAM_ERROR"
		usageRequest.Error = message
		usageRequest.BillingStatus = "not_applicable"
		fillUsage(usageRequest, usage)
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		if response.StatusCode < http.StatusBadRequest {
			return gatewayResult(http.StatusBadGateway, "INVALID_UPSTREAM_RESPONSE", "invalid Anthropic response", requestID, traceID)
		}
		return Result{HTTPStatus: response.StatusCode, Body: body, RequestID: requestID, TraceID: traceID, Decision: decision,
			Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	return completeNativeSuccess(ctx, s, gatewayCtx, reservation, usageRequest, estimate, usage, decision, limits, body, requestID, traceID)
}

func (s *Service) RelayAnthropicStream(ctx context.Context, apiKey, clientIP string, request AnthropicRequest, requestID, traceID, idempotencyKey string, writer StreamWriter) Result {
	if !request.Stream {
		return gatewayResult(http.StatusBadRequest, "STREAM_REQUIRED", "stream must be true", requestID, traceID)
	}
	estimate := chatRequestFromAnthropic(request)
	gatewayCtx, model, decision, limits, reservation, rejected := s.prepare(ctx, apiKey, clientIP, estimate, requestID, traceID, idempotencyKey, ProtocolAnthropic)
	if rejected.Error != nil {
		return rejected
	}
	owner := gatewayOwnerScope(gatewayCtx)
	s.begin()
	defer s.end()
	_ = limits
	start := time.Now()
	response, err := s.anthropicAdapter(decision).Call(TraceContext(ctx, traceID), decision.UpstreamModel, request)
	usageRequest := identity.UsageRequest{RequestID: requestID, IDempotencyKey: idempotencyKey, TraceID: traceID,
		OrgID: gatewayCtx.APIKey.OrgID, SeatID: seatPointer(gatewayCtx.Seat), UserID: gatewayCtx.User.ID,
		APIKeyID: gatewayCtx.APIKey.ID, ProjectID: gatewayCtx.APIKey.ProjectID, ModelID: model.ID, Model: model.Name,
		UpstreamModel: decision.UpstreamModel, RouteSnapshot: decision.Snapshot, Protocol: decision.Protocol,
		ChannelID: decision.ChannelID, BindingID: decision.BindingID, RatioMicro: decision.RatioMicro,
		PriceVersionID: decision.PriceVersionID, Stream: true}
	if err != nil {
		s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
		return failedUpstreamResult(ctx, s, gatewayCtx, reservation, usageRequest, err, requestID, traceID)
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		upstreamStatus := response.StatusCode
		usageRequest.Status = "error"
		usageRequest.UpstreamStatus = &upstreamStatus
		usageRequest.ErrorCode = "UPSTREAM_ERROR"
		usageRequest.Error = "Anthropic upstream error"
		usageRequest.LatencyMS = int(time.Since(start).Milliseconds())
		usageRequest.BillingStatus = "not_applicable"
		s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		return Result{HTTPStatus: response.StatusCode, Body: body, RequestID: requestID, TraceID: traceID,
			Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	usage := Usage{}
	firstToken := -1
	received := false
	completed := false
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		if firstToken < 0 {
			firstToken = int(time.Since(start).Milliseconds())
		}
		received = true
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		usage = mergeAnthropicStreamUsage(usage, []byte(payload))
		if payload == "" {
			continue
		}
		var envelope struct {
			Type string `json:"type"`
		}
		if json.Unmarshal([]byte(payload), &envelope) == nil && envelope.Type == "message_stop" {
			completed = true
		}
		if _, err := writer.Write([]byte(line + "\n\n")); err != nil {
			s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
			upstreamStatus := response.StatusCode
			usageRequest.Status = "canceled"
			usageRequest.UpstreamStatus = &upstreamStatus
			usageRequest.ErrorCode = "CLIENT_DISCONNECTED"
			usageRequest.Error = err.Error()
			usageRequest.LatencyMS = int(time.Since(start).Milliseconds())
			usageRequest.FirstTokenLatencyMS = intPointer(firstToken)
			fillUsage(usageRequest, usage)
			billing := s.calculate(ctx, gatewayCtx, model.Name, usage, decision)
			billing.applyTo(&usageRequest)
			if usage.TotalTokens > 0 && reservation.EstimatedMicroCredits > 0 {
				reservation.Allocations = allocate(reservation.Allocations, billing.final)
				if err := s.store.Commit(ctx, *reservation, billing.final); err == nil {
					usageRequest.BillingStatus = "committed"
				} else {
					usageRequest.BillingStatus = "pending"
				}
			} else {
				_ = s.store.Release(ctx, *reservation)
				usageRequest.BillingStatus = "not_applicable"
			}
			s.record(usageRequest)
			return gatewayResult(499, "CLIENT_DISCONNECTED", "request canceled by client", requestID, traceID)
		}
		writer.Flush()
	}
	status, errorCode, errorMessage, disconnected := nativeStreamEnd(scanner.Err(), received, completed, usage)
	billing := s.calculate(ctx, gatewayCtx, model.Name, usage, decision)
	upstreamStatus := response.StatusCode
	usageRequest.Status, usageRequest.UpstreamStatus, usageRequest.ErrorCode, usageRequest.Error = status, &upstreamStatus, errorCode, errorMessage
	usageRequest.LatencyMS = int(time.Since(start).Milliseconds())
	usageRequest.FirstTokenLatencyMS = intPointer(firstToken)
	usageRequest.UpstreamDisconnected = disconnected
	fillUsage(usageRequest, usage)
	billing.applyTo(&usageRequest)
	s.releaseConcurrency(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID)
	if s.limiter != nil {
		s.limiter.AdjustTPM(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, estimateTokens(estimate), usage.TotalTokens)
	}
	if status == "billing_uncertain" {
		usageRequest.BillingStatus = "uncertain"
		s.record(usageRequest)
		_ = s.store.Release(ctx, *reservation)
		return Result{HTTPStatus: http.StatusOK, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	if reservation.EstimatedMicroCredits > 0 {
		reservation.Allocations = allocate(reservation.Allocations, billing.final)
	}
	if err := s.store.Commit(ctx, *reservation, billing.final); err != nil {
		usageRequest.Status = "billing_uncertain"
		usageRequest.ErrorCode = "BILLING_COMMIT_FAILED"
		usageRequest.Error = err.Error()
		usageRequest.BillingStatus = "uncertain"
		s.record(usageRequest)
		return Result{HTTPStatus: http.StatusOK, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
	}
	usageRequest.BillingStatus = "committed"
	s.record(usageRequest)
	return Result{HTTPStatus: http.StatusOK, RequestID: requestID, TraceID: traceID, Decision: decision, Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID}}
}

func (s *Service) anthropicAdapter(decision RouteDecision) *AnthropicAdapter {
	if decision.BaseURL != "" {
		return NewAnthropicAdapter(decision.BaseURL, decision.APIKey, 30*time.Second)
	}
	if s.defaultAnthropicAdapter != nil {
		return s.defaultAnthropicAdapter
	}
	return NewAnthropicAdapter("", "", 30*time.Second)
}

func chatRequestFromAnthropic(request AnthropicRequest) ChatRequest {
	messages := make([]ChatMessage, 0, len(request.Messages))
	for _, item := range request.Messages {
		messages = append(messages, ChatMessage{Role: item.Role, Content: item.Content})
	}
	return ChatRequest{Model: request.Model, Messages: messages, Stream: request.Stream, MaxTokens: request.MaxTokens}
}

func usageFromAnthropic(u AnthropicUsage) Usage {
	total := u.InputTokens + u.OutputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens
	return Usage{PromptTokens: u.InputTokens, CompletionTokens: u.OutputTokens, TotalTokens: total,
		CachedTokens: u.CacheReadInputTokens, CacheWriteTokens: u.CacheCreationInputTokens}
}

func mergeAnthropicStreamUsage(current Usage, payload []byte) Usage {
	if len(payload) == 0 {
		return current
	}
	var event struct {
		Type    string `json:"type"`
		Message *struct {
			Usage AnthropicUsage `json:"usage"`
		} `json:"message"`
		Usage *AnthropicUsage `json:"usage"`
	}
	if json.Unmarshal(payload, &event) != nil {
		return current
	}
	next := current
	switch event.Type {
	case "message_start":
		if event.Message != nil {
			usage := usageFromAnthropic(event.Message.Usage)
			next.PromptTokens = usage.PromptTokens
			next.CachedTokens = usage.CachedTokens
			next.CacheWriteTokens = usage.CacheWriteTokens
			next.TotalTokens = next.PromptTokens + next.CompletionTokens + next.CachedTokens + next.CacheWriteTokens
		}
	case "message_delta":
		if event.Usage != nil {
			usage := usageFromAnthropic(*event.Usage)
			next.CompletionTokens = usage.CompletionTokens
			if usage.CachedTokens > 0 {
				next.CachedTokens = usage.CachedTokens
			}
			if usage.CacheWriteTokens > 0 {
				next.CacheWriteTokens = usage.CacheWriteTokens
			}
			next.TotalTokens = next.PromptTokens + next.CompletionTokens + next.CachedTokens + next.CacheWriteTokens
		}
	}
	return next
}

func nativeStreamEnd(scanErr error, received, completed bool, usage Usage) (string, string, string, bool) {
	status := "success"
	errorCode := ""
	errorMessage := ""
	disconnected := false
	if scanErr != nil {
		disconnected = true
		errorMessage = scanErr.Error()
		status = streamEndStatus(received, usage)
	} else if !completed {
		disconnected = true
		errorMessage = "upstream stream ended before completion marker"
		status = streamEndStatus(received, usage)
	}
	if status == "success" && usage.TotalTokens == 0 {
		status = "billing_uncertain"
		errorCode = "USAGE_MISSING"
		errorMessage = "stream completed without usage"
	}
	return status, errorCode, errorMessage, disconnected
}

func fillUsage(request identity.UsageRequest, usage Usage) {
	request.InputTokens = usage.PromptTokens
	request.OutputTokens = usage.CompletionTokens
	request.CachedTokens = usage.CachedTokens
	request.CacheWriteTokens = usage.CacheWriteTokens
	request.ToolTokens = usage.ToolTokens
	request.TotalTokens = usage.TotalTokens
}

func failedUpstreamResult(ctx context.Context, service *Service, gatewayCtx identity.GatewayContext, reservation *quota.Reservation, request identity.UsageRequest, callErr error, requestID, traceID string) Result {
	status := "error"
	code := "UPSTREAM_ERROR"
	httpStatus := http.StatusBadGateway
	if errors.Is(callErr, context.Canceled) {
		status = "canceled"
		code = "REQUEST_CANCELED"
		httpStatus = 499
	}
	request.Status = status
	request.ErrorCode = code
	request.Error = callErr.Error()
	request.BillingStatus = "not_applicable"
	service.record(request)
	_ = service.store.Release(ctx, *reservation)
	return gatewayResult(httpStatus, code, "model request failed", requestID, traceID)
}

func completeNativeSuccess(ctx context.Context, service *Service, gatewayCtx identity.GatewayContext, reservation *quota.Reservation, request identity.UsageRequest, estimate ChatRequest, usage Usage, decision RouteDecision, limits ratelimit.GatewayLimits, body []byte, requestID, traceID string) Result {
	owner := gatewayOwnerScope(gatewayCtx)
	billing := service.calculate(ctx, gatewayCtx, request.Model, usage, decision)
	request.Status = "success"
	fillUsage(request, usage)
	billing.applyTo(&request)
	request.BillingStatus = "pending"
	if service.limiter != nil {
		service.limiter.AdjustTPM(ctx, owner, seatPointer(gatewayCtx.Seat), gatewayCtx.APIKey.ID, estimateTokens(estimate), usage.TotalTokens)
	}
	if err := service.ensureReservation(ctx, gatewayCtx, reservation, billing.final); err != nil {
		request.Status = "billing_uncertain"
		request.ErrorCode = "QUOTA_TOPUP_FAILED"
		request.Error = err.Error()
		request.BillingStatus = "uncertain"
		service.record(request)
		return gatewayResult(http.StatusInternalServerError, "BILLING_ERROR", "billing finalization failed", requestID, traceID)
	}
	if reservation.EstimatedMicroCredits > 0 {
		reservation.Allocations = allocate(reservation.Allocations, billing.final)
	}
	if err := service.store.Commit(ctx, *reservation, billing.final); err != nil {
		request.Status = "billing_uncertain"
		request.ErrorCode = "BILLING_COMMIT_FAILED"
		request.Error = err.Error()
		request.BillingStatus = "uncertain"
		service.record(request)
		return gatewayResult(http.StatusInternalServerError, "BILLING_ERROR", "billing finalization failed", requestID, traceID)
	}
	request.BillingStatus = "committed"
	service.record(request)
	return Result{HTTPStatus: http.StatusOK, Body: body, RequestID: requestID, TraceID: traceID, Decision: decision,
		Headers: map[string]string{"X-Gateway-Request-Id": requestID, "X-Gateway-Trace-Id": traceID,
			"X-RateLimit-Limit": strconv.FormatInt(limits.OwnerTPM, 10), "X-RateLimit-Remaining": strconv.FormatInt(maxInt64(limits.OwnerTPM-usage.TotalTokens, 0), 10), "X-RateLimit-Reset": strconv.FormatInt(time.Now().Truncate(time.Minute).Add(time.Minute).Unix(), 10)}}
}
