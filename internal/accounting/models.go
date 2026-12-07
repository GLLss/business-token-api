package accounting

import "time"

// Balance is the user's CNY cash wallet for API pay-as-you-go spending.
// Amounts are micro yuan (1 CNY = 1e6 micro yuan).
type Balance struct {
	UserID          int64     `json:"user_id"`
	CashMicroYuan   int64     `json:"cash_micro_yuan"`
	FrozenMicroYuan int64     `json:"frozen_micro_yuan"`
	UpdatedAt       time.Time `json:"-"`
}

// LedgerEntry is a billing transaction summary of one request.
type LedgerEntry struct {
	RequestID   string    `json:"request_id"`
	BillingUnit string    `json:"billing_unit"`
	CostCNY     int64     `json:"cost_cny_micro"`
	CostCredits int64     `json:"cost_credits_micro"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

type FinancialOverview struct {
	Balance       Balance       `json:"balance"`
	Available     int64         `json:"available"`
	PendingUsage  int64         `json:"pending_usage"`
	MonthConsumed int64         `json:"month_consumed"`
	MonthStart    string        `json:"month_start"`
	MonthEnd      string        `json:"month_end"`
	Entries       []LedgerEntry `json:"entries"`
}

var ErrInsufficientCredits = &InsufficientCreditsError{}

type InsufficientCreditsError struct{}

func (*InsufficientCreditsError) Error() string { return "insufficient credits" }
