package commercial

import "time"

type Plan struct {
	ID             int64      `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Status         string     `json:"status"`
	PriceCredits   int64      `json:"price_credits"`
	OverflowPolicy string     `json:"overflow_policy"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

type Entitlement struct {
	PeriodType       string    `json:"period_type"`
	PeriodStart      time.Time `json:"period_start"`
	ResetAt          time.Time `json:"reset_at"`
	TotalCredits     int64     `json:"total_credits"`
	RemainingCredits int64     `json:"remaining_credits"`
}

type Booster struct {
	ID               int64      `json:"id"`
	Name             string     `json:"name"`
	TotalCredits     int64      `json:"total_credits"`
	RemainingCredits int64      `json:"remaining_credits"`
	Status           string     `json:"status"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
}

type Seat struct {
	ID      int64         `json:"id"`
	SeatKey string        `json:"seat_key"`
	Status  string        `json:"status"`
	BoundAt time.Time     `json:"bound_at"`
	Quotas  []Entitlement `json:"quotas"`
}

type Overview struct {
	Plan         Plan          `json:"plan"`
	Balance      int64         `json:"balance"`
	Available    int64         `json:"available"`
	Entitlements []Entitlement `json:"entitlements"`
	Boosters     []Booster     `json:"boosters"`
	Seats        []Seat        `json:"seats"`
	Warning      string        `json:"warning,omitempty"`
}

type Deduction struct {
	SourceType string `json:"source_type"`
	PeriodType string `json:"period_type,omitempty"`
	Credits    int64  `json:"credits"`
}

// ConsolePlanWindow is one credit window (5h/weekly/monthly) visible to the
// user console.
type ConsolePlanWindow struct {
	PeriodType     string     `json:"period_type"`
	TotalMicro     int64      `json:"total_micro"`
	RemainingMicro int64      `json:"remaining_micro"`
	ResetAt        *time.Time `json:"reset_at,omitempty"`
}

// ConsolePlanOverview powers the user console plan pages (我的套餐/套餐管理).
type ConsolePlanOverview struct {
	PlanType       string              `json:"plan_type"`
	OrganizationID int64               `json:"organization_id,omitempty"`
	IsOrgAdmin     bool                `json:"is_org_admin"`
	OrgName        string              `json:"org_name,omitempty"`
	Subscription   *PlanSubscriptionVM `json:"subscription,omitempty"`
	MySeat         *MySeatVM           `json:"my_seat,omitempty"`
	AllocatedSeats int64               `json:"allocated_seats"`
	TotalSeats     int                 `json:"total_seats"`
	Windows        []ConsolePlanWindow `json:"windows"`
}

type PlanSubscriptionVM struct {
	Name      string     `json:"name"`
	Tier      string     `json:"tier"`
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type MySeatVM struct {
	SeatID   int64  `json:"seat_id"`
	SeatKey  string `json:"seat_key"`
	SeatType string `json:"seat_type"`
	Status   string `json:"status"`
}

// ---- 用户控制台：团队用量（组织管理员可见） ----

type TeamUsagePoint struct {
	Day    string `json:"day"`
	Credit int64  `json:"credits"`
	Tokens int64  `json:"tokens"`
	Users  int    `json:"users"`
}

type TeamUsageModelDay struct {
	Day    string `json:"day"`
	Model  string `json:"model"`
	Credit int64  `json:"credits"`
	Tokens int64  `json:"tokens"`
}

type TeamUsageMember struct {
	UserID        int64      `json:"user_id"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	RateLimited   bool       `json:"rate_limited"`
	Credits       int64      `json:"credits"`
	Tokens        int64      `json:"tokens"`
	TokensOverage int64      `json:"tokens_overage"`
	MCPOverage    int64      `json:"mcp_overage"`
	LastActive    *time.Time `json:"last_active,omitempty"`
	TrendPercent  float64    `json:"trend_percent"`
}

type TeamUsageMetrics struct {
	CreditsTotal    int64   `json:"credits_total"`
	TokensTotal     int64   `json:"tokens_total"`
	CreditsDailyAvg int64   `json:"credits_daily_avg"`
	CacheHitRate    float64 `json:"cache_hit_rate"`
	LowPeakRatio    float64 `json:"low_peak_ratio"`
}

type TeamUsageActivity struct {
	TotalActiveUsers int              `json:"total_active_users"`
	DailyPeak        int              `json:"daily_peak"`
	PeakDay          string           `json:"peak_day"`
	TotalUsers       int              `json:"total_users"`
	Points           []TeamUsagePoint `json:"points"`
}

type TeamUsageReport struct {
	IsOrgAdmin bool                `json:"is_org_admin"`
	OrgName    string              `json:"org_name"`
	Range      string              `json:"range"`
	From       string              `json:"from"`
	To         string              `json:"to"`
	Activity   TeamUsageActivity   `json:"activity"`
	Current    TeamUsageMetrics    `json:"current"`
	Previous   TeamUsageMetrics    `json:"previous"`
	Days       []TeamUsagePoint    `json:"days"`
	ModelDays  []TeamUsageModelDay `json:"model_days"`
	Members    []TeamUsageMember   `json:"members"`
}

// MyUsageActivity describes one member's all-time usage rhythm.
type MyUsageActivity struct {
	TotalTokens       int64            `json:"total_tokens"`
	PeakTokens        int64            `json:"peak_tokens"`
	PeakDay           string           `json:"peak_day"`
	TotalDurationMs   int64            `json:"total_duration_ms"`
	CurrentStreakDays int              `json:"current_streak_days"`
	LongestStreakDays int              `json:"longest_streak_days"`
	Points            []TeamUsagePoint `json:"points"`
}

// MyUsageReport powers the member-scoped tab of the user console usage page.
type MyUsageReport struct {
	Range     string              `json:"range"`
	From      string              `json:"from"`
	To        string              `json:"to"`
	Activity  MyUsageActivity     `json:"activity"`
	Current   TeamUsageMetrics    `json:"current"`
	Previous  TeamUsageMetrics    `json:"previous"`
	Days      []TeamUsagePoint    `json:"days"`
	ModelDays []TeamUsageModelDay `json:"model_days"`
}
