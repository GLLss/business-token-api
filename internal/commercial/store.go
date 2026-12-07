package commercial

import (
	"context"
	"database/sql"
	"time"
)

type Store struct{ db *sql.DB }

func NewStore(database *sql.DB) *Store { return &Store{db: database} }

// Overview reads the customer entitlement view from the canonical quota_accounts ledger:
// seat credits (Coding Plan / Token Plan windows) plus the CNY cash balance for API mode.
func (s *Store) Overview(ctx context.Context, userID int64) (Overview, error) {
	overview := Overview{Entitlements: []Entitlement{}, Boosters: []Booster{}, Seats: []Seat{}}

	rows, err := s.db.QueryContext(ctx, `
		SELECT q.period_type,q.period_start,q.reset_at,q.total_micro_credits,q.remaining_micro_credits
		FROM quota_accounts q
		JOIN seats st ON st.id=q.owner_id
		WHERE q.owner_type='seat' AND st.user_id=$1 AND q.unit='credit' AND q.status='active'
		  AND q.effective_at<=now() AND (q.expire_at IS NULL OR q.expire_at>now())
		ORDER BY q.priority,q.reset_at NULLS LAST`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		item := Entitlement{}
		if err := rows.Scan(&item.PeriodType, &item.PeriodStart, &item.ResetAt,
			&item.TotalCredits, &item.RemainingCredits); err != nil {
			return overview, err
		}
		item.TotalCredits /= 1_000_000
		item.RemainingCredits /= 1_000_000
		overview.Entitlements = append(overview.Entitlements, item)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `
		SELECT q.period_type,q.period_start,q.reset_at,q.total_micro_credits,q.remaining_micro_credits
		FROM quota_accounts q
		JOIN seat_bindings sb ON sb.seat_id=q.owner_id
		JOIN org_users ou ON ou.org_id=sb.org_id AND ou.user_id=$1
		WHERE q.owner_type='seat' AND q.unit='credit' AND q.status='active'
		  AND q.effective_at<=now() AND (q.expire_at IS NULL OR q.expire_at>now())
		ORDER BY q.priority,q.reset_at NULLS LAST`, userID)
	if err != nil {
		return overview, err
	}
	for rows.Next() {
		item := Entitlement{}
		if err := rows.Scan(&item.PeriodType, &item.PeriodStart, &item.ResetAt,
			&item.TotalCredits, &item.RemainingCredits); err != nil {
			return overview, err
		}
		item.TotalCredits /= 1_000_000
		item.RemainingCredits /= 1_000_000
		overview.Entitlements = append(overview.Entitlements, item)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows.Close()

	rows, err = s.db.QueryContext(ctx, `
		SELECT id,seat_key,status,bound_at FROM seats WHERE user_id=$1 AND status='active' ORDER BY id`, userID)
	if err != nil {
		return overview, err
	}
	for rows.Next() {
		seat := Seat{Quotas: []Entitlement{}}
		if err := rows.Scan(&seat.ID, &seat.SeatKey, &seat.Status, &seat.BoundAt); err != nil {
			return overview, err
		}
		overview.Seats = append(overview.Seats, seat)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows.Close()

	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(remaining_micro_credits-frozen_micro_credits),0)
		FROM quota_accounts
		WHERE owner_type='user' AND owner_id=$1 AND unit='cny' AND status='active'`, userID).
		Scan(&overview.Balance); err != nil && err != sql.ErrNoRows {
		return overview, err
	}
	overview.Available = overview.Balance
	for _, item := range overview.Entitlements {
		overview.Available += item.RemainingCredits
	}
	for _, seat := range overview.Seats {
		_ = seat
	}
	if overview.Available < 1000000 {
		overview.Warning = "可用额度不足"
	}
	return overview, nil
}

// ResetPeriods rolls expired period ledgers forward: an account whose window
// ended is expired and replaced by a fresh window of the same size, keeping
// source identity, owner and overflow policy.
func (s *Store) ResetPeriods(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
		SELECT id,org_id,contract_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
		       total_micro_credits,overflow_policy,priority,reset_at,expire_at
		FROM quota_accounts
		WHERE status='active' AND period_type IN ('five_hour','weekly','monthly','quarterly','yearly')
		  AND reset_at IS NOT NULL AND reset_at<=now()
		FOR UPDATE`)
	if err != nil {
		return 0, err
	}
	type expiredAccount struct {
		orgID, contractID, ownerID          sql.NullInt64
		id, ownerType, sourceType, sourceID int64
		ownerTypeText, sourceTypeText       string
		sourceIDText, periodType, periodKey string
		total, priority                     int64
		overflow                            string
		resetAt, expireAt                   sql.NullTime
	}
	accounts := []expiredAccount{}
	for rows.Next() {
		item := expiredAccount{}
		if err := rows.Scan(&item.id, &item.orgID, &item.contractID, &item.ownerTypeText, &item.ownerID,
			&item.sourceTypeText, &item.sourceIDText, &item.periodType, &item.periodKey,
			&item.total, &item.overflow, &item.priority, &item.resetAt, &item.expireAt); err != nil {
			rows.Close()
			return 0, err
		}
		accounts = append(accounts, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()

	resetCount := 0
	for _, account := range accounts {
		if _, err := tx.ExecContext(ctx, `UPDATE quota_accounts SET status='expired',updated_at=now() WHERE id=$1`, account.id); err != nil {
			return 0, err
		}
		nextKey, nextReset := nextPeriodWindow(account.periodType, account.resetAt.Time)
		if account.expireAt.Valid && account.expireAt.Time.Before(nextReset) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO quota_accounts(org_id,contract_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
				total_micro_credits,remaining_micro_credits,overflow_policy,priority,status,unit,reset_at,effective_at,expire_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$9,$10,$11,'active','credit',$12,now(),$13)
			ON CONFLICT (org_id,owner_type,owner_id,source_type,source_id,period_key) DO NOTHING`,
			account.orgID, account.contractID, account.ownerTypeText, account.ownerID,
			account.sourceTypeText, account.sourceIDText, account.periodType, nextKey,
			account.total, account.overflow, account.priority, nextReset, account.expireAt); err != nil {
			return 0, err
		}
		resetCount++
	}
	return resetCount, tx.Commit()
}

func nextPeriodWindow(periodType string, previousReset time.Time) (string, time.Time) {
	switch periodType {
	case "five_hour":
		return "five_hour:" + previousReset.Add(5*time.Hour).Format("200601021504"), previousReset.Add(5 * time.Hour)
	case "weekly":
		next := previousReset.Add(7 * 24 * time.Hour)
		return "weekly:" + next.Format("20060102"), next
	case "quarterly":
		next := previousReset.AddDate(0, 3, 0)
		return "quarterly:" + next.Format("200601"), next
	case "yearly":
		next := previousReset.AddDate(1, 0, 0)
		return "yearly:" + next.Format("2006"), next
	default:
		next := previousReset.AddDate(0, 1, 0)
		return "monthly:" + next.Format("200601"), next
	}
}
