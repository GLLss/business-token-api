package accounting

import "time"

type Balance struct {
	UserID        int64     `json:"user_id"`
	CashCredits   int64     `json:"cash_credits"`
	GrantCredits  int64     `json:"grant_credits"`
	FrozenCredits int64     `json:"frozen_credits"`
	UpdatedAt     time.Time `json:"-"`
}

type LedgerEntry struct {
	EventID      string    `json:"event_id"`
	UserID       int64     `json:"user_id"`
	EntryType    string    `json:"entry_type"`
	Credits      int64     `json:"credits"`
	BalanceAfter int64     `json:"balance_after"`
	CreatedAt    time.Time `json:"created_at"`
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
