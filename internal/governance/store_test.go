package governance

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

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
	defer database.ExecContext(ctx, `DELETE FROM ledger_entries WHERE event_id LIKE 'governance-test-%'`)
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
