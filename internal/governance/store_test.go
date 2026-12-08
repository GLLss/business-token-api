package governance

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/DATA-DOG/go-sqlmock"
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

func TestOpsSummaryScansNumericCredits(t *testing.T) {
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	from := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT COUNT\(\*\),`).
		WithArgs(from, until).
		WillReturnRows(sqlmock.NewRows([]string{"requests", "success", "p95_latency_ms"}).
			AddRow(int64(2), int64(1), 750.0))
	mock.ExpectQuery(`SELECT COUNT\(DISTINCT l\.org_id\)`).
		WithArgs(from, until).
		WillReturnRows(sqlmock.NewRows([]string{"active_organizations"}).AddRow(int64(1)))
	mock.ExpectQuery(`SELECT COALESCE\(SUM\(l\.cost_credits_micro\),0\)::numeric/1000000`).
		WithArgs(from, until).
		WillReturnRows(sqlmock.NewRows([]string{"credits_consumed"}).AddRow("123.456"))

	summary, err := NewStore(database).opsSummary(context.Background(), from, until)
	if err != nil {
		t.Fatal(err)
	}
	if summary.CreditsConsumed != 123.456 {
		t.Fatalf("expected 123.456 credits, got %v", summary.CreditsConsumed)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinanceCenterMatchesLedger(t *testing.T) {
	database := testDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const userID = 4
	// Fresh databases only seed orders for the first user, so make this test self-sufficient.
	defer database.ExecContext(ctx, `DELETE FROM billing_transactions WHERE request_id LIKE 'governance-test-%'`)
	defer database.ExecContext(ctx, `DELETE FROM recharges WHERE order_no LIKE 'governance-test-%'`)
	defer database.ExecContext(ctx, `DELETE FROM billing_orders WHERE order_no LIKE 'governance-test-%'`)
	defer database.ExecContext(ctx, `DELETE FROM quota_accounts WHERE source_id LIKE 'finance-test:%'`)
	if err := seedFinanceFixtures(ctx, database, userID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	center, err := NewStore(database).FinanceCenter(ctx, userID, now.AddDate(0, -1, 0), now.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	var cost int64
	for _, bill := range center.Bills {
		cost += bill.CostCNYMicro
	}
	if len(center.Orders) == 0 || len(center.Recharges) == 0 || center.Balance.TotalMicroYuan <= 0 {
		t.Fatalf("incomplete finance center: %+v", center)
	}
	if cost != 5000000 {
		t.Fatalf("expected 5.00 CNY of bills, got %d micro yuan", cost)
	}
}

func seedFinanceFixtures(ctx context.Context, database *sql.DB, userID int64) error {
	if _, err := database.ExecContext(ctx, `
		INSERT INTO billing_orders(order_no,user_id,amount,status,external_id,paid_at)
		VALUES ('governance-test-order', $1, 1000000, 'paid', 'governance-test-external', now())
		ON CONFLICT (order_no) DO NOTHING`, userID); err != nil {
		return err
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO recharges(order_no,user_id,amount,status,sync_status,external_id,synced_at)
		VALUES ('governance-test-order', $1, 1000000, 'synced', 'success', 'governance-test-external', now())
		ON CONFLICT DO NOTHING`, userID); err != nil {
		return err
	}
	_, err := database.ExecContext(ctx, `
		INSERT INTO billing_transactions(idempotency_key,request_id,user_id,billing_type,
			estimated_micro_credits,actual_micro_credits,released_micro_credits,status,billing_unit,cost_cny_micro,cost_credits_micro,created_at)
		VALUES ('governance-test-tx','governance-test-req',$1,'consume',5000000,5000000,0,'committed','cny',5000000,0,now())
		ON CONFLICT (idempotency_key) DO NOTHING`, userID)
	return err
}
