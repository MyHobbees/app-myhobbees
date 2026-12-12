package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
)

// --- Fake Stripe ---

type fakeStripeCall struct {
	Method string
	Path   string
	Form   url.Values
}

type fakeStripeServer struct {
	mu         sync.Mutex
	calls      []fakeStripeCall
	fail       bool
	failPrices bool
	seq        int
}

func newFakeStripe(t *testing.T) *fakeStripeServer {
	t.Helper()
	f := &fakeStripeServer{}
	srv := httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(srv.Close)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_fake")
	t.Setenv("STRIPE_API_BASE", srv.URL)
	return f
}

func (f *fakeStripeServer) handle(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeStripeCall{Method: r.Method, Path: r.URL.Path, Form: r.PostForm})
	w.Header().Set("Content-Type", "application/json")
	if f.fail || (f.failPrices && r.URL.Path == "/v1/prices") {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"Invalid API Key provided"}}`))
		return
	}
	f.seq++
	switch {
	case r.URL.Path == "/v1/products":
		fmt.Fprintf(w, `{"id":"prod_%d"}`, f.seq)
	case r.URL.Path == "/v1/prices":
		fmt.Fprintf(w, `{"id":"price_%d"}`, f.seq)
	default:
		fmt.Fprintf(w, `{"id":%q}`, path0(r.URL.Path))
	}
}

func path0(p string) string {
	return p[strings.LastIndex(p, "/")+1:]
}

func (f *fakeStripeServer) setFail(v bool) {
	f.mu.Lock()
	f.fail = v
	f.mu.Unlock()
}

func (f *fakeStripeServer) callsTo(method, path string) []fakeStripeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeStripeCall
	for _, c := range f.calls {
		if c.Method == method && c.Path == path {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeStripeServer) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// --- Helpers ---

type planStripeRow struct {
	productID string
	priceID   string
	cents     int
}

func stripeRow(t *testing.T, pool *pgxpool.Pool, table string, id int64) planStripeRow {
	t.Helper()
	var r planStripeRow
	err := pool.QueryRow(context.Background(),
		fmt.Sprintf(`SELECT stripe_product_id, stripe_price_id, price_cents FROM %s WHERE id = $1`, table), id).
		Scan(&r.productID, &r.priceID, &r.cents)
	if err != nil {
		t.Fatalf("select %s: %v", table, err)
	}
	return r
}

func countRows(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func decodeJSON[T any](t *testing.T, res *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return v
}

// --- Box plans ---

func TestBoxPlanStripeSync(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "crochet", "level": 1, "name": "Crochet debutant", "price_cents": 2990})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", res.StatusCode)
	}
	created := decodeJSON[boxPlanJSON](t, res)

	prices := fake.callsTo(http.MethodPost, "/v1/prices")
	if len(prices) != 1 || prices[0].Form.Get("unit_amount") != "2990" || prices[0].Form.Get("recurring[interval]") != "" || prices[0].Form.Get("currency") != "eur" {
		t.Fatalf("expected one one-time eur price of 2990, got %+v", prices)
	}
	if got := fake.callsTo(http.MethodPost, "/v1/products"); len(got) != 1 || got[0].Form.Get("name") != "Crochet debutant" {
		t.Fatalf("expected one product, got %+v", got)
	}
	row := stripeRow(t, pool, "box_plans", created.ID)
	if row.productID == "" || row.priceID == "" {
		t.Fatalf("stripe ids not stored: %+v", row)
	}
	firstPrice := row.priceID

	url := srv.URL + "/box-plans/" + strconv.FormatInt(created.ID, 10)
	res = doJSON(t, http.MethodPut, url, token, map[string]any{"theme": "crochet", "level": 1, "name": "Crochet debutant", "price_cents": 2990, "active": false})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update same price: expected 200, got %d", res.StatusCode)
	}
	if n := len(fake.callsTo(http.MethodPost, "/v1/prices")); n != 1 {
		t.Fatalf("unchanged price must not create a price, got %d total", n)
	}

	res = doJSON(t, http.MethodPut, url, token, map[string]any{"theme": "crochet", "level": 1, "name": "Crochet debutant", "price_cents": 3490, "active": true})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update price: expected 200, got %d", res.StatusCode)
	}
	prices = fake.callsTo(http.MethodPost, "/v1/prices")
	if len(prices) != 2 || prices[1].Form.Get("unit_amount") != "3490" || prices[1].Form.Get("recurring[interval]") != "" {
		t.Fatalf("expected a new one-time price of 3490, got %+v", prices)
	}
	if prices[1].Form.Get("product") != row.productID {
		t.Fatalf("new price must reuse the product %s, got %s", row.productID, prices[1].Form.Get("product"))
	}
	archived := fake.callsTo(http.MethodPost, "/v1/prices/"+firstPrice)
	if len(archived) != 1 || archived[0].Form.Get("active") != "false" {
		t.Fatalf("old price must be archived, got %+v", archived)
	}
	after := stripeRow(t, pool, "box_plans", created.ID)
	if after.priceID == firstPrice || after.priceID == "" || after.productID != row.productID || after.cents != 3490 {
		t.Fatalf("unexpected row after price change: %+v", after)
	}

	res = doJSON(t, http.MethodPut, url, token, map[string]any{"theme": "crochet", "level": 1, "name": "Renomme", "price_cents": 3490, "active": true})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("rename: expected 200, got %d", res.StatusCode)
	}
	if got := fake.callsTo(http.MethodPost, "/v1/products/"+row.productID); len(got) != 1 || got[0].Form.Get("name") != "Renomme" {
		t.Fatalf("expected product rename, got %+v", got)
	}
}

func TestBoxPlanCoutureAndPeintureCreateAndSyncToStripe(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	for _, theme := range []string{"couture", "peinture"} {
		res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": theme, "level": 1, "name": theme + " debutant", "price_cents": 2490})
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("%s: expected 201, got %d", theme, res.StatusCode)
		}
		created := decodeJSON[boxPlanJSON](t, res)
		if row := stripeRow(t, pool, "box_plans", created.ID); row.productID == "" || row.priceID == "" {
			t.Fatalf("%s: stripe ids not stored: %+v", theme, row)
		}
	}
	if n := len(fake.callsTo(http.MethodPost, "/v1/prices")); n != 2 {
		t.Fatalf("expected 2 prices, got %d", n)
	}
}

func TestBoxPlanStripeFailureSavesNothing(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	fake.setFail(true)
	res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "tricot", "level": 1, "name": "Tricot", "price_cents": 2490})
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("create with Stripe down: expected 502, got %d", res.StatusCode)
	}
	body := decodeJSON[map[string]string](t, res)
	if !strings.Contains(body["error"], "Invalid API Key provided") || !strings.Contains(body["error"], "Stripe") {
		t.Fatalf("error must surface the Stripe message, got %q", body["error"])
	}
	if n := countRows(t, pool, "box_plans"); n != 0 {
		t.Fatalf("failed create must not save a row, got %d", n)
	}

	fake.setFail(false)
	res = doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "tricot", "level": 1, "name": "Tricot", "price_cents": 2490})
	created := decodeJSON[boxPlanJSON](t, res)
	before := stripeRow(t, pool, "box_plans", created.ID)

	fake.setFail(true)
	url := srv.URL + "/box-plans/" + strconv.FormatInt(created.ID, 10)
	res = doJSON(t, http.MethodPut, url, token, map[string]any{"theme": "tricot", "level": 1, "name": "Autre", "price_cents": 9900, "active": true})
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("update with Stripe down: expected 502, got %d", res.StatusCode)
	}
	if got := stripeRow(t, pool, "box_plans", created.ID); got != before {
		t.Fatalf("failed update must not change the row: before %+v after %+v", before, got)
	}
	var name string
	if err := pool.QueryRow(context.Background(), `SELECT name FROM box_plans WHERE id = $1`, created.ID).Scan(&name); err != nil || name != "Tricot" {
		t.Fatalf("failed update must keep the name, got %q (%v)", name, err)
	}
}

func TestBoxPlanDuplicateDoesNotCallStripe(t *testing.T) {
	plansTestPool(t)
	fake := newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "macrame", "level": 1, "name": "A", "price_cents": 1000})
	calls := fake.callCount()
	res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "macrame", "level": 1, "name": "B", "price_cents": 1000})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", res.StatusCode)
	}
	if fake.callCount() != calls {
		t.Fatalf("a duplicate must not reach Stripe")
	}
}

func TestPlansStripeNotConfigured(t *testing.T) {
	pool := plansTestPool(t)
	srv := plansServer(t)
	t.Setenv("STRIPE_SECRET_KEY", "")
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "tricot", "level": 2, "name": "T", "price_cents": 1000})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", res.StatusCode)
	}
	if n := countRows(t, pool, "box_plans"); n != 0 {
		t.Fatalf("no row expected, got %d", n)
	}
}

// --- Subscription plan ---

func TestSubscriptionPlanStripeSync(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/subscription-plans", token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "monthly", "price_cents": 3490})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", res.StatusCode)
	}
	created := decodeJSON[subscriptionPlanJSON](t, res)
	prices := fake.callsTo(http.MethodPost, "/v1/prices")
	if len(prices) != 1 || prices[0].Form.Get("recurring[interval]") != "month" || prices[0].Form.Get("unit_amount") != "3490" {
		t.Fatalf("expected a monthly recurring price, got %+v", prices)
	}
	row := stripeRow(t, pool, "subscription_plans", created.ID)
	if row.productID == "" || row.priceID == "" {
		t.Fatalf("stripe ids not stored: %+v", row)
	}

	url := srv.URL + "/subscription-plans/" + strconv.FormatInt(created.ID, 10)
	res = doJSON(t, http.MethodPut, url, token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "monthly", "price_cents": 3990, "active": true})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update: expected 200, got %d", res.StatusCode)
	}
	prices = fake.callsTo(http.MethodPost, "/v1/prices")
	if len(prices) != 2 || prices[1].Form.Get("recurring[interval]") != "month" || prices[1].Form.Get("unit_amount") != "3990" {
		t.Fatalf("expected a new monthly price, got %+v", prices)
	}
	if got := fake.callsTo(http.MethodPost, "/v1/prices/"+row.priceID); len(got) != 1 || got[0].Form.Get("active") != "false" {
		t.Fatalf("old price must be archived, got %+v", got)
	}

	fake.setFail(true)
	res = doJSON(t, http.MethodPut, url, token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "monthly", "price_cents": 100, "active": true})
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", res.StatusCode)
	}
	if got := stripeRow(t, pool, "subscription_plans", created.ID); got.cents != 3990 {
		t.Fatalf("failed update must keep the price, got %+v", got)
	}
}

// --- Backfill ---

func TestSyncPlansToStripeBackfill(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	t.Setenv("JWT_SECRET", adminsTestJWTSecret)
	r := chi.NewRouter()
	r.Use(auth.Middleware)
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireSuperAdmin)
		r.Post("/stripe/sync-plans", SyncPlansToStripe)
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id, active) VALUES
		('crochet', 1, 'Vide', 'crochet-niveau-1', 2990, '', '', TRUE),
		('crochet', 2, 'Deja', 'crochet-niveau-2', 3990, 'prod_keep', 'price_keep', TRUE)`); err != nil {
		t.Fatalf("seed box plans: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO subscription_plans (name, frequency, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ('Abo', 'monthly', 3490, '', '', TRUE)`); err != nil {
		t.Fatalf("seed subscription plan: %v", err)
	}

	if res := doJSON(t, http.MethodPost, srv.URL+"/stripe/sync-plans", tokenFor(t, 1, "admin@myhobbees.fr", false), nil); res.StatusCode != http.StatusForbidden {
		t.Fatalf("non super-admin: expected 403, got %d", res.StatusCode)
	}
	if fake.callCount() != 0 {
		t.Fatal("a forbidden call must not reach Stripe")
	}

	super := tokenFor(t, 1, "super@myhobbees.fr", true)
	res := doJSON(t, http.MethodPost, srv.URL+"/stripe/sync-plans", super, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	report := decodeJSON[planSyncReport](t, res)
	if report.Synced != 2 || len(report.Failed) != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}

	prices := fake.callsTo(http.MethodPost, "/v1/prices")
	if len(prices) != 2 {
		t.Fatalf("expected 2 prices, got %+v", prices)
	}
	var recurring int
	for _, p := range prices {
		if p.Form.Get("recurring[interval]") == "month" {
			recurring++
		}
	}
	if recurring != 1 {
		t.Fatalf("exactly the subscription price must be recurring, got %d", recurring)
	}
	var product, price string
	if err := pool.QueryRow(ctx, `SELECT stripe_product_id, stripe_price_id FROM box_plans WHERE level = 2`).Scan(&product, &price); err != nil || product != "prod_keep" || price != "price_keep" {
		t.Fatalf("synced row must be untouched, got %q %q (%v)", product, price, err)
	}

	calls := fake.callCount()
	res = doJSON(t, http.MethodPost, srv.URL+"/stripe/sync-plans", super, nil)
	if report := decodeJSON[planSyncReport](t, res); report.Synced != 0 {
		t.Fatalf("second run must be a no-op, got %+v", report)
	}
	if fake.callCount() != calls {
		t.Fatal("second run must not call Stripe")
	}

	if _, err := pool.Exec(ctx, `UPDATE box_plans SET stripe_price_id = '' WHERE level = 2`); err != nil {
		t.Fatal(err)
	}
	fake.setFail(true)
	res = doJSON(t, http.MethodPost, srv.URL+"/stripe/sync-plans", super, nil)
	report = decodeJSON[planSyncReport](t, res)
	if report.Synced != 0 || len(report.Failed) != 1 || !strings.Contains(report.Failed[0].Error, "Invalid API Key") {
		t.Fatalf("expected one reported failure, got %+v", report)
	}
}

func TestBoxPlanPriceFailureArchivesOrphanProduct(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	fake.mu.Lock()
	fake.failPrices = true
	fake.mu.Unlock()
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/box-plans", token, map[string]any{"theme": "broderie", "level": 1, "name": "B", "price_cents": 1000})
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", res.StatusCode)
	}
	if n := countRows(t, pool, "box_plans"); n != 0 {
		t.Fatalf("no row expected, got %d", n)
	}
	var archived int
	for _, c := range fake.callsTo(http.MethodPost, "/v1/products/prod_1") {
		if c.Form.Get("active") == "false" {
			archived++
		}
	}
	if archived != 1 {
		t.Fatalf("orphan product must be archived once, got %d", archived)
	}
}

func TestSubscriptionPlanStripeFailureSavesNothing(t *testing.T) {
	pool := plansTestPool(t)
	fake := newFakeStripe(t)
	fake.setFail(true)
	srv := plansServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/subscription-plans", token, map[string]any{"name": "Abo", "kind": "box_app", "frequency": "monthly", "price_cents": 3490})
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", res.StatusCode)
	}
	if n := countRows(t, pool, "subscription_plans"); n != 0 {
		t.Fatalf("no row expected, got %d", n)
	}
}
