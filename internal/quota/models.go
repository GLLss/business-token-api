package quota

import (
	"encoding/json"
	"time"
)

type Owner struct {
	Type string
	ID   int64
}

func UserOwner(id int64) Owner         { return Owner{Type: "user", ID: id} }
func OrganizationOwner(id int64) Owner { return Owner{Type: "org", ID: id} }

type Account struct {
	ID                    int64      `json:"id"`
	OrgID                 *int64     `json:"org_id,omitempty"`
	ContractID            *int64     `json:"contract_id,omitempty"`
	OwnerType             string     `json:"owner_type"`
	OwnerID               int64      `json:"owner_id"`
	SourceType            string     `json:"source_type"`
	SourceID              string     `json:"source_id"`
	PeriodType            string     `json:"period_type"`
	PeriodKey             string     `json:"period_key"`
	PeriodStart           *time.Time `json:"period_start,omitempty"`
	ResetAt               *time.Time `json:"reset_at,omitempty"`
	TotalMicroCredits     int64      `json:"total_micro_credits"`
	RemainingMicroCredits int64      `json:"remaining_micro_credits"`
	FrozenMicroCredits    int64      `json:"frozen_micro_credits"`
	OverflowPolicy        string     `json:"overflow_policy"`
	Priority              int        `json:"priority"`
	Status                string     `json:"status"`
	EffectiveAt           time.Time  `json:"effective_at"`
	ExpireAt              *time.Time `json:"expire_at,omitempty"`
}

type Allocation struct {
	AccountID             int64  `json:"account_id"`
	OwnerType             string `json:"owner_type"`
	OwnerID               int64  `json:"owner_id"`
	EstimatedMicroCredits int64  `json:"estimated_micro_credits"`
	ActualMicroCredits    int64  `json:"actual_micro_credits,omitempty"`
}

type Reservation struct {
	RequestID             string          `json:"request_id"`
	UserID                int64           `json:"user_id,omitempty"`
	IDempotencyKey        string          `json:"idempotency_key,omitempty"`
	OwnerType             string          `json:"owner_type"`
	OwnerID               int64           `json:"owner_id"`
	OrgID                 *int64          `json:"org_id,omitempty"`
	SeatID                *int64          `json:"seat_id,omitempty"`
	APIKeyID              int64           `json:"api_key_id"`
	EstimatedMicroCredits int64           `json:"estimated_micro_credits"`
	ActualMicroCredits    int64           `json:"actual_micro_credits"`
	Unit                  string          `json:"unit,omitempty"`
	Allocations           []Allocation    `json:"allocations"`
	Status                string          `json:"status"`
	ExpiresAt             time.Time       `json:"expires_at"`
	AllocationsJSON       json.RawMessage `json:"-"`
}
