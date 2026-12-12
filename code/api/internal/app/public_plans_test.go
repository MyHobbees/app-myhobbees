package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
)

func publicPlansTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	t.Setenv("DB_HOST", "localhost")
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "5433"
	}
	t.Setenv("DB_PORT", port)
	t.Setenv("DB_NAME", "myhobbees_loc")
	t.Setenv("DB_USERNAME", "myhobbees")
	t.Setenv("DB_PASSWORD", "myhobbees")
	t.Setenv("DB_SSLMODE", "disable")

	ctx := context.Background()
	pool, err := db.Pool(ctx)
	if err != nil {
		t.Skipf("local dev postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("local dev postgres unreachable: %v", err)
	}
	clean := func() error {
		if _, err := pool.Exec(ctx, `DELETE FROM box_plans`); err != nil {
			return err
		}
		_, err := pool.Exec(ctx, `DELETE FROM subscription_plans`)
		return err
	}
	if err := clean(); err != nil {
		t.Skipf("plans tables unavailable or referenced: %v", err)
	}
	t.Cleanup(func() { _ = clean() })
	return pool
}

func TestPublicPlansExposeActivePlansOnly(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	pool := publicPlansTestPool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		INSERT INTO box_plans (theme, level, name, slug, description, price_cents, stripe_product_id, stripe_price_id, active) VALUES
		('crochet', 1, 'Crochet debutant', 'crochet-niveau-1', 'desc', 2990, 'prod_secret', 'price_secret', TRUE),
		('tricot', 2, 'Tricot inactif', 'tricot-niveau-2', NULL, 3190, 'prod_secret2', 'price_secret2', FALSE)`); err != nil {
		t.Fatalf("seed box plans: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO subscription_plans (name, kind, frequency, price_cents, stripe_product_id, stripe_price_id, active) VALUES
		('Box decouverte', 'box', 'monthly', 3000, 'prod_sub', 'price_sub', TRUE),
		('Box decouverte + app', 'box_app', 'monthly', 3500, 'prod_sub3', 'price_sub3', TRUE),
		('App seule', 'app_only', 'monthly', 1000, 'prod_sub4', 'price_sub4', TRUE),
		('Abonnement inactif', 'box_app', 'monthly', 4490, 'prod_sub2', 'price_sub2', FALSE)`); err != nil {
		t.Fatalf("seed subscription plans: %v", err)
	}

	srv := httptest.NewServer(New())
	defer srv.Close()

	get := func(path string) (int, []map[string]any) {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		defer res.Body.Close()
		var body []map[string]any
		if res.StatusCode == http.StatusOK {
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
		}
		return res.StatusCode, body
	}

	leaked := []string{"stripe_product_id", "stripe_price_id", "active", "created_at", "updated_at"}

	status, boxes := get("/v1/box-plans/public")
	if status != http.StatusOK || len(boxes) != 1 {
		t.Fatalf("box plans: status=%d plans=%v", status, boxes)
	}
	if boxes[0]["slug"] != "crochet-niveau-1" || boxes[0]["price_cents"] != float64(2990) {
		t.Fatalf("unexpected box plan: %v", boxes[0])
	}
	for _, key := range leaked {
		if _, ok := boxes[0][key]; ok {
			t.Fatalf("box plan leaks %q: %v", key, boxes[0])
		}
	}

	status, subs := get("/v1/subscription-plans/public")
	if status != http.StatusOK || len(subs) != 3 {
		t.Fatalf("subscription plans: status=%d plans=%v", status, subs)
	}
	for i, kind := range []string{"box", "box_app", "app_only"} {
		if subs[i]["kind"] != kind {
			t.Fatalf("plan %d: expected kind %s, got %v", i, kind, subs[i])
		}
	}
	for _, key := range leaked {
		if _, ok := subs[0][key]; ok {
			t.Fatalf("subscription plan leaks %q: %v", key, subs[0])
		}
	}

	if _, err := pool.Exec(ctx, `UPDATE box_plans SET active = FALSE`); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	status, boxes = get("/v1/box-plans/public")
	if status != http.StatusOK || boxes == nil || len(boxes) != 0 {
		t.Fatalf("no active plans must return an empty list, got status=%d plans=%v", status, boxes)
	}

	for _, path := range []string{"/v1/box-plans", "/v1/subscription-plans"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s must stay protected, got %d", path, res.StatusCode)
		}
	}
}
