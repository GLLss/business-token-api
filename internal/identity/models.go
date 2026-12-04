package identity

import "time"

type User struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type Session struct {
	TokenHash string    `json:"-"`
	User      User      `json:"user"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"-"`
}

type APIKey struct {
	ID                 int64      `json:"id"`
	UserID             int64      `json:"user_id"`
	Name               string     `json:"name"`
	KeyPrefix          string     `json:"key_prefix"`
	KeyType            string     `json:"key_type"`
	AllowedModels      []string   `json:"allowed_models"`
	RateLimitPerMinute int        `json:"rate_limit_per_minute"`
	Status             string     `json:"status"`
	ExpiresAt          *time.Time `json:"expires_at,omitempty"`
	LastUsedAt         *time.Time `json:"last_used_at,omitempty"`
	RotatedAt          *time.Time `json:"rotated_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type OperationAudit struct {
	ID           int64          `json:"id"`
	ActorUserID  int64          `json:"actor_user_id"`
	TargetUserID int64          `json:"target_user_id,omitempty"`
	ResourceType string         `json:"resource_type"`
	ResourceID   int64          `json:"resource_id,omitempty"`
	Action       string         `json:"action"`
	Detail       map[string]any `json:"detail"`
	CreatedAt    time.Time      `json:"created_at"`
}

type CreateAPIKeyOptions struct {
	Name               string
	KeyType            string
	AllowedModels      []string
	RateLimitPerMinute int
	ExpiresInDays      int
}

type Model struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type RequestLog struct {
	ID                   int64     `json:"id"`
	UserID               int64     `json:"user_id"`
	APIKeyID             int64     `json:"api_key_id"`
	RequestID            string    `json:"request_id"`
	TraceID              string    `json:"trace_id"`
	Model                string    `json:"model"`
	Status               string    `json:"status"`
	UpstreamStatus       *int      `json:"upstream_status,omitempty"`
	PromptTokens         int       `json:"prompt_tokens"`
	CompletionTokens     int       `json:"completion_tokens"`
	TotalTokens          int       `json:"total_tokens"`
	LatencyMS            int       `json:"latency_ms"`
	Error                string    `json:"error,omitempty"`
	Stream               bool      `json:"stream"`
	FirstTokenLatencyMS  *int      `json:"first_token_latency_ms,omitempty"`
	UpstreamDisconnected bool      `json:"upstream_disconnected"`
	CreatedAt            time.Time `json:"created_at"`
}

type RequestLogFilter struct {
	UserID   int64
	APIKeyID int64
	Model    string
	Status   string
	Since    time.Time
	Until    time.Time
	Limit    int
}
