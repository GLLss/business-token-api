package commercial

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func testDatabase(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := os.Getenv("COMMERCIAL_TEST_POSTGRES")
	if databaseURL == "" {
		databaseURL = os.Getenv("POSTGRES_URL")
	}
	if databaseURL == "" {
		t.Skip("set COMMERCIAL_TEST_POSTGRES to run integration test")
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

func TestResetPeriodsRollsExpiredWindowForward(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	store := NewStore(database)

	var orgID int64
	if err := database.QueryRowContext(ctx, `SELECT id FROM organizations ORDER BY id LIMIT 1`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	const sourceID = "reset-test:plan:demo"
	defer database.ExecContext(ctx, `DELETE FROM quota_accounts WHERE source_id=$1`, sourceID)

	if _, err := database.ExecContext(ctx, `
		INSERT INTO quota_accounts(org_id,owner_type,owner_id,source_type,source_id,period_type,period_key,
			total_micro_credits,remaining_micro_credits,overflow_policy,priority,status,unit,reset_at)
		VALUES($1,'org',$1,'period_package',$2,'monthly','monthly:202512',5000000000,1200000000,'organizational_pool',20,'active','credit',now()-interval '1 hour')`,
		orgID, sourceID); err != nil {
		t.Fatal(err)
	}

	reset, err := store.ResetPeriods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if reset == 0 {
		t.Fatalf("expected at least one reset, got %d", reset)
	}
	var oldStatus string
	if err := database.QueryRowContext(ctx, `SELECT status FROM quota_accounts WHERE source_id=$1 AND period_key='monthly:202512'`, sourceID).Scan(&oldStatus); err != nil {
		t.Fatal(err)
	}
	if oldStatus != "expired" {
		t.Fatalf("expired window status = %s", oldStatus)
	}
	var newKey string
	var total, remaining int64
	if err := database.QueryRowContext(ctx, `
		SELECT period_key,total_micro_credits,remaining_micro_credits FROM quota_accounts
		WHERE source_id=$1 AND status='active' AND unit='credit'`, sourceID).Scan(&newKey, &total, &remaining); err != nil {
		t.Fatal(err)
	}
	if total != 5000000000 || remaining != 5000000000 {
		t.Fatalf("fresh window must restore full entitlement: total=%d remaining=%d", total, remaining)
	}
}
