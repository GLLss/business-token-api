package usage

import "time"

type Summary struct {
	Range            string    `json:"range"`
	Scope            string    `json:"scope"`
	UsedCredits      int64     `json:"used_credits"`
	AvailableCredits int64     `json:"available_credits"`
	TotalCredits     int64     `json:"total_credits"`
	UsageRatio       float64   `json:"usage_ratio"`
	ResetAt          time.Time `json:"reset_at"`
	ActiveUsers      int       `json:"active_users"`
	ActiveUserPeak   int       `json:"active_user_peak"`
	Requests         int       `json:"requests"`
	DailyAverage     int64     `json:"daily_average"`
	CacheHitRate     *float64  `json:"cache_hit_rate"`
	LowPeakRatio     *float64  `json:"low_peak_ratio"`
	RateLimit        int       `json:"rate_limit_per_minute"`
}

type HeatPoint struct {
	Day         string `json:"day"`
	Requests    int    `json:"requests"`
	Credits     int64  `json:"credits"`
	ActiveUsers int    `json:"active_users"`
}

type MemberUsage struct {
	UserID      int64  `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Requests    int    `json:"requests"`
	Credits     int64  `json:"credits"`
}

type TrendPoint struct {
	Timestamp string `json:"timestamp"`
	Requests  int    `json:"requests"`
	Credits   int64  `json:"credits"`
}

type Report struct {
	Summary Summary       `json:"summary"`
	Heatmap []HeatPoint   `json:"heatmap"`
	Members []MemberUsage `json:"members"`
	Trend   []TrendPoint  `json:"trend"`
}
