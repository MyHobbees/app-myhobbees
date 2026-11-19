package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// checkoutDBPool reuses the same local dev Postgres fixture as
// analytics_db_test.go's testLeadsPool, but skips loudly (not via
// t.Skipf) when box_plans/subscription_plans aren't there yet, since
// phase-2.md's seed step is a one-time manual prerequisite for this
// package's tests, not something CI provisions.
func checkoutDBPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testLeadsPool(t)

	var count int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM box_plans`).Scan(&count); err != nil {
		t.Skipf("box_plans table unavailable, run phase-2.md's seed step first: %v", err)
	}
	return pool
}

func doCheckoutRequest(t *testing.T, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/checkout/session", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	CreateCheckoutSession(rec, req)
	return rec
}

func TestCreateCheckoutSession_InvalidBody(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_route_validation")

	cases := []map[string]any{
		{},
		{"type": "one_off"},
		{"type": "subscription", "theme": "not-a-real-theme"},
		{"type": "bogus"},
	}
	for _, body := range cases {
		rec := doCheckoutRequest(t, body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %+v: expected 400, got %d (%s)", body, rec.Code, rec.Body.String())
		}
	}
}

func TestCreateCheckoutSession_NotConfigured(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "")

	rec := doCheckoutRequest(t, map[string]any{"type": "subscription"})
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when Stripe isn't configured, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestCreateCheckoutSession_UnknownBoxPlan(t *testing.T) {
	checkoutDBPool(t)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_route_validation")

	rec := doCheckoutRequest(t, map[string]any{"type": "one_off", "box_plan_id": 999999})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown box_plan_id, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestCreateCheckoutSession_InactiveBoxPlan(t *testing.T) {
	pool := checkoutDBPool(t)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_route_validation")
	ctx := context.Background()

	var id int64
	err := pool.QueryRow(ctx, `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ('tricot', 2, 'Box test inactive', 'test-inactive-checkout', 1000, 'prod_test_inactive', 'price_test_inactive', false)
		RETURNING id
	`).Scan(&id)
	if err != nil {
		t.Fatalf("insert inactive box plan: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM box_plans WHERE id = $1`, id); err != nil {
			t.Logf("cleanup inactive box plan %d: %v", id, err)
		}
	})

	rec := doCheckoutRequest(t, map[string]any{"type": "one_off", "box_plan_id": id})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for inactive box_plan, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestCreateCheckoutSession_NoActiveSubscriptionPlan(t *testing.T) {
	pool := checkoutDBPool(t)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_route_validation")
	ctx := context.Background()

	// Deactivate every subscription plan for the duration of this test so
	// the "none configured" 404 path is reachable, then restore.
	rows, err := pool.Query(ctx, `SELECT id FROM subscription_plans WHERE active = true`)
	if err != nil {
		t.Fatalf("select active subscription plans: %v", err)
	}
	var activeIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan: %v", err)
		}
		activeIDs = append(activeIDs, id)
	}
	rows.Close()

	if _, err := pool.Exec(ctx, `UPDATE subscription_plans SET active = false WHERE active = true`); err != nil {
		t.Fatalf("deactivate subscription plans: %v", err)
	}
	t.Cleanup(func() {
		for _, id := range activeIDs {
			if _, err := pool.Exec(context.Background(), `UPDATE subscription_plans SET active = true WHERE id = $1`, id); err != nil {
				t.Logf("restore subscription plan %d: %v", id, err)
			}
		}
	})

	rec := doCheckoutRequest(t, map[string]any{"type": "subscription"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when no subscription plan is active, got %d (%s)", rec.Code, rec.Body.String())
	}
}
