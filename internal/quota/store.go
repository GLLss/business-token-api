package quota

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var ErrInsufficientCredits = errors.New("insufficient credits")

type DBLedger struct{ db *sql.DB }

func NewDBLedger(db *sql.DB) *DBLedger { return &DBLedger{db: db} }

// Billing units: API pay-as-you-go ledgers hold CNY (micro yuan); plan
// entitlement ledgers hold credits (micro credits).
const (
	UnitCNY    = "cny"
	UnitCredit = "credit"
)

func (s *DBLedger) LoadAccounts(ctx context.Context, owner Owner, seatID *int64, unit string) ([]Account, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,org_id,contract_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
		       period_start,reset_at,total_micro_credits,remaining_micro_credits,frozen_micro_credits,
		       overflow_policy,priority,status,effective_at,expire_at
		FROM quota_accounts
		WHERE status='active' AND effective_at<=now() AND unit=$4
		  AND (expire_at IS NULL OR expire_at>now())
		  AND ((owner_type=$1 AND owner_id=$2) OR (owner_type='seat' AND $3::bigint<>0 AND owner_id=$3))
		ORDER BY priority ASC,id ASC`, owner.Type, owner.ID, derefInt64(seatID), unit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := []Account{}
	for rows.Next() {
		a := Account{}
		var contractID, orgID sql.NullInt64
		var periodStart, resetAt, expireAt sql.NullTime
		if err := rows.Scan(&a.ID, &orgID, &contractID, &a.OwnerType, &a.OwnerID, &a.SourceType, &a.SourceID,
			&a.PeriodType, &a.PeriodKey, &periodStart, &resetAt, &a.TotalMicroCredits, &a.RemainingMicroCredits,
			&a.FrozenMicroCredits, &a.OverflowPolicy, &a.Priority, &a.Status, &a.EffectiveAt, &expireAt); err != nil {
			return nil, err
		}
		if orgID.Valid {
			a.OrgID = &orgID.Int64
		}
		if contractID.Valid {
			a.ContractID = &contractID.Int64
		}
		if periodStart.Valid {
			a.PeriodStart = &periodStart.Time
		}
		if resetAt.Valid {
			a.ResetAt = &resetAt.Time
		}
		if expireAt.Valid {
			a.ExpireAt = &expireAt.Time
		}
		accounts = append(accounts, a)
	}
	return accounts, rows.Err()
}

func (s *DBLedger) Reserve(ctx context.Context, requestID, idempotencyKey string, owner Owner, seatID *int64, apiKeyID, estimated int64, accounts []Account) (*Reservation, error) {
	existing, err := s.GetByRequest(ctx, requestID)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	remaining := estimated
	allocations := []Allocation{}
	for _, account := range accounts {
		if remaining <= 0 {
			break
		}
		available := account.RemainingMicroCredits - account.FrozenMicroCredits
		if available <= 0 {
			continue
		}
		take := minInt64(available, remaining)
		allocations = append(allocations, Allocation{AccountID: account.ID, OwnerType: account.OwnerType, OwnerID: account.OwnerID, EstimatedMicroCredits: take})
		remaining -= take
	}
	if remaining > 0 {
		return nil, ErrInsufficientCredits
	}
	reservation := &Reservation{RequestID: requestID, IDempotencyKey: idempotencyKey, OwnerType: owner.Type, OwnerID: owner.ID,
		OrgID: ownerOrgID(owner, accounts), SeatID: seatID,
		APIKeyID: apiKeyID, EstimatedMicroCredits: estimated, Allocations: allocations, Status: "held",
		ExpiresAt: time.Now().Add(5 * time.Minute)}
	raw, err := json.Marshal(allocations)
	if err != nil {
		return nil, err
	}
	reservation.AllocationsJSON = raw
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO quota_frozen_records(request_id,idempotency_key,owner_type,owner_id,org_id,seat_id,api_key_id,estimated_micro_credits,allocations,status,expires_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,'held',$10)
		ON CONFLICT(request_id) DO NOTHING`, requestID, idempotencyKey, owner.Type, owner.ID, reservation.OrgID, seatID, apiKeyID, estimated, raw, reservation.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return reservation, nil
}

func (s *DBLedger) GetByRequest(ctx context.Context, requestID string) (*Reservation, error) {
	r := Reservation{}
	var seatID, orgID sql.NullInt64
	var actual sql.NullInt64
	var allocations []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT request_id,COALESCE(idempotency_key,''),owner_type,owner_id,org_id,seat_id,COALESCE(api_key_id,0),
		       estimated_micro_credits,actual_micro_credits,allocations,status,expires_at
		FROM quota_frozen_records WHERE request_id=$1`, requestID).
		Scan(&r.RequestID, &r.IDempotencyKey, &r.OwnerType, &r.OwnerID, &orgID, &seatID, &r.APIKeyID, &r.EstimatedMicroCredits, &actual, &allocations, &r.Status, &r.ExpiresAt)
	if err != nil {
		return nil, err
	}
	if orgID.Valid {
		r.OrgID = &orgID.Int64
	}
	if seatID.Valid {
		r.SeatID = &seatID.Int64
	}
	if actual.Valid {
		r.ActualMicroCredits = actual.Int64
	}
	if err := json.Unmarshal(allocations, &r.Allocations); err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *DBLedger) MarkCommitted(ctx context.Context, reservation Reservation) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE quota_frozen_records SET actual_micro_credits=$2,status='committed',released_at=now()
		WHERE request_id=$1 AND status='held'`, reservation.RequestID, reservation.ActualMicroCredits)
	return err
}

func (s *DBLedger) MarkReleased(ctx context.Context, requestID, status string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE quota_frozen_records SET status=$2,released_at=now()
		WHERE request_id=$1 AND status IN ('held','compensating')`, requestID, status)
	return err
}

func (s *DBLedger) Expire(ctx context.Context, limit int) (int64, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE quota_frozen_records SET status='expired',released_at=now()
		WHERE id IN (SELECT id FROM quota_frozen_records WHERE status='held' AND expires_at<now() ORDER BY expires_at LIMIT $1)
		RETURNING 1`, limit)
	if err != nil {
		return 0, err
	}
	affected, _ := result.RowsAffected()
	return affected, nil
}

func allocateActual(reservation Reservation, actual int64) ([]Allocation, error) {
	if actual > reservation.EstimatedMicroCredits {
		return nil, fmt.Errorf("actual credits exceed frozen reservation")
	}
	left := actual
	result := make([]Allocation, len(reservation.Allocations))
	for i, item := range reservation.Allocations {
		result[i] = Allocation{AccountID: item.AccountID, EstimatedMicroCredits: item.EstimatedMicroCredits}
		if left <= 0 {
			continue
		}
		take := minInt64(item.EstimatedMicroCredits, left)
		result[i].ActualMicroCredits = take
		left -= take
	}
	if left > 0 {
		return nil, fmt.Errorf("cannot allocate actual credits")
	}
	return result, nil
}

func ownerOrgID(owner Owner, accounts []Account) *int64 {
	if owner.Type != "org" {
		return nil
	}
	for _, account := range accounts {
		if account.OrgID != nil {
			return account.OrgID
		}
	}
	v := owner.ID
	return &v
}

func derefInt64(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
