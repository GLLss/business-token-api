package gateway

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

func payloadMicroCredits(payload map[string]any) int64 {
	if v, ok := payload["amount_micro_credits"].(float64); ok {
		return int64(v)
	}
	if v, ok := payload["credits"].(float64); ok {
		return int64(v) * 1_000_000
	}
	if v, ok := payload["amount"].(float64); ok {
		return int64(v) * 1_000_000
	}
	return 0
}

func payloadString(payload map[string]any, key, fallback string) string {
	if v, ok := payload[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func payloadInt(payload map[string]any, key string) int64 {
	if v, ok := payload[key].(float64); ok {
		return int64(v)
	}
	return 0
}

func applyContractEventDB(ctx context.Context, s *DBStore, event ContractEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	payloadRaw, err := json.Marshal(event.Payload)
	if err != nil {
		return err
	}
	var receivedID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO contract_sync_events(event_id,event_type,org_id,contract_id,payload,status)
		VALUES($1,$2,$3,$4,$5,'received')
		ON CONFLICT(event_id) DO NOTHING
		RETURNING id`, event.EventID, event.EventType, event.OrgID, event.ContractID, payloadRaw).Scan(&receivedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if event.ContractID == nil && event.Payload["contract_id"] != nil {
		id := payloadInt(event.Payload, "contract_id")
		if id > 0 {
			event.ContractID = &id
		}
	}
	switch event.EventType {
	case "balance_issue":
		amount := payloadMicroCredits(event.Payload)
		if amount <= 0 {
			return fmt.Errorf("balance amount must be positive")
		}
		sourceID := payloadString(event.Payload, "source_id", "external:"+event.EventID)
		periodKey := payloadString(event.Payload, "period_key", "one_time")
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO quota_accounts(org_id,contract_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
				total_micro_credits,remaining_micro_credits,overflow_policy,priority,status)
			VALUES($1,$2,'org',$3,'balance',$4,'one_time',$5,$6,$6,'reject',50,'active')
			ON CONFLICT(org_id,owner_type,owner_id,source_type,source_id,period_key) DO UPDATE SET
				total_micro_credits=quota_accounts.total_micro_credits+EXCLUDED.total_micro_credits,
				remaining_micro_credits=quota_accounts.remaining_micro_credits+EXCLUDED.remaining_micro_credits,
				status='active',updated_at=now()`,
			event.OrgID, event.ContractID, event.OrgID, sourceID, periodKey, amount); err != nil {
			return err
		}
	case "package_issue", "package_reset":
		amount := payloadMicroCredits(event.Payload)
		if amount <= 0 {
			return fmt.Errorf("package amount must be positive")
		}
		sourceID := payloadString(event.Payload, "source_id", "package:"+event.EventID)
		periodType := payloadString(event.Payload, "period_type", "monthly")
		periodKey := payloadString(event.Payload, "period_key", periodType+":"+timeNowDate())
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO quota_accounts(org_id,contract_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
				total_micro_credits,remaining_micro_credits,overflow_policy,priority,status)
			VALUES($1,$2,'org',$3,'period_package',$4,$5,$6,$7,$7,'reject',40,'active')
			ON CONFLICT(org_id,owner_type,owner_id,source_type,source_id,period_key) DO UPDATE SET
				total_micro_credits=EXCLUDED.total_micro_credits,
				remaining_micro_credits=EXCLUDED.remaining_micro_credits,
				reset_at=COALESCE($8::timestamptz,quota_accounts.reset_at),status='active',updated_at=now()`,
			event.OrgID, event.ContractID, event.OrgID, sourceID, periodType, periodKey, amount, event.Payload["reset_at"]); err != nil {
			return err
		}
	case "seat_issue":
		seatID := payloadInt(event.Payload, "seat_id")
		seatKey := payloadString(event.Payload, "seat_key", fmt.Sprintf("seat-%d-%s", event.OrgID, event.EventID))
		userID := payloadInt(event.Payload, "user_id")
		seatType := payloadString(event.Payload, "seat_type", "api")
		status := payloadString(event.Payload, "status", "active")
		resolvedSeatID := seatID
		if seatID > 0 {
			if err := tx.QueryRowContext(ctx, `
				UPDATE seats SET seat_type=$2,project_id=COALESCE(NULLIF($3::text,''),project_id),status=$4,expires_at=$5
				WHERE id=$1 RETURNING id`, seatID, seatType, payloadString(event.Payload, "project_id", ""), status, event.Payload["expires_at"]).Scan(&resolvedSeatID); err != nil {
				return err
			}
		} else if userID > 0 {
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO seats(org_id,plan_id,user_id,seat_key,seat_type,status,effective_at,expires_at)
				VALUES($1,COALESCE(NULLIF($2::bigint,0),(SELECT id FROM plans ORDER BY id LIMIT 1)),$3,$4,$5,$6,now(),$7)
				ON CONFLICT(seat_key) DO UPDATE SET seat_type=EXCLUDED.seat_type,status=EXCLUDED.status,expires_at=COALESCE(EXCLUDED.expires_at,seats.expires_at)
				RETURNING id`,
				event.OrgID, payloadInt(event.Payload, "plan_id"), userID, seatKey, seatType, status, event.Payload["expires_at"]).Scan(&resolvedSeatID); err != nil {
				return err
			}
		} else {
			return fmt.Errorf("seat_issue requires seat_id or user_id")
		}
		if err := provisionSeatEntitlements(ctx, tx, resolvedSeatID, seatType); err != nil {
			return err
		}
	case "entitlement_expire":
		sourceID := payloadString(event.Payload, "source_id", "")
		if sourceID == "" {
			return fmt.Errorf("entitlement_expire requires source_id")
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE quota_accounts SET status='expired',updated_at=now()
			WHERE org_id=$1 AND source_id=$2`, event.OrgID, sourceID); err != nil {
			return err
		}
	case "status_change":
		status := payloadString(event.Payload, "status", "")
		if status == "" {
			return fmt.Errorf("status_change requires status")
		}
		if event.ContractID != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE contracts SET status=$2,updated_at=now() WHERE id=$1`, *event.ContractID, status); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE organizations SET status=$2,updated_at=now() WHERE id=$1`, event.OrgID, status); err != nil {
			return err
		}
	case "usage_report":
	default:
		return fmt.Errorf("unsupported contract event type %s", event.EventType)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE contract_sync_events SET status='processed',processed_at=now() WHERE id=$1`, receivedID); err != nil {
		return err
	}
	return tx.Commit()
}

func timeNowDate() string { return "period" }

// provisionSeatEntitlements applies the signed plan's seat template to a seat:
// rate limits are written onto the seat and each periodic credit window becomes
// a canonical quota_accounts ledger (source_type='seat_quota'; five_hour/weekly/monthly
// priorities are 10/20/30 so seats are consumed before organization pools).
func provisionSeatEntitlements(ctx context.Context, tx *sql.Tx, seatID int64, seatType string) error {
	template := struct {
		fiveHourCredits int64
		weeklyCredits   int64
		monthlyCredits  int64
		rateLimitTPS    int64
		rateLimitRPM    int64
		rateLimitTPM    int64
		concurrency     int64
		overflow        string
	}{}
	err := tx.QueryRowContext(ctx, `
		SELECT pvst.five_hour_credits,pvst.weekly_credits,pvst.monthly_credits,
		       pvst.rate_limit_tps,pvst.rate_limit_rpm,pvst.rate_limit_tpm,pvst.concurrency_limit,pvst.overflow_policy
		FROM plan_version_seat_templates pvst
		JOIN plan_versions pv ON pv.id=pvst.plan_version_id
		JOIN plans p ON p.id=pv.plan_id
		JOIN seats s ON s.plan_id=p.id
		WHERE s.id=$1 AND pvst.seat_type=$2 AND pv.status='active' AND p.status='active'`, seatID, seatType).
		Scan(&template.fiveHourCredits, &template.weeklyCredits, &template.monthlyCredits,
			&template.rateLimitTPS, &template.rateLimitRPM, &template.rateLimitTPM,
			&template.concurrency, &template.overflow)
	if errors.Is(err, sql.ErrNoRows) {
		// Seats without a matching plan template (e.g. legacy api seats) keep defaults.
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE seats SET rate_limit_per_second=$2,rate_limit_per_minute=$3,rate_limit_tpm=$4,concurrency_limit=$5
		WHERE id=$1`,
		seatID, template.rateLimitTPS, template.rateLimitRPM, template.rateLimitTPM, template.concurrency); err != nil {
		return err
	}
	if template.fiveHourCredits > 0 {
		if err := upsertSeatQuotaAccount(ctx, tx, seatID, "five_hour", 10, template.fiveHourCredits, template.overflow); err != nil {
			return err
		}
	}
	if template.weeklyCredits > 0 {
		if err := upsertSeatQuotaAccount(ctx, tx, seatID, "weekly", 20, template.weeklyCredits, template.overflow); err != nil {
			return err
		}
	}
	if template.monthlyCredits > 0 {
		if err := upsertSeatQuotaAccount(ctx, tx, seatID, "monthly", 30, template.monthlyCredits, template.overflow); err != nil {
			return err
		}
	}
	return nil
}

func upsertSeatQuotaAccount(ctx context.Context, tx *sql.Tx, seatID int64, periodType string, priority int64, credits int64, overflow string) error {
	sourceID := fmt.Sprintf("seat:%d:%s", seatID, periodType)
	_, err := tx.ExecContext(ctx, `
		INSERT INTO quota_accounts(org_id,contract_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
			total_micro_credits,remaining_micro_credits,overflow_policy,priority,status,reset_at,effective_at)
		VALUES((SELECT org_id FROM seats WHERE id=$1),
		       (SELECT id FROM contracts WHERE org_id=(SELECT org_id FROM seats WHERE id=$1) AND status='active' ORDER BY created_at DESC LIMIT 1),
		       'seat',$1,'seat_quota',$2,$3,
		       CASE $3
		         WHEN 'five_hour' THEN 'five_hour:'||to_char(date_trunc('hour',now()),'YYYYMMDDHH24')
		         WHEN 'weekly' THEN 'weekly:'||to_char(date_trunc('week',now()),'YYYYMMDD')
		         ELSE 'monthly:'||to_char(date_trunc('month',now()),'YYYYMM')
		       END,
		       $4,$4,$6,$5,'active',
		       CASE $3
		         WHEN 'five_hour' THEN now()+interval '5 hours'
		         WHEN 'weekly' THEN date_trunc('week',now())+interval '7 days'
		         ELSE date_trunc('month',now())+interval '1 month'
		       END,
		       now())
		ON CONFLICT (org_id,owner_type,owner_id,source_type,source_id,period_key) DO UPDATE SET
			total_micro_credits=EXCLUDED.total_micro_credits,
			remaining_micro_credits=EXCLUDED.remaining_micro_credits,
			overflow_policy=EXCLUDED.overflow_policy,status='active',updated_at=now()`,
		seatID, sourceID, periodType, credits*1_000_000, priority, overflow)
	return err
}
