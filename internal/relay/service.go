package relay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"business-token-api/internal/identity"
	"business-token-api/internal/logging"
)

const queueSize = 256

type Store interface {
	AuthenticateAPIKey(ctx context.Context, plaintext string) (identity.APIKey, identity.User, string, error)
	GetModel(ctx context.Context, name string) (identity.Model, error)
	Reserve(ctx context.Context, userID int64, requestID string, credits int64) error
	RecordRequest(ctx context.Context, log identity.RequestLog) error
}

type RateLimiter interface {
	Allow(ctx context.Context, userID int64, limit int) error
}

type Lease interface {
	Acquire(ctx context.Context, requestID string) error
	Release(ctx context.Context, requestID string) error
}

type Adapter interface {
	Call(ctx context.Context, request ChatRequest) (*http.Response, error)
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model     string        `json:"model" binding:"required"`
	Messages  []ChatMessage `json:"messages" binding:"required,min=1"`
	Stream    bool          `json:"stream"`
	MaxTokens int           `json:"max_tokens,omitempty"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type ChatResponse struct {
	ID      string         `json:"id,omitempty"`
	Object  string         `json:"object,omitempty"`
	Created int64          `json:"created,omitempty"`
	Model   string         `json:"model,omitempty"`
	Choices []any          `json:"choices,omitempty"`
	Usage   Usage          `json:"usage"`
	Error   *ErrorResponse `json:"error,omitempty"`
}

type ErrorResponse struct {
	Message string `json:"message"`
	Type    string `json:"type,omitempty"`
	Code    string `json:"code,omitempty"`
}

type Result struct {
	HTTPStatus int
	Body       []byte
}

type StreamWriter interface {
	Write([]byte) (int, error)
	Flush()
}

type Metrics struct {
	Active int `json:"active"`
	Peak   int `json:"peak"`
	Total  int `json:"total"`
}

type Service struct {
	store        Store
	adapter      Adapter
	logger       *logging.Logger
	limiter      RateLimiter
	lease        Lease
	queue        chan identity.RequestLog
	stop         chan struct{}
	done         chan struct{}
	once         sync.Once
	metricsMutex sync.Mutex
	active       int
	peak         int
	total        int
}

type traceContextKey struct{}

func ContextWithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceContextKey{}, traceID)
}

func traceIDFromContext(ctx context.Context) string {
	if value, ok := ctx.Value(traceContextKey{}).(string); ok {
		return value
	}
	return ""
}

func NewService(store Store, adapter Adapter, limiter RateLimiter, lease Lease, logger *logging.Logger) *Service {
	return &Service{
		store:   store,
		adapter: adapter,
		limiter: limiter,
		lease:   lease,
		logger:  logger,
		queue:   make(chan identity.RequestLog, queueSize),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
}

func (s *Service) Start() {
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.stop:
				for {
					select {
					case log := <-s.queue:
						s.write(log)
					default:
						return
					}
				}
			case log := <-s.queue:
				s.write(log)
			}
		}
	}()
}

func (s *Service) Stop() {
	s.once.Do(func() { close(s.stop) })
	<-s.done
}

func (s *Service) RelayChat(ctx context.Context, apiKey string, request ChatRequest, requestID, traceID string) Result {
	key, user, _, err := s.store.AuthenticateAPIKey(ctx, apiKey)
	if err != nil {
		return errorResult(http.StatusUnauthorized, "invalid_api_key", "invalid API key")
	}
	if request.Stream {
		return errorResult(http.StatusBadRequest, "stream_unsupported", "use stream handler")
	}
	if _, err := s.store.GetModel(ctx, request.Model); err != nil {
		return errorResult(http.StatusBadRequest, "invalid_model", "model is not available")
	}
	if !modelAllowed(key.AllowedModels, request.Model) {
		return errorResult(http.StatusForbidden, "model_forbidden", "model is not allowed for this API key")
	}
	if s.limiter != nil {
		if err := s.limiter.Allow(ctx, user.ID, key.RateLimitPerMinute); err != nil {
			return errorResult(http.StatusTooManyRequests, "rate_limit_exceeded", "request rate limit exceeded")
		}
	}
	if err := s.store.Reserve(ctx, user.ID, requestID, estimateCredits(request)); err != nil {
		return errorResult(http.StatusPaymentRequired, "insufficient_quota", "insufficient credits")
	}

	start := time.Now()
	response, err := s.adapter.Call(ContextWithTraceID(ctx, traceID), request)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		status := "error"
		httpStatus := http.StatusBadGateway
		if errors.Is(err, context.Canceled) {
			status = "canceled"
			httpStatus = 499
		}
		s.record(identity.RequestLog{
			UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
			Model: request.Model, Status: status, LatencyMS: int(latency), Error: err.Error(),
		})
		if status == "canceled" {
			return errorResult(httpStatus, "request_canceled", "request canceled by client")
		}
		return errorResult(httpStatus, "upstream_error", "upstream request failed")
	}
	defer response.Body.Close()

	body, readErr := io.ReadAll(io.LimitReader(response.Body, 10<<20))
	if readErr != nil {
		s.record(identity.RequestLog{
			UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
			Model: request.Model, Status: "error", UpstreamStatus: &response.StatusCode, LatencyMS: int(latency), Error: readErr.Error(),
		})
		return errorResult(http.StatusBadGateway, "upstream_read_failed", "upstream response read failed")
	}

	usage, parseErr := parseUsage(body)
	if parseErr == nil && response.StatusCode < http.StatusBadRequest && usage.TotalTokens == 0 {
		parseErr = errors.New("usage is empty")
	}
	if response.StatusCode >= http.StatusBadRequest || parseErr != nil {
		errorMessage := upstreamErrorMessage(body, parseErr)
		s.record(identity.RequestLog{
			UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
			Model: request.Model, Status: "error", UpstreamStatus: &response.StatusCode,
			PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens,
			LatencyMS: int(latency), Error: errorMessage,
		})
		if response.StatusCode < http.StatusBadRequest {
			return errorResult(http.StatusBadGateway, "invalid_upstream_response", "invalid upstream response")
		}
		return Result{HTTPStatus: response.StatusCode, Body: errorBody(response.StatusCode, "upstream_error", errorMessage)}
	}

	s.record(identity.RequestLog{
		UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
		Model: request.Model, Status: "success", UpstreamStatus: &response.StatusCode,
		PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens,
		LatencyMS: int(latency),
	})
	return Result{HTTPStatus: http.StatusOK, Body: body}
}

func (s *Service) RelayStream(ctx context.Context, apiKey string, request ChatRequest, requestID, traceID string, writer StreamWriter) Result {
	key, user, _, err := s.store.AuthenticateAPIKey(ctx, apiKey)
	if err != nil {
		return errorResult(http.StatusUnauthorized, "invalid_api_key", "invalid API key")
	}
	if !request.Stream {
		return errorResult(http.StatusBadRequest, "stream_required", "stream must be true")
	}
	if _, err := s.store.GetModel(ctx, request.Model); err != nil {
		return errorResult(http.StatusBadRequest, "invalid_model", "model is not available")
	}
	if !modelAllowed(key.AllowedModels, request.Model) {
		return errorResult(http.StatusForbidden, "model_forbidden", "model is not allowed for this API key")
	}
	if s.limiter != nil {
		if err := s.limiter.Allow(ctx, user.ID, key.RateLimitPerMinute); err != nil {
			return errorResult(http.StatusTooManyRequests, "rate_limit_exceeded", "request rate limit exceeded")
		}
	}
	if err := s.store.Reserve(ctx, user.ID, requestID, estimateCredits(request)); err != nil {
		return errorResult(http.StatusPaymentRequired, "insufficient_quota", "insufficient credits")
	}
	if s.lease != nil {
		if err := s.lease.Acquire(ctx, requestID); err != nil {
			return errorResult(http.StatusConflict, "stream_lease_conflict", "request is already streaming")
		}
		defer func() {
			releaseCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := s.lease.Release(releaseCtx, requestID); err != nil {
				s.logger.Error("release stream lease failed", map[string]any{"request_id": requestID, "error": err.Error()})
			}
		}()
	}

	s.beginStream()
	defer s.endStream()
	start := time.Now()
	response, err := s.adapter.Call(ContextWithTraceID(ctx, traceID), request)
	if err != nil {
		status := "error"
		if errors.Is(err, context.Canceled) {
			status = "canceled"
		}
		s.record(identity.RequestLog{UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
			Model: request.Model, Status: status, LatencyMS: int(time.Since(start).Milliseconds()), Error: err.Error(), Stream: true})
		if status == "canceled" {
			return errorResult(499, "request_canceled", "request canceled by client")
		}
		return errorResult(http.StatusBadGateway, "upstream_error", "upstream request failed")
	}
	defer response.Body.Close()
	if response.StatusCode >= http.StatusBadRequest {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		s.record(identity.RequestLog{UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
			Model: request.Model, Status: "error", UpstreamStatus: &response.StatusCode,
			LatencyMS: int(time.Since(start).Milliseconds()), Error: upstreamErrorMessage(body, nil), Stream: true})
		return Result{HTTPStatus: response.StatusCode, Body: errorBody(response.StatusCode, "upstream_error", upstreamErrorMessage(body, nil))}
	}

	usage := Usage{}
	firstTokenLatency := -1
	receivedChunk := false
	completed := false
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		if firstTokenLatency < 0 {
			firstTokenLatency = int(time.Since(start).Milliseconds())
		}
		receivedChunk = true
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			completed = true
		} else if chunkUsage, err := parseStreamUsage([]byte(payload)); err == nil {
			usage.PromptTokens += chunkUsage.PromptTokens
			usage.CompletionTokens += chunkUsage.CompletionTokens
			usage.TotalTokens += chunkUsage.TotalTokens
		}
		if _, writeErr := writer.Write([]byte(line + "\n\n")); writeErr != nil {
			s.record(identity.RequestLog{UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
				Model: request.Model, Status: "canceled", UpstreamStatus: &response.StatusCode,
				LatencyMS: int(time.Since(start).Milliseconds()), Error: writeErr.Error(), Stream: true,
				FirstTokenLatencyMS: latencyPointer(firstTokenLatency)})
			return errorResult(499, "client_disconnected", "request canceled by client")
		}
		writer.Flush()
	}

	status := "success"
	errorMessage := ""
	upstreamDisconnected := false
	if scanErr := scanner.Err(); scanErr != nil {
		upstreamDisconnected = true
		errorMessage = scanErr.Error()
		status = streamEndStatus(receivedChunk, usage)
	} else if !completed {
		upstreamDisconnected = true
		errorMessage = "upstream stream ended before completion marker"
		status = streamEndStatus(receivedChunk, usage)
	}
	if completed && usage.TotalTokens == 0 {
		status = "billing_uncertain"
		errorMessage = "stream completed without usage"
	}
	firstToken := latencyPointer(firstTokenLatency)
	s.record(identity.RequestLog{UserID: user.ID, APIKeyID: key.ID, RequestID: requestID, TraceID: traceID,
		Model: request.Model, Status: status, UpstreamStatus: &response.StatusCode,
		PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.TotalTokens,
		LatencyMS: int(time.Since(start).Milliseconds()), Error: errorMessage, Stream: true,
		FirstTokenLatencyMS: firstToken, UpstreamDisconnected: upstreamDisconnected})
	return Result{HTTPStatus: http.StatusOK}
}

func (s *Service) StreamMetrics() Metrics {
	s.metricsMutex.Lock()
	defer s.metricsMutex.Unlock()
	return Metrics{Active: s.active, Peak: s.peak, Total: s.total}
}

func (s *Service) beginStream() {
	s.metricsMutex.Lock()
	defer s.metricsMutex.Unlock()
	s.active++
	s.total++
	if s.active > s.peak {
		s.peak = s.active
	}
}

func (s *Service) endStream() {
	s.metricsMutex.Lock()
	defer s.metricsMutex.Unlock()
	if s.active > 0 {
		s.active--
	}
}

func (s *Service) record(log identity.RequestLog) {
	select {
	case s.queue <- log:
	default:
		s.logger.Error("request log queue is full", map[string]any{"request_id": log.RequestID})
	}
}

func (s *Service) write(log identity.RequestLog) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.RecordRequest(ctx, log); err != nil {
		s.logger.Error("write usage record failed", map[string]any{"request_id": log.RequestID, "error": err.Error()})
	}
}

func estimateCredits(request ChatRequest) int64 {
	payload, err := json.Marshal(request.Messages)
	if err != nil {
		return 0
	}
	completionTokens := request.MaxTokens
	if completionTokens <= 0 {
		completionTokens = 4096
	}
	return int64(len(payload)/4 + completionTokens)
}

func parseUsage(body []byte) (Usage, error) {
	response := ChatResponse{}
	if err := json.Unmarshal(body, &response); err != nil {
		return Usage{}, err
	}
	return response.Usage, nil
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

func latencyPointer(value int) *int {
	if value < 0 {
		return nil
	}
	return &value
}

func streamEndStatus(receivedChunk bool, usage Usage) string {
	if receivedChunk && usage.TotalTokens > 0 {
		return "partial_success"
	}
	return "billing_uncertain"
}

func modelAllowed(allowedModels []string, model string) bool {
	if len(allowedModels) == 0 {
		return true
	}
	for _, allowed := range allowedModels {
		if allowed == model {
			return true
		}
	}
	return false
}

func upstreamErrorMessage(body []byte, parseErr error) string {
	if parseErr != nil {
		return parseErr.Error()
	}
	response := ChatResponse{}
	if err := json.Unmarshal(body, &response); err == nil && response.Error != nil && response.Error.Message != "" {
		return response.Error.Message
	}
	return "upstream returned an error"
}

func errorResult(status int, code, message string) Result {
	payload := map[string]any{"error": ErrorResponse{Message: message, Type: "gateway_error", Code: code}}
	data, _ := json.Marshal(payload)
	return Result{HTTPStatus: status, Body: data}
}

func errorBody(status int, code, message string) []byte {
	payload := map[string]any{"error": ErrorResponse{Message: message, Type: "upstream_error", Code: code}}
	data, _ := json.Marshal(payload)
	_ = status
	return data
}

func (u Usage) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	}{u.PromptTokens, u.CompletionTokens, u.TotalTokens})
}
