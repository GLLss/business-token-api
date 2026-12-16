package governance

import "time"

type ModelPrice struct {
	Model                             string    `json:"model"`
	InputPriceMicroYuanPerMillion     int64     `json:"input_price_micro_yuan_per_million"`
	OutputPriceMicroYuanPerMillion    int64     `json:"output_price_micro_yuan_per_million"`
	CacheReadPriceMicroYuanPerMillion int64     `json:"cache_read_price_micro_yuan_per_million"`
	InputCNYPerMillion                float64   `json:"input_cny_per_million"`
	OutputCNYPerMillion               float64   `json:"output_cny_per_million"`
	CacheReadCNYPerMillion            float64   `json:"cache_read_cny_per_million"`
	InputCoeff                        float64   `json:"input_credit_coeff"`
	CachedInputCoeff                  float64   `json:"cached_input_credit_coeff"`
	OutputCoeff                       float64   `json:"output_credit_coeff"`
	Status                            string    `json:"status"`
	UpdatedAt                         time.Time `json:"updated_at"`
}

type FinanceCenter struct {
	Balance   FinanceBalance `json:"balance"`
	Bills     []Bill         `json:"bills"`
	Orders    []Order        `json:"orders"`
	Recharges []Recharge     `json:"recharges"`
}

type FinanceBalance struct {
	CashMicroYuan      int64 `json:"cash_micro_yuan"`
	GrantMicroYuan     int64 `json:"grant_micro_yuan"`
	FrozenMicroYuan    int64 `json:"frozen_micro_yuan"`
	TotalMicroYuan     int64 `json:"total_micro_yuan"`
	AvailableMicroYuan int64 `json:"available_micro_yuan"`
}

type Bill struct {
	PeriodStart  string `json:"period_start"`
	PeriodEnd    string `json:"period_end"`
	CostCNYMicro int64  `json:"cost_cny_micro"`
	Requests     int64  `json:"requests"`
}

type Order struct {
	OrderNo    string     `json:"order_no"`
	Amount     int64      `json:"amount"`
	Status     string     `json:"status"`
	ExternalID *string    `json:"external_id,omitempty"`
	PaidAt     *time.Time `json:"paid_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type Recharge struct {
	OrderNo    string     `json:"order_no"`
	Amount     int64      `json:"amount"`
	Status     string     `json:"status"`
	SyncStatus string     `json:"sync_status"`
	ExternalID *string    `json:"external_id,omitempty"`
	SyncedAt   *time.Time `json:"synced_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AnalysisFilter struct {
	Dimension string
	From      time.Time
	Until     time.Time
}

type AnalysisItem struct {
	DimensionKey     string  `json:"dimension_key"`
	Requests         int64   `json:"requests"`
	ErrorRequests    int64   `json:"error_requests"`
	TotalTokens      int64   `json:"total_tokens"`
	Credits          int64   `json:"credits"`
	AverageLatencyMS float64 `json:"average_latency_ms"`
	ErrorRate        float64 `json:"error_rate"`
	RateLimitHits    int64   `json:"rate_limit_hits"`
}

type AnalysisReport struct {
	From      string         `json:"from"`
	Until     string         `json:"until"`
	Dimension string         `json:"dimension"`
	Items     []AnalysisItem `json:"items"`
}

type AlertRule struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Metric          string    `json:"metric"`
	Operator        string    `json:"operator"`
	Threshold       float64   `json:"threshold"`
	DurationMinutes int       `json:"duration_minutes"`
	Enabled         bool      `json:"enabled"`
	CreatedAt       time.Time `json:"created_at"`
}

type AlertEvent struct {
	ID          int64     `json:"id"`
	RuleID      int64     `json:"rule_id"`
	Name        string    `json:"name"`
	Metric      string    `json:"metric"`
	Value       float64   `json:"value"`
	Status      string    `json:"status"`
	TriggeredAt time.Time `json:"triggered_at"`
}

type Notification struct {
	ID        int64      `json:"id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type OrgSettings struct {
	MFARequired    bool      `json:"mfa_required"`
	IPWhitelist    []string  `json:"ip_whitelist"`
	SessionMinutes int       `json:"session_minutes"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Member struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Phone       string    `json:"phone,omitempty"`
	Role        string    `json:"role"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type Customer struct {
	ID                   int64      `json:"id"`
	Name                 string     `json:"name"`
	Status               string     `json:"status"`
	HealthScore          int        `json:"health_score"`
	RiskLevel            string     `json:"risk_level"`
	RemainingCredits     int64      `json:"remaining_credits"`
	SubscriptionSyncedAt *time.Time `json:"subscription_synced_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
}

type CustomerDetail struct {
	Customer    Customer        `json:"customer"`
	Plan        string          `json:"plan"`
	ActiveKeys  int64           `json:"active_keys"`
	Seats       int64           `json:"seats"`
	RiskActions []RiskControl   `json:"risk_actions"`
	Audits      []AuditActivity `json:"audits"`
}

type AuditActivity struct {
	ResourceType string    `json:"resource_type"`
	ResourceID   int64     `json:"resource_id"`
	Action       string    `json:"action"`
	CreatedAt    time.Time `json:"created_at"`
}

// OrgSubscription is one customer subscription record (ops console view).
type OrgSubscription struct {
	ID               int64      `json:"id"`
	OrgID            int64      `json:"org_id"`
	OrgName          string     `json:"org_name"`
	OrgCode          string     `json:"org_code"`
	PlanName         string     `json:"plan_name"`
	PlanVersionID    int64      `json:"plan_version_id"`
	VersionNo        int64      `json:"version_no"`
	VersionStatus    string     `json:"version_status"`
	VersionPrice     int64      `json:"version_price_cny_micro"`
	VersionCreatedAt *time.Time `json:"version_created_at,omitempty"`
	Tier             string     `json:"tier"`
	SeatCount        int        `json:"seat_count"`
	AllocatedSeats   int64      `json:"allocated_seats"`
	ExternalID       string     `json:"external_id"`
	Status           string     `json:"status"`
	EffectiveAt      time.Time  `json:"effective_at"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	SyncedAt         time.Time  `json:"synced_at"`
	FiveHourCredits  int64      `json:"five_hour_credits_micro"`
	WeeklyCredits    int64      `json:"weekly_credits_micro"`
	MonthlyCredits   int64      `json:"monthly_credits_micro"`
	OrgBalanceCNY    int64      `json:"org_balance_cny_micro"`
}

type OrgSubscriptionSummary struct {
	CustomerCount       int   `json:"customer_count"`
	TotalSeats          int64 `json:"total_seats"`
	TotalAllocatedSeats int64 `json:"total_allocated_seats"`
}

type OrgSubscriptionList struct {
	Items   []OrgSubscription      `json:"items"`
	Summary OrgSubscriptionSummary `json:"summary"`
}

type PlanCatalog struct {
	ID             int64      `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Status         string     `json:"status"`
	PriceCredits   int64      `json:"price_credits"`
	OverflowPolicy string     `json:"overflow_policy"`
	Entitlements   []string   `json:"entitlements"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

type PriceVersion struct {
	ID                 int64      `json:"id"`
	Model              string     `json:"model"`
	InputCreditsPer1K  int64      `json:"input_credits_per_1k"`
	OutputCreditsPer1K int64      `json:"output_credits_per_1k"`
	Status             string     `json:"status"`
	Reason             string     `json:"reason"`
	ApprovedAt         *time.Time `json:"approved_at,omitempty"`
	PublishedAt        *time.Time `json:"published_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type ModelChannel struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	BaseURL      string    `json:"base_url"`
	Status       string    `json:"status"`
	Weight       int       `json:"weight"`
	P95LatencyMS int       `json:"p95_latency_ms"`
	ErrorRate    float64   `json:"error_rate"`
	CreatedAt    time.Time `json:"created_at"`
}

type RoutingRule struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Model          string    `json:"model"`
	ChannelID      int64     `json:"channel_id"`
	OrgScope       string    `json:"org_scope"`
	RegionScope    string    `json:"region_scope"`
	KeyScope       string    `json:"key_scope"`
	TrafficPercent int       `json:"traffic_percent"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"created_at"`
}

type ConfigVersion struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Payload     any        `json:"payload"`
	Snapshot    any        `json:"snapshot"`
	Status      string     `json:"status"`
	EffectiveAt *time.Time `json:"effective_at,omitempty"`
	ReleasedAt  *time.Time `json:"released_at,omitempty"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type ReconciliationRun struct {
	ID              int64     `json:"id"`
	PeriodStart     time.Time `json:"period_start"`
	PeriodEnd       time.Time `json:"period_end"`
	Status          string    `json:"status"`
	TotalRecords    int       `json:"total_records"`
	DifferenceCount int       `json:"difference_count"`
	RunAt           time.Time `json:"run_at"`
}

type ReconciliationDifference struct {
	ID             int64      `json:"id"`
	RunID          int64      `json:"run_id"`
	UserID         int64      `json:"user_id"`
	RequestID      *string    `json:"request_id,omitempty"`
	DifferenceType string     `json:"difference_type"`
	Amount         int64      `json:"amount"`
	Status         string     `json:"status"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type RiskControl struct {
	ID        int64     `json:"id"`
	OrgID     int64     `json:"org_id"`
	RuleName  string    `json:"rule_name"`
	Action    string    `json:"action"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

type OperationsMetrics struct {
	QPS             float64 `json:"qps"`
	SuccessRate     float64 `json:"success_rate"`
	P95LatencyMS    float64 `json:"p95_latency_ms"`
	FirstTokenP95MS float64 `json:"first_token_p95_ms"`
	RateLimitHits   int64   `json:"rate_limit_hits"`
	Requests        int64   `json:"requests"`
	ErrorRequests   int64   `json:"error_requests"`
	MQLag           int64   `json:"mq_lag"`
	BillingPending  int64   `json:"billing_pending"`
}

type RatioVersion struct {
	ID             int64      `json:"id"`
	Version        string     `json:"version"`
	ScopeType      string     `json:"scope_type"`
	Selector       string     `json:"selector"`
	OrgID          *int64     `json:"org_id,omitempty"`
	RatioMicro     int64      `json:"ratio_micro"`
	Status         string     `json:"status"`
	EffectiveAt    time.Time  `json:"effective_at"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	Reason         string     `json:"reason"`
	Remark         string     `json:"remark"`
	CreatedBy      *int64     `json:"created_by,omitempty"`
	CreatedByName  string     `json:"created_by_name"`
	ApprovedBy     *int64     `json:"approved_by,omitempty"`
	ApprovedByName string     `json:"approved_by_name"`
	CreatedAt      time.Time  `json:"created_at"`
}

type RatioSchedule struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	ScopeType     string     `json:"scope_type"`
	OrgID         *int64     `json:"org_id,omitempty"`
	OrgName       string     `json:"org_name"`
	Scene         string     `json:"scene"`
	Timezone      string     `json:"timezone"`
	DaysOfWeek    []int      `json:"days_of_week"`
	StartTime     string     `json:"start_time"`
	EndTime       string     `json:"end_time"`
	Priority      int64      `json:"priority"`
	Status        string     `json:"status"`
	CalendarIDs   []int64    `json:"calendar_ids"`
	CalendarNames []string   `json:"calendar_names"`
	EffectiveAt   time.Time  `json:"effective_at"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type HolidayCalendar struct {
	ID        int64     `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Timezone  string    `json:"timezone"`
	Status    string    `json:"status"`
	DateCount int64     `json:"date_count"`
	CreatedAt time.Time `json:"created_at"`
}

type HolidayDate struct {
	CalendarID int64  `json:"calendar_id"`
	Date       string `json:"date"`
	DayType    string `json:"day_type"`
	Name       string `json:"name"`
}

type PlanVersionSeatTemplate struct {
	SeatType           string `json:"seat_type"`
	SceneRatioSelector string `json:"scene_ratio_selector"`
	FiveHourCredits    int64  `json:"five_hour_credits"`
	WeeklyCredits      int64  `json:"weekly_credits"`
	MonthlyCredits     int64  `json:"monthly_credits"`
	RateLimitTPS       int64  `json:"rate_limit_tps"`
	RateLimitRPM       int64  `json:"rate_limit_rpm"`
	RateLimitTPM       int64  `json:"rate_limit_tpm"`
	ConcurrencyLimit   int64  `json:"concurrency_limit"`
	OverflowPolicy     string `json:"overflow_policy"`
}

type PlanVersion struct {
	ID             int64                     `json:"id"`
	PlanID         int64                     `json:"plan_id"`
	PlanCode       string                    `json:"plan_code"`
	PlanName       string                    `json:"plan_name"`
	VersionNo      int64                     `json:"version_no"`
	BillingMode    string                    `json:"billing_mode"`
	Tier           string                    `json:"tier"`
	PriceCNYMicro  int64                     `json:"price_cny_micro"`
	PriceCNY       float64                   `json:"price_cny"`
	PeriodType     string                    `json:"period_type"`
	ValidityDays   *int64                    `json:"validity_days,omitempty"`
	BaseCredits    int64                     `json:"base_credits"`
	BalanceCredits int64                     `json:"balance_credits"`
	OverflowPolicy string                    `json:"overflow_policy"`
	RateLimitTPS   int64                     `json:"rate_limit_tps"`
	RateLimitRPM   int64                     `json:"rate_limit_rpm"`
	RateLimitTPM   int64                     `json:"rate_limit_tpm"`
	Concurrency    int64                     `json:"concurrency_limit"`
	Models         []string                  `json:"models"`
	SeatTemplates  []PlanVersionSeatTemplate `json:"seat_templates"`
	Status         string                    `json:"status"`
	CreatedBy      *int64                    `json:"created_by,omitempty"`
	CreatedByName  string                    `json:"created_by_name"`
	ApprovedBy     *int64                    `json:"approved_by,omitempty"`
	ApprovedByName string                    `json:"approved_by_name"`
	Reason         string                    `json:"reason"`
	CreatedAt      time.Time                 `json:"created_at"`
}
