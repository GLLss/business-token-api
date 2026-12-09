package identity

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func gatewayTestDatabase(t *testing.T) *sql.DB {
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

// TestAuthenticateGatewayKeySubscriptions exercises the org-key auth path:
// standard keys need no subscription, coding_plan keys require an active
// synced subscription record with plan-model restrictions.
func TestAuthenticateGatewayKeySubscriptions(t *testing.T) {
	database := gatewayTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	store := NewStore(database)

	var orgID, userID int64
	if err := database.QueryRowContext(ctx, `
		SELECT o.id,m.user_id FROM organizations o
		JOIN org_users m ON m.org_id=o.id AND m.role='admin'
		WHERE o.status='active' ORDER BY o.id LIMIT 1`).
		Scan(&orgID, &userID); err != nil {
		t.Skip("needs an active organization with an admin member")
	}

	const suffix = "gateway-auth-sub-test"
	standardKey := "sk-test-standard-" + suffix
	planKey := "sk-test-plan-" + suffix
	defer database.ExecContext(ctx, `DELETE FROM api_keys WHERE key_prefix IN ($1,$2)`,
		standardKey[:10], planKey[:10])
	defer database.ExecContext(ctx, `DELETE FROM org_coding_plan_subscriptions WHERE org_id=$1 AND external_id=$2`, orgID, suffix)

	seed := func(keyType, plaintext string) int64 {
		t.Helper()
		var id int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO api_keys(user_id,org_id,name,key_hash,key_prefix,key_type,allowed_models,created_by)
			VALUES($1,$2,'auth-integration-test',$3,$4,$5,ARRAY['test-model'],$1)
			RETURNING id`, userID, orgID, hashToken(plaintext), plaintext[:10], keyType).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	standardID := seed("standard", standardKey)
	planID := seed("coding_plan", planKey)
	_ = standardID
	_ = planID

	// 1. Standard org key authenticates without any subscription.
	gateway, err := store.AuthenticateGatewayKey(ctx, standardKey, "127.0.0.1:5000")
	if err != nil {
		t.Fatalf("standard org key auth failed: %v", err)
	}
	if gateway.Organization == nil || gateway.Organization.ID != orgID {
		t.Fatalf("organization not loaded: %+v", gateway.Organization)
	}
	if gateway.Subscription != nil {
		t.Fatalf("standard key must not resolve a subscription: %+v", gateway.Subscription)
	}
	if gateway.Limits.OwnerTPS <= 0 || gateway.Limits.OwnerTPM <= 0 {
		t.Fatalf("owner limits not applied: %+v", gateway.Limits)
	}

	// 2. Coding-plan key without an active subscription must be rejected.
	if _, err := store.AuthenticateGatewayKey(ctx, planKey, "127.0.0.1:5000"); err == nil {
		t.Fatal("coding_plan key must fail without subscription")
	} else {
		policy, ok := err.(*PolicyError)
		if !ok || policy.Code != "SUBSCRIPTION_REQUIRED" {
			t.Fatalf("expected SUBSCRIPTION_REQUIRED, got %v", err)
		}
	}

	// 3. Sync a coding-plan subscription, the key resolves it with plan limits.
	if _, err := database.ExecContext(ctx, `
		INSERT INTO org_coding_plan_subscriptions(org_id,external_id,tier,seat_count,status)
		VALUES($1,$2,'advanced',5,'active')
		ON CONFLICT (org_id,external_id) DO UPDATE SET status='active',updated_at=now()`, orgID, suffix); err != nil {
		t.Fatal(err)
	}
	gateway, err = store.AuthenticateGatewayKey(ctx, planKey, "127.0.0.1:5000")
	if err != nil {
		t.Fatalf("coding_plan key auth failed: %v", err)
	}
	if gateway.Subscription == nil || gateway.Subscription.Type != "coding_plan" || gateway.Subscription.ExternalID != suffix {
		t.Fatalf("subscription not resolved: %+v", gateway.Subscription)
	}
	if gateway.Subscription.Tier != "advanced" {
		t.Fatalf("subscription tier = %s, want advanced", gateway.Subscription.Tier)
	}
}
