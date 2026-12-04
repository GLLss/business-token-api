package commercial

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var ErrInsufficientCredits = errors.New("insufficient credits")

type Store struct {
	db *sql.DB
}

func NewStore(database *sql.DB) *Store { return &Store{db: database} }

func (s *Store) Overview(ctx context.Context, userID int64) (Overview, error) {
	overview := Overview{Entitlements: []Entitlement{}, Boosters: []Booster{}, Seats: []Seat{}}
	err := s.db.QueryRowContext(ctx, `
		SELECT p.id,p.code,p.name,p.status,p.price_credits,p.overflow_policy,us.expires_at
		FROM user_subscriptions us JOIN plans p ON p.id=us.plan_id
		WHERE us.user_id=$1 AND us.status='active' ORDER BY us.id DESC LIMIT 1`, userID).
		Scan(&overview.Plan.ID, &overview.Plan.Code, &overview.Plan.Name, &overview.Plan.Status,
			&overview.Plan.PriceCredits, &overview.Plan.OverflowPolicy, &overview.Plan.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return overview, nil
	}
	if err != nil {
		return overview, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT period_type,period_start,reset_at,total_credits,remaining_credits
		FROM entitlement_balances WHERE user_id=$1 AND reset_at > now() ORDER BY reset_at`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		item := Entitlement{}
		if err := rows.Scan(&item.PeriodType, &item.PeriodStart, &item.ResetAt, &item.TotalCredits, &item.RemainingCredits); err != nil {
			return overview, err
		}
		overview.Entitlements = append(overview.Entitlements, item)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT id,name,total_credits,remaining_credits,status,expires_at FROM booster_packs
		WHERE user_id=$1 AND status='active' AND (expires_at IS NULL OR expires_at > now()) ORDER BY id`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		item := Booster{}
		if err := rows.Scan(&item.ID, &item.Name, &item.TotalCredits, &item.RemainingCredits, &item.Status, &item.ExpiresAt); err != nil {
			return overview, err
		}
		overview.Boosters = append(overview.Boosters, item)
	}
	if err := rows.Err(); err != nil {
		return overview, err
	}
	rows, err = s.db.QueryContext(ctx, `
		SELECT id,seat_key,status,bound_at FROM seats WHERE user_id=$1 AND status='active' ORDER BY id`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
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
	for index := range overview.Seats {
		rows, err = s.db.QueryContext(ctx, `
			SELECT period_type,period_start,reset_at,total_credits,remaining_credits FROM seat_quotas
			WHERE seat_id=$1 AND reset_at > now() ORDER BY reset_at`, overview.Seats[index].ID)
		if err != nil {
			return overview, err
		}
		for rows.Next() {
			item := Entitlement{}
			if err := rows.Scan(&item.PeriodType, &item.PeriodStart, &item.ResetAt, &item.TotalCredits, &item.RemainingCredits); err != nil {
				rows.Close()
				return overview, err
			}
			overview.Seats[index].Quotas = append(overview.Seats[index].Quotas, item)
		}
		rows.Close()
		if err != nil {
			return overview, err
		}
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT cash_credits+grant_credits-frozen_credits FROM balances WHERE user_id=$1`, userID).Scan(&overview.Balance); err != nil {
		return overview, err
	}
	overview.Available = overview.Balance
	for _, item := range overview.Entitlements {
		overview.Available += item.RemainingCredits
	}
	for _, item := range overview.Boosters {
		overview.Available += item.RemainingCredits
	}
	for _, seat := range overview.Seats {
		for _, quota := range seat.Quotas {
			overview.Available += quota.RemainingCredits
		}
	}
	if overview.Plan.ExpiresAt != nil && overview.Plan.ExpiresAt.Before(time.Now().Add(72*time.Hour)) {
		overview.Warning = "套餐将在 72 小时内到期"
	} else if overview.Available < 100000 {
		overview.Warning = "可用额度不足 100,000 credits"
	}
	return overview, nil
}

func (s *Store) ResetPeriods(ctx context.Context) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, periodType := range []string{"five_hour", "weekly", "monthly"} {
		start, reset := periodWindow(periodType, time.Now().UTC())
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO entitlement_balances(user_id,period_type,period_start,reset_at,total_credits,remaining_credits)
			SELECT us.user_id,pe.period_type,$2,$3,pe.credits,pe.credits
			FROM user_subscriptions us JOIN plan_entitlements pe ON pe.plan_id=us.plan_id
			WHERE us.status='active' AND (us.expires_at IS NULL OR us.expires_at > now()) AND pe.period_type=$1
			ON CONFLICT (user_id,period_type,period_start) DO NOTHING`, periodType, start, reset); err != nil {
			return 0, fmt.Errorf("reset %s entitlements: %w", periodType, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO seat_quotas(seat_id,user_id,period_type,period_start,reset_at,total_credits,remaining_credits)
			SELECT s.id,s.user_id,$1,$2,$3,$4,$4 FROM seats s
			JOIN user_subscriptions us ON us.user_id=s.user_id
			WHERE s.status='active' AND us.status='active' AND (us.expires_at IS NULL OR us.expires_at > now())
			ON CONFLICT (seat_id,period_type,period_start) DO NOTHING`,
			periodType, start, reset, seatQuota(periodType)); err != nil {
			return 0, fmt.Errorf("reset %s seat quotas: %w", periodType, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE booster_packs SET status='expired'
		WHERE status='active' AND expires_at IS NOT NULL AND expires_at <= now()`); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return 3, nil
}

func ConsumeTx(ctx context.Context, tx *sql.Tx, userID, amount int64) ([]Deduction, error) {
	if amount <= 0 {
		return []Deduction{}, nil
	}
	deductions := []Deduction{}
	remaining := amount
	for _, source := range []struct {
		periodType string
		query      string
	}{
		{"five_hour", `SELECT id FROM entitlement_balances WHERE user_id=$1 AND period_type='five_hour' AND reset_at>now() AND remaining_credits>0 ORDER BY reset_at LIMIT 1 FOR UPDATE`},
		{"weekly", `SELECT id FROM entitlement_balances WHERE user_id=$1 AND period_type='weekly' AND reset_at>now() AND remaining_credits>0 ORDER BY reset_at LIMIT 1 FOR UPDATE`},
		{"monthly", `SELECT id FROM entitlement_balances WHERE user_id=$1 AND period_type='monthly' AND reset_at>now() AND remaining_credits>0 ORDER BY reset_at LIMIT 1 FOR UPDATE`},
	} {
		for remaining > 0 {
			var id int64
			err := tx.QueryRowContext(ctx, source.query, userID).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				break
			}
			if err != nil {
				return nil, err
			}
			consumed, err := consumeRow(ctx, tx, `UPDATE entitlement_balances SET remaining_credits=remaining_credits-LEAST(remaining_credits,$1) WHERE id=$2 RETURNING total_credits-remaining_credits`, remaining, id)
			if err != nil {
				return nil, err
			}
			if consumed == 0 {
				break
			}
			deductions = append(deductions, Deduction{SourceType: "entitlement", PeriodType: source.periodType, Credits: consumed})
			remaining -= consumed
		}
	}
	for remaining > 0 {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM booster_packs WHERE user_id=$1 AND status='active' AND (expires_at IS NULL OR expires_at>now()) AND remaining_credits>0 ORDER BY id LIMIT 1 FOR UPDATE`, userID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		consumed, err := consumeRow(ctx, tx, `UPDATE booster_packs SET remaining_credits=remaining_credits-LEAST(remaining_credits,$1), status=CASE WHEN remaining_credits=$1 THEN 'used' ELSE status END WHERE id=$2 RETURNING total_credits-remaining_credits`, remaining, id)
		if err != nil {
			return nil, err
		}
		if consumed == 0 {
			break
		}
		deductions = append(deductions, Deduction{SourceType: "booster", Credits: consumed})
		remaining -= consumed
	}
	for remaining > 0 {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM seat_quotas WHERE user_id=$1 AND reset_at>now() AND remaining_credits>0 ORDER BY reset_at LIMIT 1 FOR UPDATE`, userID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		consumed, err := consumeRow(ctx, tx, `UPDATE seat_quotas SET remaining_credits=remaining_credits-LEAST(remaining_credits,$1) WHERE id=$2 RETURNING total_credits-remaining_credits`, remaining, id)
		if err != nil {
			return nil, err
		}
		if consumed == 0 {
			break
		}
		deductions = append(deductions, Deduction{SourceType: "seat", Credits: consumed})
		remaining -= consumed
	}
	if remaining > 0 {
		var cash, grant int64
		if err := tx.QueryRowContext(ctx, `SELECT cash_credits,grant_credits FROM balances WHERE user_id=$1 FOR UPDATE`, userID).Scan(&cash, &grant); err != nil {
			return nil, err
		}
		if cash+grant < remaining {
			return nil, ErrInsufficientCredits
		}
		fromCash := min(cash, remaining)
		fromGrant := remaining - fromCash
		if _, err := tx.ExecContext(ctx, `UPDATE balances SET cash_credits=cash_credits-$2,grant_credits=grant_credits-$3,updated_at=now() WHERE user_id=$1`, userID, fromCash, fromGrant); err != nil {
			return nil, err
		}
		deductions = append(deductions, Deduction{SourceType: "balance", Credits: remaining})
	}
	return deductions, nil
}

func consumeRow(ctx context.Context, tx *sql.Tx, query string, amount int64, id int64) (int64, error) {
	var consumed int64
	err := tx.QueryRowContext(ctx, query, amount, id).Scan(&consumed)
	return consumed, err
}

func periodWindow(periodType string, now time.Time) (time.Time, time.Time) {
	switch periodType {
	case "five_hour":
		start := now.Truncate(5 * time.Hour)
		return start, start.Add(5 * time.Hour)
	case "weekly":
		weekday := int(now.Weekday())
		if weekday == 0 {
			weekday = 7
		}
		start := now.AddDate(0, 0, -(weekday - 1)).Truncate(24 * time.Hour)
		return start, start.AddDate(0, 0, 7)
	default:
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		return start, start.AddDate(0, 1, 0)
	}
}

func seatQuota(periodType string) int64 {
	switch periodType {
	case "five_hour":
		return 10000
	case "weekly":
		return 50000
	default:
		return 200000
	}
}

func min(left, right int64) int64 {
	if left < right {
		return left
	}
	return right
}
