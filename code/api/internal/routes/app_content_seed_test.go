package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type seedAppFixture struct {
	pool      *pgxpool.Pool
	userID    int
	email     string
	boxID     int
	realTutID int
}

func newSeedAppFixture(t *testing.T) *seedAppFixture {
	t.Helper()
	pool := testLeadsPool(t)
	ctx := context.Background()
	f := &seedAppFixture{pool: pool}
	stamp := time.Now().UnixNano()

	var created bool
	err := pool.QueryRow(ctx, `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id)
		VALUES ('couture', 1, 'Box couture niveau 1', 'seed-test-couture-1', 3500, 'prod_seedtest', 'price_seedtest')
		ON CONFLICT (theme, level) DO UPDATE SET theme = box_plans.theme
		RETURNING id, (xmax = 0)`).Scan(&f.boxID, &created)
	if err != nil {
		t.Fatalf("insert box plan: %v", err)
	}

	var customerID int
	f.email = fmt.Sprintf("buyer-%d@myhobbees.fr", stamp)
	if err := pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		f.email, fmt.Sprintf("cus_seedtest_%d", stamp)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'Buyer', $3, 'active', NOW()) RETURNING id`,
		customerID, f.email, fmt.Sprintf("buyer%d", stamp)).Scan(&f.userID); err != nil {
		t.Fatalf("insert app user: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_payment_intent_id)
		VALUES ($1, $2, 'one_off', $3)`, f.boxID, customerID, fmt.Sprintf("pi_seedtest_%d", stamp)); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tutorials (box_plan_id, position, title, slug, status)
		VALUES ($1, (SELECT COALESCE(MAX(position), 0) + 1 FROM tutorials WHERE box_plan_id = $1), 'Real tutorial', $2, 'published')
		RETURNING id`, f.boxID, fmt.Sprintf("real-%d", stamp)).Scan(&f.realTutID); err != nil {
		t.Fatalf("insert real tutorial: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO tutorials (box_plan_id, position, title, slug, status)
		VALUES ($1, (SELECT COALESCE(MAX(position), 0) + 1 FROM tutorials WHERE box_plan_id = $1), 'Lookalike', $2, 'published')`,
		f.boxID, fmt.Sprintf("seed-lookalike-%d", stamp)); err != nil {
		t.Fatalf("insert lookalike tutorial: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO activity_days (app_user_id, day) VALUES ($1, (NOW() AT TIME ZONE 'Europe/Paris')::date - 1)`, f.userID); err != nil {
		t.Fatalf("insert real activity day: %v", err)
	}
	var inactiveCreated bool
	if err := pool.QueryRow(ctx, `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ('peinture', 3, 'Retired box', 'seed-test-retired', 100, 'prod_r', 'price_r', FALSE)
		ON CONFLICT (theme, level) DO NOTHING RETURNING TRUE`).Scan(&inactiveCreated); err != nil {
		inactiveCreated = false
	}

	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM tutorials WHERE slug LIKE 'seed-lookalike-%'`)
		if inactiveCreated {
			_, _ = pool.Exec(bg, `DELETE FROM tutorials WHERE box_plan_id IN (SELECT id FROM box_plans WHERE slug = 'seed-test-retired')`)
			_, _ = pool.Exec(bg, `DELETE FROM box_plans WHERE slug = 'seed-test-retired'`)
		}
		_, _ = pool.Exec(bg, `DELETE FROM tutorials WHERE id = $1`, f.realTutID)
		_, _ = pool.Exec(bg, `DELETE FROM notifications WHERE app_user_id = $1`, f.userID)
		_, _ = pool.Exec(bg, `DELETE FROM box_ratings WHERE app_user_id = $1`, f.userID)
		_, _ = pool.Exec(bg, `DELETE FROM activity_days WHERE app_user_id = $1`, f.userID)
		_, _ = pool.Exec(bg, `DELETE FROM app_users WHERE id = $1`, f.userID)
		_, _ = pool.Exec(bg, `DELETE FROM orders WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(bg, `DELETE FROM customers WHERE id = $1`, customerID)
		if created {
			_, _ = pool.Exec(bg, `DELETE FROM box_plans WHERE id = $1`, f.boxID)
		}
	})
	return f
}

func callSeedAppContent(method, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/v1/app-content/seed"+query, nil)
	rec := httptest.NewRecorder()
	if method == http.MethodDelete {
		CleanupSeedAppContent(rec, req)
	} else {
		SeedAppContent(rec, req)
	}
	return rec
}

func (f *seedAppFixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func TestSeedAppContent_WrongEnvironment_Returns403(t *testing.T) {
	f := newSeedAppFixture(t)
	t.Setenv("APP_ENV", "prd")
	before := f.count(t, `SELECT COUNT(*) FROM tutorials WHERE slug LIKE 'seed-demo--%'`)

	if rec := callSeedAppContent(http.MethodPost, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("seed: expected 403, got %d", rec.Code)
	}
	if rec := callSeedAppContent(http.MethodDelete, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("cleanup: expected 403, got %d", rec.Code)
	}
	if got := f.count(t, `SELECT COUNT(*) FROM tutorials WHERE slug LIKE 'seed-demo--%'`); got != before {
		t.Fatalf("nothing may be written off stg, before=%d after=%d", before, got)
	}
}

func TestSeedAppContent_InputValidation(t *testing.T) {
	f := newSeedAppFixture(t)
	t.Setenv("APP_ENV", "stg")

	if rec := callSeedAppContent(http.MethodPost, "?email=nobody-here@myhobbees.fr"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown email: expected 404, got %d", rec.Code)
	}
	if rec := callSeedAppContent(http.MethodPost, "?videoKey=../etc/passwd"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad videoKey: expected 400, got %d", rec.Code)
	}
	if got := f.count(t, `SELECT COUNT(*) FROM tutorials WHERE slug LIKE 'seed-demo--%'`); got != 0 {
		t.Fatalf("rejected requests must not seed, got %d tutorials", got)
	}
}

func TestSeedAppContent_SeedsVisibleContentIdempotentlyAndCleansOnlyItself(t *testing.T) {
	f := newSeedAppFixture(t)
	t.Setenv("APP_ENV", "stg")
	t.Cleanup(func() { callSeedAppContent(http.MethodDelete, "") })

	rec := callSeedAppContent(http.MethodPost, "?email="+f.email+"&videoKey=custom/key.mp4")
	if rec.Code != http.StatusOK {
		t.Fatalf("seed: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var res seedContentResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if res.User == nil || !res.User.HasAccess || res.User.Box != "Box couture niveau 1" {
		t.Fatalf("expected user on couture 1 with access, got %+v", res.User)
	}
	if res.Progress != 2 || res.Notification != 1 || res.Rating != 1 {
		t.Fatalf("unexpected user seed counts: %+v", res)
	}

	counts := func() [5]int {
		return [5]int{
			f.count(t, `SELECT COUNT(*) FROM tutorials WHERE slug LIKE 'seed-demo--%'`),
			f.count(t, `SELECT COUNT(*) FROM tutorial_steps s JOIN tutorials t ON t.id = s.tutorial_id WHERE t.slug LIKE 'seed-demo--%'`),
			f.count(t, `SELECT COUNT(*) FROM forum_topics t JOIN app_users u ON u.id = t.author_id WHERE u.email LIKE 'seed-%@example.test'`),
			f.count(t, `SELECT COUNT(*) FROM forum_comments c JOIN app_users u ON u.id = c.author_id WHERE u.email LIKE 'seed-%@example.test'`),
			f.count(t, `SELECT COUNT(*) FROM video_assets WHERE s3_key_source LIKE 'seed/%' AND status = 'ready'`),
		}
	}
	first := counts()

	if first[0] < 3 || first[1] < 12 || first[2] != 4 || first[3] != 4 || first[4] != 1 {
		t.Fatalf("unexpected seeded content: %v", first)
	}
	if got := f.count(t, `
		SELECT COUNT(*) FROM tutorials WHERE box_plan_id = $1 AND slug LIKE 'seed-demo--%' AND status = 'published' AND video_asset_id IS NOT NULL`, f.boxID); got != 3 {
		t.Fatalf("expected 3 published couture 1 tutorials with a video, got %d", got)
	}
	if got := f.count(t, `
		SELECT COUNT(*) FROM tutorial_materials m JOIN tutorials t ON t.id = m.tutorial_id WHERE t.box_plan_id = $1 AND t.slug LIKE 'seed-demo--%'`, f.boxID); got == 0 {
		t.Fatal("expected seeded materials")
	}

	if got := f.count(t, `SELECT COUNT(*) FROM tutorials t JOIN box_plans bp ON bp.id = t.box_plan_id WHERE NOT bp.active AND t.slug LIKE 'seed-demo--%'`); got != 0 {
		t.Fatalf("inactive box plans must not be seeded, got %d tutorials", got)
	}

	cat, err := loadCatalogue(context.Background(), f.pool, f.userID)
	if err != nil {
		t.Fatalf("loadCatalogue: %v", err)
	}
	status := map[string]int{}
	for _, tut := range cat.Tutorials {
		status[tut.Status]++
	}
	if status[statusCompleted] != 1 || status[statusInProgress] != 1 {
		t.Fatalf("expected 1 completed and 1 in-progress tutorial for the user, got %v", status)
	}
	var points, streakDays int
	_ = f.pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(amount), 0) FROM xp_events WHERE app_user_id = $1`, f.userID).Scan(&points)
	_ = f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM activity_days WHERE app_user_id = $1`, f.userID).Scan(&streakDays)
	if points != 50 || streakDays != 5 {
		t.Fatalf("expected 50 xp and 5 activity days, got %d xp / %d days", points, streakDays)
	}

	if rec := callSeedAppContent(http.MethodPost, "?email="+f.email); rec.Code != http.StatusOK {
		t.Fatalf("second seed: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if second := counts(); second != first {
		t.Fatalf("seed must be idempotent, first=%v second=%v", first, second)
	}
	if got := f.count(t, `SELECT COUNT(*) FROM video_assets WHERE s3_key_mp4 = 'custom/key.mp4'`); got != 1 {
		t.Fatal("a reseed without videoKey must keep the custom video key")
	}
	if got := f.count(t, `SELECT COUNT(*) FROM notifications WHERE app_user_id = $1`, f.userID); got != 1 {
		t.Fatalf("expected a single seeded notification after reseed, got %d", got)
	}

	if rec := callSeedAppContent(http.MethodDelete, ""); rec.Code != http.StatusOK {
		t.Fatalf("cleanup: expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if after := counts(); after != [5]int{} {
		t.Fatalf("cleanup must remove all seeded content, left %v", after)
	}
	for name, sql := range map[string]string{
		"notifications": `SELECT COUNT(*) FROM notifications WHERE app_user_id = $1`,
		"xp":            `SELECT COUNT(*) FROM xp_events WHERE app_user_id = $1`,
		"progress":      `SELECT COUNT(*) FROM tutorial_progress WHERE app_user_id = $1`,
		"ratings":       `SELECT COUNT(*) FROM box_ratings WHERE app_user_id = $1`,
	} {
		if got := f.count(t, sql, f.userID); got != 0 {
			t.Fatalf("cleanup left %d %s rows for the user", got, name)
		}
	}
	if got := f.count(t, `SELECT COUNT(*) FROM activity_days WHERE app_user_id = $1`, f.userID); got != 1 {
		t.Fatalf("cleanup must keep the user's real activity day, got %d days", got)
	}
	if got := f.count(t, `SELECT COUNT(*) FROM tutorials WHERE slug LIKE 'seed-lookalike-%'`); got != 1 {
		t.Fatal("cleanup must not delete a real tutorial whose slug merely starts with seed-")
	}
	if got := f.count(t, `SELECT COUNT(*) FROM tutorials WHERE id = $1`, f.realTutID); got != 1 {
		t.Fatal("cleanup must not touch non-seed tutorials")
	}
	if got := f.count(t, `SELECT COUNT(*) FROM app_users WHERE id = $1`, f.userID); got != 1 {
		t.Fatal("cleanup must not delete the real app user")
	}
}
