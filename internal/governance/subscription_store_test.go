package governance

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestOrgSubscriptionInputValidation(t *testing.T) {
	database, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	store := NewStore(database)

	if _, err := store.ListOrgSubscriptions(context.Background(), "plan"); err == nil {
		t.Fatal("invalid plan_type must fail")
	}
	if _, err := store.ProvisionOrgSubscription(context.Background(),
		ProvisionOrgSubscriptionInput{OrgID: 1, PlanVersionID: 1, SeatCount: 0}); err == nil {
		t.Fatal("non-positive seat_count must fail")
	}
}

func TestProvisionOrgSubscriptionLifecycle(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := NewStore(database)

	var creatorID, approverID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users ORDER BY id LIMIT 1`).Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users WHERE id<>$1 ORDER BY id LIMIT 1`, creatorID).Scan(&approverID); err != nil {
		t.Skip("needs two internal users")
	}
	var orgID, userID int64
	if err := database.QueryRowContext(ctx, `
		SELECT o.id,m.user_id FROM organizations o
		JOIN org_users m ON m.org_id=o.id AND m.role='admin'
		WHERE o.status='active' ORDER BY o.id LIMIT 1`).Scan(&orgID, &userID); err != nil {
		t.Skip("needs an active organization with an admin member")
	}

	const codingPlanCode = "ops-sub-coding-test"
	const tokenPlanCode = "ops-sub-token-test"
	const apiPlanCode = "ops-sub-api-test"
	const seatKey = "ops-sub-test-seat"
	// Cleanup runs LIFO: subscriptions first, then seats, then plans — so FKs never block.
	defer database.ExecContext(ctx, `DELETE FROM plans WHERE code IN ($1,$2,$3)`, codingPlanCode, tokenPlanCode, apiPlanCode)
	defer database.ExecContext(ctx, `DELETE FROM seats WHERE seat_key=$1`, seatKey)
	defer database.ExecContext(ctx, `DELETE FROM org_token_plan_subscriptions WHERE org_id=$1 AND external_id LIKE 'ops-manual-%'`, orgID)
	defer database.ExecContext(ctx, `DELETE FROM org_coding_plan_subscriptions WHERE org_id=$1 AND external_id LIKE 'ops-manual-%'`, orgID)

	// Seed one allocated coding_plan seat so allocated-seat counting is exercised.
	if _, err := database.ExecContext(ctx, `
		INSERT INTO seats(org_id,plan_id,user_id,seat_key,seat_type,status)
		VALUES($1,(SELECT id FROM plans ORDER BY id LIMIT 1),$2,$3,'coding_plan','active')
		ON CONFLICT (seat_key) DO UPDATE SET status='active',org_id=EXCLUDED.org_id`,
		orgID, userID, seatKey); err != nil {
		t.Fatal(err)
	}

	codingVersion, err := store.CreatePlan(ctx, codingPlanCode, "Ops Sub Coding Test", "integration", "coding_plan", "advanced", PlanVersionInput{
		BillingMode: "coding_plan", Tier: "advanced", PriceCNYMicro: 199_000_000,
		PeriodType: "monthly", OverflowPolicy: "booster",
		SeatTemplates: []PlanVersionSeatTemplate{{
			SeatType: "coding_plan", SceneRatioSelector: "chat",
			FiveHourCredits: 300000, WeeklyCredits: 1500000, MonthlyCredits: 6000000,
			RateLimitTPS: 10, RateLimitRPM: 240, RateLimitTPM: 300000, ConcurrencyLimit: 30,
			OverflowPolicy: "booster",
		}},
		Reason: "ops subscription integration test", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatalf("create coding plan: %v", err)
	}
	if _, err := store.ApprovePlanVersion(ctx, codingVersion.ID, approverID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PublishPlanVersion(ctx, codingVersion.ID); err != nil {
		t.Fatal(err)
	}

	// 1. Provision: fields snapshotted from the plan version seat template.
	first, err := store.ProvisionOrgSubscription(ctx, ProvisionOrgSubscriptionInput{
		OrgID: orgID, PlanVersionID: codingVersion.ID, SeatCount: 5,
	})
	if err != nil {
		t.Fatalf("provision coding subscription: %v", err)
	}
	if first.Status != "active" || first.Tier != "advanced" || first.SeatCount != 5 {
		t.Fatalf("unexpected subscription: %+v", first)
	}
	if !strings.HasPrefix(first.ExternalID, "ops-manual-") {
		t.Fatalf("external_id must be ops-manual prefixed, got %q", first.ExternalID)
	}
	if first.FiveHourCredits != 300_000_000_000 || first.WeeklyCredits != 1_500_000_000_000 || first.MonthlyCredits != 6_000_000_000_000 {
		t.Fatalf("credits snapshot mismatch: %+v", first)
	}
	if first.ExpiresAt == nil || first.ExpiresAt.Before(time.Now().AddDate(0, 0, 300)) {
		t.Fatalf("default expiry should be ~365 days out: %v", first.ExpiresAt)
	}
	if first.AllocatedSeats < 1 {
		t.Fatalf("allocated seats should count the seeded seat, got %d", first.AllocatedSeats)
	}

	// 2. List: the record appears with org context.
	list, err := store.ListOrgSubscriptions(ctx, "coding_plan")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range list.Items {
		if item.ID == first.ID {
			found = true
			if item.OrgName == "" || item.OrgCode == "" {
				t.Fatalf("list row missing org context: %+v", item)
			}
			if item.VersionStatus != "active" {
				t.Fatalf("version status = %q, want active", item.VersionStatus)
			}
			if item.VersionPrice != 199_000_000 {
				t.Fatalf("version price = %d, want 199000000", item.VersionPrice)
			}
			if item.VersionCreatedAt == nil {
				t.Fatal("version created_at missing from list row")
			}
		}
	}
	if !found {
		t.Fatal("provisioned subscription missing from list")
	}
	if list.Summary.CustomerCount < 1 || list.Summary.TotalSeats < int64(first.SeatCount) {
		t.Fatalf("summary mismatch: %+v", list.Summary)
	}

	// 3. Re-provision: latest wins, previous active becomes expired.
	second, err := store.ProvisionOrgSubscription(ctx, ProvisionOrgSubscriptionInput{
		OrgID: orgID, PlanVersionID: codingVersion.ID, SeatCount: 8,
	})
	if err != nil {
		t.Fatalf("re-provision coding subscription: %v", err)
	}
	if second.ID == first.ID || second.Status != "active" || second.SeatCount != 8 {
		t.Fatalf("re-provisioned subscription mismatch: %+v", second)
	}
	var firstStatus, secondStatus string
	if err := database.QueryRowContext(ctx, `
		SELECT status FROM org_coding_plan_subscriptions WHERE id=$1`, first.ID).Scan(&firstStatus); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `
		SELECT status FROM org_coding_plan_subscriptions WHERE id=$1`, second.ID).Scan(&secondStatus); err != nil {
		t.Fatal(err)
	}
	if firstStatus != "expired" || secondStatus != "active" {
		t.Fatalf("latest-wins invariant violated: first=%s second=%s", firstStatus, secondStatus)
	}

	// 4. Token plan: monthly-only template, no window credits.
	tokenVersion, err := store.CreatePlan(ctx, tokenPlanCode, "Ops Sub Token Test", "integration", "token_plan", "basic", PlanVersionInput{
		BillingMode: "token_plan", Tier: "basic", PriceCNYMicro: 99_000_000,
		PeriodType: "monthly", OverflowPolicy: "organizational_pool",
		SeatTemplates: []PlanVersionSeatTemplate{{
			SeatType: "token_plan", SceneRatioSelector: "chat", MonthlyCredits: 2000000,
			RateLimitTPS: 10, RateLimitRPM: 120, RateLimitTPM: 200000, ConcurrencyLimit: 20,
			OverflowPolicy: "organizational_pool",
		}},
		Reason: "ops subscription integration test", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatalf("create token plan: %v", err)
	}
	if _, err := store.ApprovePlanVersion(ctx, tokenVersion.ID, approverID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PublishPlanVersion(ctx, tokenVersion.ID); err != nil {
		t.Fatal(err)
	}
	tokenSub, err := store.ProvisionOrgSubscription(ctx, ProvisionOrgSubscriptionInput{
		OrgID: orgID, PlanVersionID: tokenVersion.ID, SeatCount: 3,
	})
	if err != nil {
		t.Fatalf("provision token subscription: %v", err)
	}
	if tokenSub.MonthlyCredits != 2_000_000_000_000 || tokenSub.FiveHourCredits != 0 || tokenSub.WeeklyCredits != 0 {
		t.Fatalf("token subscription snapshot mismatch: %+v", tokenSub)
	}

	// 5. Non-plan billing modes are rejected.
	apiVersion, err := store.CreatePlan(ctx, apiPlanCode, "Ops Sub API Test", "integration", "api", "standard", PlanVersionInput{
		BillingMode: "api", Tier: "standard", PeriodType: "monthly", OverflowPolicy: "reject",
		Reason: "ops subscription integration test", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatalf("create api plan: %v", err)
	}
	if _, err := store.ApprovePlanVersion(ctx, apiVersion.ID, approverID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PublishPlanVersion(ctx, apiVersion.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ProvisionOrgSubscription(ctx, ProvisionOrgSubscriptionInput{
		OrgID: orgID, PlanVersionID: apiVersion.ID, SeatCount: 1,
	}); err == nil {
		t.Fatal("api-mode plan versions must not be provisionable as subscriptions")
	}
}
