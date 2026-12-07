package accounting

import (
	"context"
	"database/sql"
	"time"

	"business-token-api/internal/identity"
)

type Store struct {
	identity *identity.Store
	db       *sql.DB
}

func NewStore(identityStore *identity.Store, database *sql.DB) *Store {
	return &Store{identity: identityStore, db: database}
}

func (s *Store) AuthenticateAPIKey(ctx context.Context, plaintext string) (identity.APIKey, identity.User, string, error) {
	return s.identity.AuthenticateAPIKey(ctx, plaintext)
}

func (s *Store) GetModel(ctx context.Context, name string) (identity.Model, error) {
	return s.identity.GetModel(ctx, name)
}

// FinancialOverview reads the user's CNY cash wallet from the canonical
// quota_accounts ledger and monthly consumption from committed billing transactions.
func (s *Store) FinancialOverview(ctx context.Context, userID int64) (FinancialOverview, error) {
	overview := FinancialOverview{Entries: []LedgerEntry{}}
	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	nextMonth := monthStart.AddDate(0, 1, 0)
	overview.MonthStart = monthStart.Format(time.RFC3339)
	overview.MonthEnd = nextMonth.Format(time.RFC3339)

	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_micro_credits),0),COALESCE(SUM(frozen_micro_credits),0)
		FROM quota_accounts
		WHERE owner_type='user' AND owner_id=$1 AND unit='cny' AND status='active'`, userID).
		Scan(&overview.Balance.CashMicroYuan, &overview.Balance.FrozenMicroYuan)
	if err != nil && err != sql.ErrNoRows {
		return overview, err
	}
	overview.Balance.UserID = userID
	overview.Available = overview.Balance.CashMicroYuan - overview.Balance.FrozenMicroYuan
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(cost_cny_micro),0) FROM billing_transactions
		WHERE user_id=$1 AND billing_type='consume' AND status='committed'
		  AND created_at >= $2 AND created_at < $3`, userID, monthStart, nextMonth).
		Scan(&overview.MonthConsumed); err != nil {
		return overview, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT request_id,billing_unit,cost_cny_micro,cost_credits_micro,status,created_at
		FROM billing_transactions
		WHERE user_id=$1 AND billing_type='consume'
		ORDER BY created_at DESC LIMIT 20`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		entry := LedgerEntry{}
		if err := rows.Scan(&entry.RequestID, &entry.BillingUnit, &entry.CostCNY, &entry.CostCredits, &entry.Status, &entry.CreatedAt); err != nil {
			return overview, err
		}
		overview.Entries = append(overview.Entries, entry)
	}
	return overview, rows.Err()
}
