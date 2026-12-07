package governance

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"business-token-api/internal/identity"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func testDatabase(t *testing.T) *sql.DB {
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

func TestFinanceCenterMatchesLedger(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const userID = 4
	// Fresh databases only seed orders for the first user, so make this test self-sufficient.
	defer database.ExecContext(ctx, `DELETE FROM recharges WHERE order_no LIKE 'governance-test-%'`)
	defer database.ExecContext(ctx, `DELETE FROM billing_orders WHERE order_no LIKE 'governance-test-%'`)
	defer database.ExecContext(ctx, `DELETE FROM ledger_entries WHERE event_id LIKE 'governance-test-%'`)
	if err := seedFinanceFixtures(ctx, database, userID); err != nil {
		t.Fatal(err)
	}
	for index, credits := range []int64{100, 200} {
		if _, err := database.ExecContext(ctx, `
			INSERT INTO ledger_entries(event_id,user_id,entry_type,credits,balance_after,created_at)
			VALUES ($1,$2,'debit',$3,12000000,now())`, "governance-test-"+string(rune('A'+index)), userID, credits); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	center, err := NewStore(database).FinanceCenter(ctx, userID, now.AddDate(0, -1, 0), now.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	var credits int64
	for _, bill := range center.Bills {
		credits += bill.Credits
	}
	if len(center.Orders) == 0 || len(center.Recharges) == 0 || center.Balance.Available <= 0 {
		t.Fatalf("incomplete finance center: %+v", center)
	}
	if credits != 300 {
		t.Fatalf("expected 300 bill credits, got %d", credits)
	}
}

func TestAlertRuleEvaluatesAndNotifies(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const userID = 4
	store := NewStore(database)
	if _, err := database.ExecContext(ctx, `DELETE FROM notifications WHERE user_id=$1 AND title LIKE '%governance-test-rate-limit%'`, userID); err != nil {
		t.Fatal(err)
	}
	rule, err := store.CreateAlertRule(ctx, userID, AlertRule{
		Name: "governance-test-rate-limit", Metric: "rate_limit", Operator: "gt",
		Threshold: 0, DurationMinutes: 5, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer database.ExecContext(ctx, `DELETE FROM notifications WHERE user_id=$1 AND title LIKE '%governance-test-rate-limit%'`, userID)
	defer database.ExecContext(ctx, `DELETE FROM alert_rules WHERE id=$1`, rule.ID)
	var apiKeyID int64
	if err := database.QueryRowContext(ctx, `
		INSERT INTO api_keys(user_id,name,key_hash,key_prefix,status,created_by,key_type,allowed_models,rate_limit_per_minute)
		VALUES ($1,'governance-test-key','governance-test-key-hash','gt','active',$1,'standard','{}',60) RETURNING id`, userID).Scan(&apiKeyID); err != nil {
		t.Fatal(err)
	}
	defer database.ExecContext(ctx, `DELETE FROM api_keys WHERE id=$1`, apiKeyID)
	if _, err := database.ExecContext(ctx, `
		INSERT INTO request_logs(user_id,api_key_id,request_id,trace_id,model,status,prompt_tokens,completion_tokens,total_tokens,latency_ms,error,created_at)
		VALUES ($1,$2,'governance-test-alert','governance-test-alert','gpt-4o-mini','error',1,1,2,10,'rate limit exceeded',now())`,
		userID, apiKeyID); err != nil {
		t.Fatal(err)
	}
	defer database.ExecContext(ctx, `DELETE FROM request_logs WHERE request_id='governance-test-alert'`)
	count, err := store.EvaluateAlerts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one alert, got %d", count)
	}
	var notifications int
	if err := database.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM notifications WHERE user_id=$1 AND title LIKE '%governance-test-rate-limit%'`, userID).Scan(&notifications); err != nil {
		t.Fatal(err)
	}
	if notifications != 1 {
		t.Fatalf("expected one notification, got %d", notifications)
	}
}

func TestRatioVersionLifecycle(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := NewStore(database)

	var creatorID, approverID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users ORDER BY id LIMIT 1`).Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users WHERE id<>$1 ORDER BY id LIMIT 1`, creatorID).Scan(&approverID); err != nil {
		t.Skip("needs at least two internal users for approval separation")
	}
	defer database.ExecContext(ctx, `DELETE FROM ratio_versions WHERE created_by=$1 AND reason='governance-test-ratio'`, creatorID)

	input := RatioVersionInput{
		ScopeType: "model", Selector: "governance-test-model", RatioMicro: 800000,
		EffectiveAt: time.Now().UTC().Add(-time.Minute), Reason: "governance-test-ratio",
		Remark: "lifecycle test", CreatedBy: creatorID,
	}
	first, err := store.CreateRatioVersion(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "draft" {
		t.Fatalf("expected draft, got %s", first.Status)
	}
	if _, err := store.ApproveRatioVersion(ctx, first.ID, creatorID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("self-approval must be rejected, err=%v", err)
	}
	approved, err := store.ApproveRatioVersion(ctx, first.ID, approverID)
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" || approved.ApprovedBy == nil || *approved.ApprovedBy != approverID {
		t.Fatalf("unexpected approved ratio: %+v", approved)
	}
	if _, err := store.PublishRatioVersion(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DisableRatioVersion(ctx, first.ID); err != nil {
		t.Fatal(err)
	}

	second, err := store.CreateRatioVersion(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if second.Version == first.Version {
		t.Fatalf("expected distinct version strings: %s", second.Version)
	}
	if _, err := store.ApproveRatioVersion(ctx, second.ID, approverID); err != nil {
		t.Fatal(err)
	}
	published, err := store.PublishRatioVersion(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if published.Status != "active" {
		t.Fatalf("expected active, got %s", published.Status)
	}
	var firstStatus string
	if err := database.QueryRowContext(ctx, `SELECT status FROM ratio_versions WHERE id=$1`, first.ID).Scan(&firstStatus); err != nil {
		t.Fatal(err)
	}
	if firstStatus != "disabled" {
		t.Fatalf("publishing a new version must disable the old one, got %s", firstStatus)
	}

	rolledBack, err := store.RollbackRatioVersion(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rolledBack.Status != "rolled_back" {
		t.Fatalf("expected rolled_back, got %s", rolledBack.Status)
	}
	if err := database.QueryRowContext(ctx, `SELECT status FROM ratio_versions WHERE id=$1`, first.ID).Scan(&firstStatus); err != nil {
		t.Fatal(err)
	}
	if firstStatus != "active" {
		t.Fatalf("rollback must restore the previous version, got %s", firstStatus)
	}

	items, err := store.ListRatioVersions(ctx, "model", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range items {
		if item.ID == first.ID {
			found = item.CreatedByName != "" || item.ApprovedByName != ""
		}
	}
	if !found {
		t.Fatal("created ratio version missing from list")
	}
}

func TestPlanVersionLifecycleAndSignOrganization(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := NewStore(database)

	var creatorID, approverID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users ORDER BY id LIMIT 1`).Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users WHERE id<>$1 ORDER BY id LIMIT 1`, creatorID).Scan(&approverID); err != nil {
		t.Skip("needs two internal users")
	}
	const code = "gov-test-plan"
	// defer LIFO: restore contract -> delete quota -> delete plan cascade.
	defer database.ExecContext(ctx, `DELETE FROM plans WHERE code=$1`, code)
	defer database.ExecContext(ctx, `DELETE FROM quota_accounts WHERE source_id LIKE 'plan:%gov-test-plan%'`)
	defer database.ExecContext(ctx, `UPDATE contracts SET plan_id=NULL,plan_version_id=NULL,billing_mode='hybrid',updated_at=now() WHERE org_id=(SELECT id FROM organizations ORDER BY id LIMIT 1) AND plan_id IS NOT NULL`)

	first, err := store.CreatePlan(ctx, code, "Governance Test Plan", "integration", "balance", "standard", PlanVersionInput{
		BillingMode: "balance", Tier: "standard", PeriodType: "monthly", BalanceCredits: 5000000,
		RateLimitTPS: 50, RateLimitRPM: 500, RateLimitTPM: 100000, Concurrency: 20,
		Models: []string{"gpt-4o-mini"}, Reason: "governance test", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != "draft" || first.VersionNo != 1 {
		t.Fatalf("unexpected first version: %+v", first)
	}
	if _, err := store.ApprovePlanVersion(ctx, first.ID, creatorID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("self approval must fail, err=%v", err)
	}
	approved, err := store.ApprovePlanVersion(ctx, first.ID, approverID)
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != "approved" || approved.ApprovedBy == nil {
		t.Fatalf("unexpected approved version: %+v", approved)
	}
	published, err := store.PublishPlanVersion(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if published.Status != "active" {
		t.Fatalf("expected active, got %+v", published)
	}

	second, err := store.CreatePlanVersion(ctx, PlanVersionInput{
		PlanID: first.PlanID, BillingMode: "balance", Tier: "standard", PeriodType: "monthly", BalanceCredits: 8000000,
		Models: []string{"gpt-4o-mini", "gpt-4o"}, Reason: "governance test v2", CreatedBy: creatorID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.VersionNo != 2 {
		t.Fatalf("expected version no 2, got %d", second.VersionNo)
	}
	if _, err := store.ApprovePlanVersion(ctx, second.ID, approverID); err != nil {
		t.Fatal(err)
	}
	publishedSecond, err := store.PublishPlanVersion(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if publishedSecond.Status != "active" {
		t.Fatalf("expected second active, got %+v", publishedSecond)
	}
	var firstStatus string
	if err := database.QueryRowContext(ctx, `SELECT status FROM plan_versions WHERE id=$1`, first.ID).Scan(&firstStatus); err != nil {
		t.Fatal(err)
	}
	if firstStatus != "retired" {
		t.Fatalf("publishing v2 must retire v1, got %s", firstStatus)
	}

	var orgID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM organizations ORDER BY id LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	contract, err := store.SignOrganizationPlan(ctx, orgID, second.ID, nil, nil, creatorID)
	if err != nil {
		t.Fatal(err)
	}
	if contract.PlanID == nil || contract.PlanVersionID == nil || *contract.PlanVersionID != second.ID {
		t.Fatalf("unexpected signed contract: %+v", contract)
	}
	var quotaCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM quota_accounts WHERE org_id=$1 AND source_id LIKE 'plan:%'`, orgID).Scan(&quotaCount); err != nil {
		t.Fatal(err)
	}
	if quotaCount != 1 {
		t.Fatalf("expected one plan quota account, got %d", quotaCount)
	}

	// Runtime plan selector: signed plan code takes precedence over billing mode.
	gatewayContract := identity.Contract{}
	var contractNo, billingMode, planCode, planModels string
	err = database.QueryRowContext(ctx, `
		SELECT c.contract_no,c.billing_mode,COALESCE(p.code,''),
		       COALESCE((SELECT array_to_string(array_agg(m.model),',') FROM plan_version_models m WHERE m.plan_version_id=pv.id),'')
		FROM contracts c
		LEFT JOIN plan_versions pv ON pv.id=c.plan_version_id
		LEFT JOIN plans p ON p.id=COALESCE(c.plan_id,pv.plan_id)
		WHERE c.org_id=$1 ORDER BY c.created_at DESC LIMIT 1`, orgID).
		Scan(&contractNo, &billingMode, &planCode, &planModels)
	if err != nil {
		t.Fatal(err)
	}
	gatewayContract.ContractNo = contractNo
	gatewayContract.BillingMode = billingMode
	gatewayContract.PlanCode = planCode
	if gatewayContract.PlanCode != code {
		t.Fatalf("expected plan selector %s, got contract %+v", code, gatewayContract)
	}
}

func seedFinanceFixtures(ctx context.Context, database *sql.DB, userID int64) error {
	if _, err := database.ExecContext(ctx, `
		INSERT INTO billing_orders(order_no,user_id,amount,status,external_id,paid_at)
		VALUES ('governance-test-order', $1, 1000000, 'paid', 'governance-test-external', now())
		ON CONFLICT (order_no) DO NOTHING`, userID); err != nil {
		return err
	}
	_, err := database.ExecContext(ctx, `
		INSERT INTO recharges(order_no,user_id,amount,status,sync_status,external_id,synced_at)
		VALUES ('governance-test-order', $1, 1000000, 'synced', 'success', 'governance-test-external', now())
		ON CONFLICT DO NOTHING`, userID)
	return err
}
