package commercial

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestConsumeTxUsesEntitlementOrder(t *testing.T) {
	databaseURL := os.Getenv("COMMERCIAL_TEST_POSTGRES")
	if databaseURL == "" {
		t.Skip("set COMMERCIAL_TEST_POSTGRES to run integration test")
	}
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	store := NewStore(database)
	if _, err := store.ResetPeriods(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM entitlement_balances WHERE user_id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM seat_quotas WHERE user_id=4`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ResetPeriods(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	deductions, err := ConsumeTx(ctx, tx, 4, 300000)
	if err != nil {
		t.Fatal(err)
	}
	if len(deductions) != 2 || deductions[0].SourceType != "entitlement" || deductions[0].PeriodType != "five_hour" || deductions[0].Credits != 100000 ||
		deductions[1].SourceType != "entitlement" || deductions[1].PeriodType != "weekly" || deductions[1].Credits != 200000 {
		t.Fatalf("unexpected deductions: %+v", deductions)
	}
	var fiveRemaining, weeklyRemaining, monthlyRemaining, balance int64
	if err := tx.QueryRowContext(ctx, `SELECT remaining_credits FROM entitlement_balances WHERE user_id=4 AND period_type='five_hour'`).Scan(&fiveRemaining); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT remaining_credits FROM entitlement_balances WHERE user_id=4 AND period_type='weekly'`).Scan(&weeklyRemaining); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT remaining_credits FROM entitlement_balances WHERE user_id=4 AND period_type='monthly'`).Scan(&monthlyRemaining); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT cash_credits+grant_credits FROM balances WHERE user_id=4`).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if fiveRemaining != 0 || weeklyRemaining != 300000 || monthlyRemaining != 2000000 || balance != 12000000 {
		t.Fatalf("unexpected state: five=%d weekly=%d monthly=%d balance=%d", fiveRemaining, weeklyRemaining, monthlyRemaining, balance)
	}
}
