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
