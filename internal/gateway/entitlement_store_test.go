package gateway

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"business-token-api/internal/governance"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func entitlementTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := os.Getenv("GOVERNANCE_TEST_POSTGRES")
	if databaseURL == "" {
		databaseURL = os.Getenv("POSTGRES_URL")
	}
	if databaseURL == "" {
		t.Skip("set GOVERNANCE_TEST_POSTGRES to run integration test")
	}
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Ping(); err != nil {
		database.Close()
		t.Skip("postgres unavailable")
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func TestSeatIssueProvisionsCodingPlanSeatEntitlements(t *testing.T) {
	database := entitlementTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := NewDBStore(database, nil, "")
	govStore := governance.NewStore(database)

	var creatorID, approverID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users ORDER BY id LIMIT 1`).Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users WHERE id<>$1 ORDER BY id LIMIT 1`, creatorID).Scan(&approverID); err != nil {
		t.Skip("needs two internal users")
	}

	const planCode = "three-modes-coding-test"
	defer database.ExecContext(ctx, `DELETE FROM plans WHERE code=$1`, planCode)
	defer database.ExecContext(ctx, `DELETE FROM seats WHERE seat_key=$1`, "three-modes-coding-seat")
	defer database.ExecContext(ctx, `DELETE FROM quota_accounts WHERE source_id LIKE 'plan:%'||$1`, planCode)
	defer database.ExecContext(ctx, `DELETE FROM entitlement_sync_events WHERE event_id LIKE 'three-modes-coding-%'`)
	defer database.ExecContext(ctx, `DELETE FROM org_coding_plan_subscriptions WHERE org_id=(SELECT id FROM organizations ORDER BY id LIMIT 1) AND external_id='three-modes-coding-sub'`)

	version, err := govStore.CreatePlan(ctx, planCode, "Three Modes Coding Test", "integration", "coding_plan", "advanced", governance.PlanVersionInput{
		BillingMode: "coding_plan", Tier: "advanced", PriceCNYMicro: 199_000_000,
		PeriodType: "monthly", OverflowPolicy: "booster",
		SeatTemplates: []governance.PlanVersionSeatTemplate{{
			SeatType: "coding_plan", SceneRatioSelector: "chat",
			FiveHourCredits: 300000, WeeklyCredits: 1500000, MonthlyCredits: 6000000,
			RateLimitTPS: 10, RateLimitRPM: 240, RateLimitTPM: 300000, ConcurrencyLimit: 30,
			OverflowPolicy: "booster",
		}},
		Reason: "three modes integration test", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatalf("create coding_plan plan: %v", err)
	}
	if _, err := govStore.ApprovePlanVersion(ctx, version.ID, approverID); err != nil {
		t.Fatal(err)
	}
	if _, err := govStore.PublishPlanVersion(ctx, version.ID); err != nil {
		t.Fatal(err)
	}

	var orgID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM organizations ORDER BY id LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := database.QueryRowContext(ctx, `SELECT user_id FROM org_users WHERE org_id=$1 ORDER BY user_id LIMIT 1`, orgID).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subscribeEvent := EntitlementEvent{
		EventID:   fmt.Sprintf("three-modes-coding-sub-%d", time.Now().UnixNano()),
		EventType: "coding_plan_subscribe", OrgID: orgID,
		Payload: map[string]any{
			"external_id": "three-modes-coding-sub", "plan_id": float64(version.PlanID),
			"plan_version_id": float64(version.ID), "tier": "advanced", "seat_count": float64(3),
			"five_hour_credits": float64(300000), "weekly_credits": float64(1500000), "monthly_credits": float64(6000000),
		},
	}
	if err := store.ApplyEntitlementEvent(ctx, subscribeEvent); err != nil {
		t.Fatalf("apply coding_plan_subscribe: %v", err)
	}

	event := EntitlementEvent{
		EventID:   fmt.Sprintf("three-modes-coding-seat-%d", time.Now().UnixNano()),
		EventType: "seat_issue", OrgID: orgID,
		Payload: map[string]any{
			"seat_key": "three-modes-coding-seat", "user_id": float64(userID),
			"seat_type": "coding_plan", "plan_id": float64(version.PlanID), "status": "active",
		},
	}
	if err := store.ApplyEntitlementEvent(ctx, event); err != nil {
		t.Fatalf("apply seat_issue: %v", err)
	}
	// Replaying the same event must stay idempotent at the contract-event level.
	if err := store.ApplyEntitlementEvent(ctx, event); err != nil {
		t.Fatalf("replay seat_issue: %v", err)
	}

	var seatID int64
	var seatTPS, seatRPM, seatTPM, seatConcurrency int64
	if err := database.QueryRowContext(ctx, `
		SELECT id,rate_limit_per_second,rate_limit_per_minute,rate_limit_tpm,concurrency_limit
		FROM seats WHERE seat_key=$1`, "three-modes-coding-seat").
		Scan(&seatID, &seatTPS, &seatRPM, &seatTPM, &seatConcurrency); err != nil {
		t.Fatal(err)
	}
	if seatTPS != 10 || seatRPM != 240 || seatTPM != 300000 || seatConcurrency != 30 {
		t.Fatalf("seat limits not applied: tps=%d rpm=%d tpm=%d concurrency=%d", seatTPS, seatRPM, seatTPM, seatConcurrency)
	}

	rows, err := database.QueryContext(ctx, `
		SELECT period_type,period_key,total_micro_credits,remaining_micro_credits,priority,overflow_policy,reset_at
		FROM quota_accounts
		WHERE owner_type='seat' AND owner_id=$1 AND source_type='seat_quota' AND source_id=concat('seat:',$1::bigint,':',period_type)
		ORDER BY priority`, seatID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type seatQuota struct {
		periodType string
		total      int64
		priority   int64
		overflow   string
		hasReset   bool
	}
	quotas := []seatQuota{}
	for rows.Next() {
		var periodType, periodKey, overflow string
		var total, remaining, priority int64
		var resetAt sql.NullTime
		if err := rows.Scan(&periodType, &periodKey, &total, &remaining, &priority, &overflow, &resetAt); err != nil {
			t.Fatal(err)
		}
		quotas = append(quotas, seatQuota{periodType: periodType, total: total, priority: priority, overflow: overflow, hasReset: resetAt.Valid})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(quotas) != 3 {
		t.Fatalf("expected three coding_plan seat quota accounts, got %d", len(quotas))
	}
	expected := []struct {
		period   string
		total    int64
		priority int64
	}{{"five_hour", 300000000000, 10}, {"weekly", 1500000000000, 20}, {"monthly", 6000000000000, 30}}
	for index, want := range expected {
		if quotas[index].periodType != want.period || quotas[index].total != want.total || quotas[index].priority != want.priority {
			t.Fatalf("quota[%d] = %+v, want period=%s total=%d priority=%d", index, quotas[index], want.period, want.total, want.priority)
		}
		if !quotas[index].hasReset {
			t.Fatalf("quota[%d] missing reset_at", index)
		}
		if quotas[index].overflow != "booster" {
			t.Fatalf("quota[%d] overflow = %s, want booster", index, quotas[index].overflow)
		}
	}
}

func TestTokenPlanSeatIssueCreatesMonthlySeatQuota(t *testing.T) {
	database := entitlementTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := NewDBStore(database, nil, "")
	govStore := governance.NewStore(database)

	var creatorID, approverID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users ORDER BY id LIMIT 1`).Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users WHERE id<>$1 ORDER BY id LIMIT 1`, creatorID).Scan(&approverID); err != nil {
		t.Skip("needs two internal users")
	}

	const planCode = "three-modes-token-test"
	defer database.ExecContext(ctx, `DELETE FROM plans WHERE code=$1`, planCode)
	defer database.ExecContext(ctx, `DELETE FROM seats WHERE seat_key=$1`, "three-modes-token-seat")
	defer database.ExecContext(ctx, `DELETE FROM quota_accounts WHERE source_id LIKE 'plan:%'||$1`, planCode)
	defer database.ExecContext(ctx, `DELETE FROM entitlement_sync_events WHERE event_id LIKE 'three-modes-token-%'`)
	defer database.ExecContext(ctx, `DELETE FROM org_token_plan_subscriptions WHERE org_id=(SELECT id FROM organizations ORDER BY id LIMIT 1) AND external_id='three-modes-token-sub'`)

	version, err := govStore.CreatePlan(ctx, planCode, "Three Modes Token Test", "integration", "token_plan", "basic", governance.PlanVersionInput{
		BillingMode: "token_plan", Tier: "basic", PriceCNYMicro: 499_000_000,
		PeriodType: "monthly", OverflowPolicy: "organizational_pool",
		SeatTemplates: []governance.PlanVersionSeatTemplate{{
			SeatType: "token_plan", SceneRatioSelector: "chat",
			MonthlyCredits: 2000000,
			RateLimitTPS:   10, RateLimitRPM: 120, RateLimitTPM: 200000, ConcurrencyLimit: 20,
			OverflowPolicy: "organizational_pool",
		}},
		Reason: "three modes integration test", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatalf("create token_plan plan: %v", err)
	}
	if _, err := govStore.ApprovePlanVersion(ctx, version.ID, approverID); err != nil {
		t.Fatal(err)
	}
	if _, err := govStore.PublishPlanVersion(ctx, version.ID); err != nil {
		t.Fatal(err)
	}

	var orgID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM organizations ORDER BY id LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	var userID int64
	if err := database.QueryRowContext(ctx, `SELECT user_id FROM org_users WHERE org_id=$1 ORDER BY user_id LIMIT 1`, orgID).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	subscribeEvent := EntitlementEvent{
		EventID:   fmt.Sprintf("three-modes-token-sub-%d", time.Now().UnixNano()),
		EventType: "token_plan_subscribe", OrgID: orgID,
		Payload: map[string]any{
			"external_id": "three-modes-token-sub", "plan_id": float64(version.PlanID),
			"plan_version_id": float64(version.ID), "tier": "basic", "seat_count": float64(2),
			"monthly_credits": float64(2000000),
		},
	}
	if err := store.ApplyEntitlementEvent(ctx, subscribeEvent); err != nil {
		t.Fatalf("apply token_plan_subscribe: %v", err)
	}
	var tokenSubStatus string
	if err := database.QueryRowContext(ctx, `SELECT status FROM org_token_plan_subscriptions WHERE org_id=$1 AND external_id='three-modes-token-sub'`, orgID).Scan(&tokenSubStatus); err != nil {
		t.Fatal(err)
	}
	if tokenSubStatus != "active" {
		t.Fatalf("token subscription status = %s, want active", tokenSubStatus)
	}
	// Token Plan subscription records must not create organization-level entitlement accounts.
	var orgQuotaCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM quota_accounts WHERE org_id=$1 AND source_id LIKE 'plan:%'||$2`, orgID, planCode).Scan(&orgQuotaCount); err != nil {
		t.Fatal(err)
	}
	if orgQuotaCount != 0 {
		t.Fatalf("token_plan must not create org-level quota accounts, got %d", orgQuotaCount)
	}

	if err := store.ApplyEntitlementEvent(ctx, EntitlementEvent{
		EventID:   fmt.Sprintf("three-modes-token-seat-%d", time.Now().UnixNano()),
		EventType: "seat_issue", OrgID: orgID,
		Payload: map[string]any{
			"seat_key": "three-modes-token-seat", "user_id": float64(userID),
			"seat_type": "token_plan", "plan_id": float64(version.PlanID), "status": "active",
		},
	}); err != nil {
		t.Fatalf("apply token_plan seat_issue: %v", err)
	}

	var seatID int64
	var total, remaining, priority int64
	var overflow, periodType string
	if err := database.QueryRowContext(ctx, `
		SELECT q.owner_id,q.period_type,q.total_micro_credits,q.remaining_micro_credits,q.priority,q.overflow_policy
		FROM quota_accounts q
		WHERE q.owner_type='seat' AND q.source_type='seat_quota'
		  AND q.source_id=concat('seat:',(SELECT id FROM seats WHERE seat_key=$1),':monthly')`, "three-modes-token-seat").
		Scan(&seatID, &periodType, &total, &remaining, &priority, &overflow); err != nil {
		t.Fatal(err)
	}
	if seatID == 0 || periodType != "monthly" || total != 2000000000000 || remaining != total || priority != 30 || overflow != "organizational_pool" {
		t.Fatalf("token seat quota mismatch: seat=%d period=%s total=%d priority=%d overflow=%s", seatID, periodType, total, priority, overflow)
	}
	if errors.Is(err, sql.ErrNoRows) {
		t.Fatal("missing token plan seat quota")
	}
}
