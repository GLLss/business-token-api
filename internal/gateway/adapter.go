package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type OpenAICompatibleAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func NewOpenAICompatibleAdapter(baseURL, apiKey string, timeout time.Duration) *OpenAICompatibleAdapter {
	return &OpenAICompatibleAdapter{baseURL: strings.TrimSuffix(baseURL, "/"), apiKey: apiKey, client: &http.Client{Timeout: timeout}}
}

func (a *OpenAICompatibleAdapter) Call(ctx context.Context, upstreamModel string, request ChatRequest) (*http.Response, error) {
	request.Model = upstreamModel
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if traceID := TraceID(ctx); traceID != "" {
		httpRequest.Header.Set("X-Trace-ID", traceID)
		httpRequest.Header.Set("traceparent", "00-"+traceID+traceID+"-01")
	}
	if a.apiKey != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+a.apiKey)
	}
	return a.client.Do(httpRequest)
}

type AnthropicMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type AnthropicRequest struct {
	Model         string             `json:"model"`
	Messages      []AnthropicMessage `json:"messages"`
	System        json.RawMessage    `json:"system,omitempty"`
	MaxTokens     int                `json:"max_tokens"`
	Metadata      json.RawMessage    `json:"metadata,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	Temperature   *float64           `json:"temperature,omitempty"`
	TopP          *float64           `json:"top_p,omitempty"`
	TopK          *int               `json:"top_k,omitempty"`
	Tools         json.RawMessage    `json:"tools,omitempty"`
	ToolChoice    json.RawMessage    `json:"tool_choice,omitempty"`
}

type AnthropicUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
}

type AnthropicResponse struct {
	ID         string           `json:"id,omitempty"`
	Type       string           `json:"type,omitempty"`
	Role       string           `json:"role,omitempty"`
	Content    []map[string]any `json:"content,omitempty"`
	Model      string           `json:"model,omitempty"`
	StopReason string           `json:"stop_reason,omitempty"`
	Usage      AnthropicUsage   `json:"usage"`
	Error      *OpenAIError     `json:"error,omitempty"`
}

type AnthropicAdapter struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

func NewAnthropicAdapter(baseURL, apiKey string, timeout time.Duration) *AnthropicAdapter {
	return &AnthropicAdapter{baseURL: strings.TrimSuffix(baseURL, "/"), apiKey: apiKey, client: &http.Client{Timeout: timeout}}
}

func (a *AnthropicAdapter) Call(ctx context.Context, upstreamModel string, request AnthropicRequest) (*http.Response, error) {
	request.Model = upstreamModel
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Anthropic-Version", "2023-06-01")
	if traceID := TraceID(ctx); traceID != "" {
		httpRequest.Header.Set("X-Trace-ID", traceID)
	}
	if a.apiKey != "" {
		httpRequest.Header.Set("X-Api-Key", a.apiKey)
	}
	return a.client.Do(httpRequest)
}
