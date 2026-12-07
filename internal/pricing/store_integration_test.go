package pricing

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func integrationDatabase(t *testing.T) *sql.DB {
	t.Helper()
	databaseURL := os.Getenv("PRICING_TEST_POSTGRES")
	if databaseURL == "" {
		databaseURL = os.Getenv("POSTGRES_URL")
	}
	if databaseURL == "" {
		t.Skip("set PRICING_TEST_POSTGRES to run integration test")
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

func TestActiveModelRatioAffectsCalculation(t *testing.T) {
	database := integrationDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	store := NewStore(database)
	defer database.ExecContext(ctx, `DELETE FROM ratio_versions WHERE selector='pricing-test-model'`)

	var creatorID sql.NullInt64
	if err := database.QueryRowContext(ctx, `SELECT id FROM internal_users ORDER BY id LIMIT 1`).Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO ratio_versions(version,scope_type,selector,ratio_micro,status,effective_at,reason,remark,created_by)
		VALUES('ratio-pricing-test','model','pricing-test-model',800000,'active',now(),'pricing integration test','',NULL)`); err != nil {
		t.Fatal(err)
	}
	ratios, err := store.Ratios(ctx, 0, "pricing-test-model", "balance", "none", "chat")
	if err != nil {
		t.Fatal(err)
	}
	var global, model int
	for _, ratio := range ratios {
		if ratio.Scope == "global" {
			global = int(ratio.RatioMicro)
		}
		if ratio.Scope == "model" && ratio.Selector == "pricing-test-model" {
			model = int(ratio.RatioMicro)
		}
	}
	if global != 1000000 || model != 800000 {
		t.Fatalf("expected global=1000000 model=800000, got global=%d model=%d (%+v)", global, model, ratios)
	}
	usage := TokenUsage{InputTokens: MicroUnit}
	base, final := CalculateCNY(usage, nil, Price{InputPriceMicroYuanPerMillion: MicroUnit}, nil, ratios)
	if base != MicroUnit || final != 800000 {
		t.Fatalf("expected base=1000000 final=800000, got base=%d final=%d", base, final)
	}
	snapshot := Snapshot(Price{Version: "price-test"}, ratios)
	if snapshot["model:pricing-test-model"] != int64(800000) {
		t.Fatalf("snapshot must preserve the applied ratio, got %+v", snapshot)
	}
}
