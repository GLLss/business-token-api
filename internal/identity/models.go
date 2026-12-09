package identity

import "time"

type User struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Status      string `json:"status"`
}

type Session struct {
	TokenHash string    `json:"-"`
	User      User      `json:"user"`
	UserType  string    `json:"user_type"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"-"`
}

type APIKey struct {
	ID                 int64      `json:"id"`
	UserID             int64      `json:"user_id"`
	OrgID              *int64     `json:"org_id,omitempty"`
	SeatID             *int64     `json:"seat_id,omitempty"`
	ProjectID          string     `json:"project_id,omitempty"`
	RateLimitPerSecond int64      `json:"rate_limit_per_second"`
	RateLimitTPM       int64      `json:"rate_limit_tpm"`
	ConcurrencyLimit   int64      `json:"concurrency_limit"`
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
	ActorType    string         `json:"actor_type"`
	ActorUserID  int64          `json:"actor_user_id"`
	TargetType   string         `json:"target_type,omitempty"`
	TargetUserID int64          `json:"target_user_id,omitempty"`
	ResourceType string         `json:"resource_type"`
	ResourceID   int64          `json:"resource_id,omitempty"`
	Action       string         `json:"action"`
	Detail       map[string]any `json:"detail"`
	CreatedAt    time.Time      `json:"created_at"`
}

type CreateAPIKeyOptions struct {
	Name               string
	OrgID              *int64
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

type OrganizationMember struct {
	OrgID        int64      `json:"org_id"`
	UserID       int64      `json:"user_id"`
	Email        string     `json:"email"`
	DisplayName  string     `json:"display_name"`
	Role         string     `json:"role"`
	Status       string     `json:"status"`
	LastActiveAt *time.Time `json:"last_active_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type UserOrganization struct {
	Organization Organization `json:"organization"`
	Role         string       `json:"role"`
}

type CreateOrganizationOptions struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Timezone   string `json:"timezone"`
	AdminEmail string `json:"admin_email"`
}

type AddOrganizationMemberOptions struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type Organization struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Timezone    string    `json:"timezone"`
	Status      string    `json:"status"`
	RiskLevel   string    `json:"risk_level"`
	HealthScore int       `json:"health_score"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Subscription is a synced plan record from the business system. It replaces
// the former contract concept: Coding Plan and Token Plan subscriptions live
// in dedicated tables and are projected into this runtime view on auth.
type Subscription struct {
	ID          int64      `json:"id"`
	OrgID       int64      `json:"org_id"`
	Type        string     `json:"type"` // coding_plan | token_plan
	ExternalID  string     `json:"external_id"`
	Tier        string     `json:"tier,omitempty"`
	PlanCode    string     `json:"plan_code,omitempty"`
	PlanModels  []string   `json:"plan_models,omitempty"`
	Status      string     `json:"status"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	PlanLimits  GatewayLimits `json:"plan_limits,omitempty"`
}

type Seat struct {
	ID          int64      `json:"id"`
	OrgID       int64      `json:"org_id"`
	SeatType    string     `json:"seat_type"`
	ProjectID   string     `json:"project_id"`
	Status      string     `json:"status"`
	EffectiveAt time.Time  `json:"effective_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

type GatewayLimits struct {
	OwnerTPS         int64 `json:"owner_tps"`
	OwnerRPM         int64 `json:"owner_rpm"`
	OwnerTPM         int64 `json:"owner_tpm"`
	OwnerConcurrency int64 `json:"owner_concurrency"`
	SeatTPS          int64 `json:"seat_tps"`
	SeatRPM          int64 `json:"seat_rpm"`
	SeatTPM          int64 `json:"seat_tpm"`
	SeatConcurrency  int64 `json:"seat_concurrency"`
	KeyRPM           int64 `json:"key_rpm"`
	KeyTPM           int64 `json:"key_tpm"`
	KeyConcurrency   int64 `json:"key_concurrency"`
}

type GatewayContext struct {
	APIKey       APIKey        `json:"api_key"`
	User         User          `json:"user"`
	Organization *Organization `json:"organization,omitempty"`
	Subscription *Subscription `json:"subscription,omitempty"`
	Seat         *Seat         `json:"seat,omitempty"`
	Limits       GatewayLimits `json:"limits"`
	Role         string        `json:"-"`
}

type UsageRequest struct {
	RequestID            string         `json:"request_id"`
	IDempotencyKey       string         `json:"idempotency_key,omitempty"`
	TraceID              string         `json:"trace_id"`
	OrgID                *int64         `json:"org_id,omitempty"`
	SeatID               *int64         `json:"seat_id,omitempty"`
	UserID               int64          `json:"user_id"`
	APIKeyID             int64          `json:"api_key_id"`
	ProjectID            string         `json:"project_id,omitempty"`
	ModelID              int64          `json:"model_id"`
	Model                string         `json:"model"`
	UpstreamModel        string         `json:"upstream_model"`
	RouteSnapshot        map[string]any `json:"route_snapshot"`
	Protocol             string         `json:"protocol"`
	ChannelID            int64          `json:"channel_id,omitempty"`
	BindingID            int64          `json:"binding_id,omitempty"`
	PriceVersionID       int64          `json:"price_version_id,omitempty"`
	Status               string         `json:"status"`
	UpstreamStatus       *int           `json:"upstream_status,omitempty"`
	ErrorCode            string         `json:"error_code,omitempty"`
	Error                string         `json:"error,omitempty"`
	InputTokens          int64          `json:"input_tokens"`
	OutputTokens         int64          `json:"output_tokens"`
	CachedTokens         int64          `json:"cached_tokens"`
	CacheWriteTokens     int64          `json:"cache_write_tokens"`
	ToolTokens           int64          `json:"tool_tokens"`
	TotalTokens          int64          `json:"total_tokens"`
	BaseMicroCredits     int64          `json:"base_micro_credits"`
	FinalMicroCredits    int64          `json:"final_micro_credits"`
	BillingUnit          string         `json:"billing_unit,omitempty"`
	CostCNYMicro         int64          `json:"cost_cny_micro"`
	CostCreditsMicro     int64          `json:"cost_credits_micro"`
	PriceVersion         string         `json:"price_version,omitempty"`
	RatioVersion         string         `json:"ratio_version,omitempty"`
	PriceSnapshot        map[string]any `json:"price_snapshot,omitempty"`
	RatioSnapshot        map[string]any `json:"ratio_snapshot,omitempty"`
	BillingStatus        string         `json:"billing_status"`
	LatencyMS            int            `json:"latency_ms"`
	Stream               bool           `json:"stream"`
	FirstTokenLatencyMS  *int           `json:"first_token_latency_ms,omitempty"`
	UpstreamDisconnected bool           `json:"upstream_disconnected"`
	CreatedAt            time.Time      `json:"created_at"`
}

type PolicyError struct {
	Status     int
	Code       string
	Message    string
	RetryAfter int
}

func (e *PolicyError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Code
}
