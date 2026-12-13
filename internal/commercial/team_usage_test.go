package commercial

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestDebugTeamUsage(t *testing.T) {
	databaseURL := os.Getenv("GOVERNANCE_TEST_POSTGRES")
	if databaseURL == "" {
		databaseURL = os.Getenv("POSTGRES_URL")
	}
	if databaseURL == "" {
		t.Skip("no database")
	}
	database, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	var userID int64
	if err := database.QueryRow(`SELECT id FROM users WHERE email='yf@demo.test'`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	item, err := NewStore(database).TeamUsage(context.Background(), userID, "coding_plan", "7d")
	if err != nil {
		t.Fatalf("TeamUsage error: %v", err)
	}
	if !item.IsOrgAdmin {
		t.Fatal("org admin should receive team usage")
	}
	if item.OrgName == "" {
		t.Fatal("org name missing")
	}
	if len(item.Activity.Points) != 365 {
		t.Fatalf("activity points = %d, want 365", len(item.Activity.Points))
	}
	if len(item.Members) == 0 {
		t.Fatal("members missing")
	}
}
