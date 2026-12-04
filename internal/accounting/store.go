package accounting

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"business-token-api/internal/commercial"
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

func (s *Store) Reserve(ctx context.Context, userID int64, requestID string, credits int64) error {
	if credits <= 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var available int64
	if err := tx.QueryRowContext(ctx, `
		SELECT b.cash_credits + b.grant_credits - b.frozen_credits
			+ COALESCE((SELECT SUM(e.remaining_credits) FROM entitlement_balances e WHERE e.user_id=$1 AND e.reset_at>now()),0)
			+ COALESCE((SELECT SUM(p.remaining_credits) FROM booster_packs p WHERE p.user_id=$1 AND p.status='active' AND (p.expires_at IS NULL OR p.expires_at>now())),0)
			+ COALESCE((SELECT SUM(q.remaining_credits) FROM seat_quotas q WHERE q.user_id=$1 AND q.reset_at>now()),0)
		FROM balances b WHERE b.user_id=$1 FOR UPDATE OF b`, userID).Scan(&available); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInsufficientCredits
		}
		return err
	}
	if available < credits {
		return ErrInsufficientCredits
	}
	if _, err := tx.ExecContext(ctx, `
		WITH inserted AS (
			INSERT INTO frozen_reservations(user_id, request_id, credits, expires_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (request_id) DO NOTHING
			RETURNING credits
		)
		UPDATE balances SET frozen_credits = frozen_credits + inserted.credits, updated_at = now()
		FROM inserted WHERE balances.user_id = $1`,
		userID, requestID, credits, time.Now().Add(5*time.Minute)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RecordRequest(ctx context.Context, log identity.RequestLog) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO request_logs(
			user_id, api_key_id, request_id, trace_id, model, status, upstream_status,
			prompt_tokens, completion_tokens, total_tokens, latency_ms, error,
			stream, first_token_latency_ms, upstream_disconnected
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		log.UserID, log.APIKeyID, log.RequestID, log.TraceID, log.Model, log.Status, log.UpstreamStatus,
		log.PromptTokens, log.CompletionTokens, log.TotalTokens, log.LatencyMS, log.Error,
		log.Stream, log.FirstTokenLatencyMS, log.UpstreamDisconnected); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO request_state_events(request_id,from_status,to_status,reason)
		VALUES ($1,'received',$2,$3)`, log.RequestID, log.Status, stateReason(log)); err != nil {
		return err
	}
	if log.Status != "success" && log.Status != "partial_success" {
		var reservedCredits int64
		err := tx.QueryRowContext(ctx, `
			UPDATE frozen_reservations SET status='released', updated_at=now()
			WHERE request_id = $1 AND status='held' RETURNING credits`, log.RequestID).Scan(&reservedCredits)
		if errors.Is(err, sql.ErrNoRows) {
			return tx.Commit()
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE balances SET frozen_credits = GREATEST(frozen_credits - $2, 0), updated_at=now()
			WHERE user_id=$1`, log.UserID, reservedCredits); err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO usage_events(event_id,user_id,request_id,model,prompt_tokens,completion_tokens,total_tokens)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (event_id) DO NOTHING`,
		log.RequestID, log.UserID, log.RequestID, log.Model, log.PromptTokens, log.CompletionTokens, log.TotalTokens); err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{
		"event_id": log.RequestID, "user_id": log.UserID, "request_id": log.RequestID,
		"model": log.Model, "total_tokens": log.TotalTokens,
	})
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO usage_outbox(event_id,topic,payload) VALUES ($1,'usage.v1',$2)
		ON CONFLICT (event_id) DO NOTHING`, log.RequestID, payload); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ProcessOutbox(ctx context.Context, limit int) (int, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id, o.event_id FROM usage_outbox o
		WHERE o.published_at IS NULL ORDER BY o.id LIMIT $1`, limit)
	if err != nil {
		return 0, err
	}
	var ids []struct {
		ID      int64
		EventID string
	}
	for rows.Next() {
		var item struct {
			ID      int64
			EventID string
		}
		if err := rows.Scan(&item.ID, &item.EventID); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	processed := 0
	for _, item := range ids {
		if err := s.settle(ctx, item.EventID); err != nil {
			if _, writeErr := s.db.ExecContext(ctx, `
				UPDATE usage_outbox SET attempts=attempts+1 WHERE event_id=$1`, item.EventID); writeErr != nil {
				return processed, fmt.Errorf("increase outbox attempts: %w", writeErr)
			}
			continue
		}
		processed++
	}
	return processed, nil
}

func (s *Store) settle(ctx context.Context, eventID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var userID int64
	var totalTokens int64
	if err := tx.QueryRowContext(ctx, `
		SELECT user_id,total_tokens FROM usage_events WHERE event_id=$1`, eventID).Scan(&userID, &totalTokens); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ledger_entries WHERE event_id=$1)`, eventID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		var reservedCredits int64
		err := tx.QueryRowContext(ctx, `SELECT credits FROM frozen_reservations WHERE request_id=$1`, eventID).Scan(&reservedCredits)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := commercial.ConsumeTx(ctx, tx, userID, totalTokens); err != nil {
			return err
		}
		var balanceAfter int64
		if err := tx.QueryRowContext(ctx, `SELECT cash_credits+grant_credits FROM balances WHERE user_id=$1 FOR UPDATE`, userID).Scan(&balanceAfter); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE balances SET frozen_credits=GREATEST(frozen_credits-$2,0), updated_at=now() WHERE user_id=$1`,
			userID, reservedCredits); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ledger_entries(event_id,user_id,entry_type,credits,balance_after)
			VALUES ($1,$2,'debit',$3,$4)`, eventID, userID, totalTokens, balanceAfter); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE usage_events SET status='settled', settled_at=now() WHERE event_id=$1`, eventID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE frozen_reservations SET status='settled', updated_at=now()
		WHERE request_id=$1 AND status='held'`, eventID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE usage_outbox SET published_at=now(), attempts=attempts+1 WHERE event_id=$1`, eventID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ExpireReservations(ctx context.Context) (int, error) {
	result, err := s.db.ExecContext(ctx, `
		WITH expired AS (
			UPDATE frozen_reservations SET status='expired', updated_at=now()
			WHERE status='held' AND expires_at < now() RETURNING user_id, credits, request_id
		), released AS (
			UPDATE balances b SET frozen_credits = GREATEST(b.frozen_credits - e.credits, 0), updated_at=now()
			FROM expired e WHERE b.user_id=e.user_id RETURNING b.user_id
		)
		INSERT INTO compensation_tasks(event_id,operation,reason,status,completed_at)
		SELECT request_id,'release_reservation','reservation timeout','completed',now() FROM expired
		RETURNING id`)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

func (s *Store) FinancialOverview(ctx context.Context, userID int64) (FinancialOverview, error) {
	overview := FinancialOverview{Entries: []LedgerEntry{}}
	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	nextMonth := monthStart.AddDate(0, 1, 0)
	overview.MonthStart = monthStart.Format(time.RFC3339)
	overview.MonthEnd = nextMonth.Format(time.RFC3339)
	if err := s.db.QueryRowContext(ctx, `
		SELECT user_id,cash_credits,grant_credits,frozen_credits FROM balances WHERE user_id=$1`, userID).
		Scan(&overview.Balance.UserID, &overview.Balance.CashCredits, &overview.Balance.GrantCredits, &overview.Balance.FrozenCredits); err != nil {
		return overview, err
	}
	overview.Available = overview.Balance.CashCredits + overview.Balance.GrantCredits - overview.Balance.FrozenCredits
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_tokens),0) FROM usage_events
		WHERE user_id=$1 AND status='pending'`, userID).Scan(&overview.PendingUsage); err != nil {
		return overview, err
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(credits),0) FROM ledger_entries
		WHERE user_id=$1 AND entry_type='debit' AND created_at >= $2 AND created_at < $3`,
		userID, monthStart, nextMonth).Scan(&overview.MonthConsumed); err != nil {
		return overview, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT event_id,entry_type,credits,balance_after,created_at FROM ledger_entries
		WHERE user_id=$1 ORDER BY created_at DESC LIMIT 20`, userID)
	if err != nil {
		return overview, err
	}
	defer rows.Close()
	for rows.Next() {
		entry := LedgerEntry{UserID: userID}
		if err := rows.Scan(&entry.EventID, &entry.EntryType, &entry.Credits, &entry.BalanceAfter, &entry.CreatedAt); err != nil {
			return overview, err
		}
		overview.Entries = append(overview.Entries, entry)
	}
	return overview, rows.Err()
}

func min(left, right int64) int64 {
	if left < right {
		return left
	}
	return right
}

func stateReason(log identity.RequestLog) string {
	switch log.Status {
	case "canceled":
		return "client canceled"
	case "partial_success":
		return "stream ended before completion marker"
	case "billing_uncertain":
		return "stream ended without usage"
	default:
		return log.Status
	}
}
