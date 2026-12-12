package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// --- Fixtures ---

func seedSubscriptionPlan(t *testing.T, pool *pgxpool.Pool, kind string, active bool) (id int64, stripePriceID string) {
	t.Helper()
	stripePriceID = uniqueID("price_sub_" + kind)
	err := pool.QueryRow(context.Background(), `
		INSERT INTO subscription_plans (name, kind, frequency, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ($1, $2, 'monthly', 3000, $3, $4, $5)
		RETURNING id
	`, "Test "+kind, kind, uniqueID("prod_sub"), stripePriceID, active).Scan(&id)
	if err != nil {
		t.Fatalf("insert subscription plan (%s): %v", kind, err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE subscription_id IN (SELECT id FROM subscriptions WHERE subscription_plan_id = $1)`, id)
		pool.Exec(ctx, `DELETE FROM subscriptions WHERE subscription_plan_id = $1`, id)
		pool.Exec(ctx, `DELETE FROM subscription_plans WHERE id = $1`, id)
	})
	return id, stripePriceID
}

func seedPricedBoxPlan(t *testing.T, pool *pgxpool.Pool, theme string, level, priceCents int) (id int64, stripePriceID string) {
	t.Helper()
	id = insertTestBoxPlan(t, pool, theme, level)
	if err := pool.QueryRow(context.Background(),
		`UPDATE box_plans SET price_cents = $2 WHERE id = $1 RETURNING stripe_price_id`, id, priceCents,
	).Scan(&stripePriceID); err != nil {
		t.Fatalf("set box plan price: %v", err)
	}
	return id, stripePriceID
}

type fakeStripeAPI struct {
	mu          sync.Mutex
	sessions    []url.Values
	subID       string
	subCustomer string
	subPriceID  string
}

func newFakeStripeAPI(t *testing.T) *fakeStripeAPI {
	t.Helper()
	fake := &fakeStripeAPI{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/checkout/sessions":
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			fake.mu.Lock()
			fake.sessions = append(fake.sessions, r.PostForm)
			n := len(fake.sessions)
			fake.mu.Unlock()
			fmt.Fprintf(w, `{"id":"cs_fake_%d","url":"https://checkout.stripe.test/c/pay/cs_fake_%d"}`, n, n)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/subscriptions/"):
			fake.mu.Lock()
			defer fake.mu.Unlock()
			fmt.Fprintf(w, `{"id":%q,"customer":%q,"status":"active","items":{"data":[{"current_period_end":1900000000,"price":{"id":%q}}]}}`,
				fake.subID, fake.subCustomer, fake.subPriceID)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_fake_api")
	t.Setenv("STRIPE_API_BASE", srv.URL)
	t.Setenv("WWW_SHOP_BASE_URL", "https://shop.test")
	return fake
}

func (f *fakeStripeAPI) lastSession(t *testing.T) url.Values {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sessions) == 0 {
		t.Fatalf("no checkout session was sent to Stripe")
	}
	return f.sessions[len(f.sessions)-1]
}

func (f *fakeStripeAPI) sessionCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sessions)
}

func (f *fakeStripeAPI) setSubscription(id, customer, priceID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subID, f.subCustomer, f.subPriceID = id, customer, priceID
}

func hasShippingCollection(form url.Values) bool {
	for key := range form {
		if strings.HasPrefix(key, "shipping_address_collection") {
			return true
		}
	}
	return false
}

// --- Checkout ---

func TestCreateCheckoutSession_CartBuildsOnePaymentSession(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	idA, priceA := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)
	idB, priceB := seedPricedBoxPlan(t, pool, "tricot", 1, 3190)

	rec := doCheckoutRequest(t, map[string]any{
		"type": "cart",
		"items": []map[string]any{
			{"box_plan_id": idA, "quantity": 2},
			{"box_plan_id": idB, "quantity": 1},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !strings.HasPrefix(out["url"], "https://checkout.stripe.test/") {
		t.Fatalf("unexpected response %s", rec.Body.String())
	}

	form := fake.lastSession(t)
	if form.Get("mode") != "payment" {
		t.Fatalf("expected payment mode, got %q", form.Get("mode"))
	}
	if form.Get("line_items[0][price]") != priceA || form.Get("line_items[0][quantity]") != "2" {
		t.Fatalf("unexpected first line: %v", form)
	}
	if form.Get("line_items[1][price]") != priceB || form.Get("line_items[1][quantity]") != "1" {
		t.Fatalf("unexpected second line: %v", form)
	}
	want := fmt.Sprintf("%d:2:2990,%d:1:3190", idA, idB)
	if form.Get("metadata[cart]") != want {
		t.Fatalf("metadata[cart] = %q, want %q", form.Get("metadata[cart]"), want)
	}
	if !hasShippingCollection(form) {
		t.Fatalf("a box cart must collect a shipping address")
	}
	if form.Get("phone_number_collection[enabled]") != "true" {
		t.Fatalf("a shipped cart must collect a phone number: %v", form)
	}
	if form.Get("allow_promotion_codes") != "true" {
		t.Fatalf("allow_promotion_codes must be enabled: %v", form)
	}
	if form.Get("automatic_tax[enabled]") != "true" || form.Get("billing_address_collection") != "required" {
		t.Fatalf("Stripe Tax needs automatic_tax and a billing address: %v", form)
	}
}

func TestCreateCheckoutSession_LegacyOneOffIsOneLineCart(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	id, price := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)

	rec := doCheckoutRequest(t, map[string]any{"type": "one_off", "box_plan_id": id})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	form := fake.lastSession(t)
	if form.Get("mode") != "payment" || form.Get("line_items[0][price]") != price || form.Get("line_items[0][quantity]") != "1" {
		t.Fatalf("unexpected session: %v", form)
	}
	if form.Get("metadata[cart]") != fmt.Sprintf("%d:1:2990", id) {
		t.Fatalf("unexpected cart metadata: %q", form.Get("metadata[cart]"))
	}
	if form.Get("allow_promotion_codes") != "true" {
		t.Fatalf("allow_promotion_codes must be enabled: %v", form)
	}
}

func TestCreateCheckoutSession_CartValidation(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	id, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)

	tooMany := make([]map[string]any, 0, 11)
	for i := 0; i < 11; i++ {
		tooMany = append(tooMany, map[string]any{"box_plan_id": id + int64(i), "quantity": 1})
	}
	cases := map[string]map[string]any{
		"empty cart":      {"type": "cart", "items": []map[string]any{}},
		"no items":        {"type": "cart"},
		"quantity zero":   {"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": 0}}},
		"quantity 11":     {"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": 11}}},
		"negative":        {"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": -1}}},
		"eleven lines":    {"type": "cart", "items": tooMany},
		"duplicate lines": {"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": 1}, {"box_plan_id": id, "quantity": 2}}},
		"missing sub id":  {"type": "subscription"},
	}
	for name, body := range cases {
		if rec := doCheckoutRequest(t, body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d (%s)", name, rec.Code, rec.Body.String())
		}
	}
	if fake.sessionCount() != 0 {
		t.Fatalf("no Stripe session must be created for an invalid body")
	}

	maxCart := []map[string]any{{"box_plan_id": id, "quantity": 10}}
	if rec := doCheckoutRequest(t, map[string]any{"type": "cart", "items": maxCart}); rec.Code != http.StatusOK {
		t.Fatalf("quantity 10 must be accepted, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestCreateCheckoutSession_CartUnknownOrInactivePlanIs404(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	id, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)
	inactive, _ := seedPricedBoxPlan(t, pool, "tricot", 1, 2990)
	if _, err := pool.Exec(context.Background(), `UPDATE box_plans SET active = false WHERE id = $1`, inactive); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	for name, missing := range map[string]int64{"unknown": 999999, "inactive": inactive} {
		rec := doCheckoutRequest(t, map[string]any{"type": "cart", "items": []map[string]any{
			{"box_plan_id": id, "quantity": 1}, {"box_plan_id": missing, "quantity": 1},
		}})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: expected 404, got %d (%s)", name, rec.Code, rec.Body.String())
		}
	}
	if fake.sessionCount() != 0 {
		t.Fatalf("no Stripe session must be created for a missing plan")
	}
}

func TestCreateCheckoutSession_SubscriptionKinds(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)

	for kind, wantShipping := range map[string]bool{"box": true, "box_app": true, "app_only": false} {
		id, price := seedSubscriptionPlan(t, pool, kind, true)

		rec := doCheckoutRequest(t, map[string]any{"type": "subscription", "subscription_plan_id": id, "theme": "crochet"})
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d (%s)", kind, rec.Code, rec.Body.String())
		}
		form := fake.lastSession(t)
		if form.Get("mode") != "subscription" || form.Get("line_items[0][price]") != price {
			t.Fatalf("%s: unexpected session %v", kind, form)
		}
		if form.Get("metadata[subscription_plan_id]") != fmt.Sprint(id) {
			t.Fatalf("%s: missing plan metadata: %v", kind, form)
		}
		if form.Has("metadata[theme]") {
			t.Fatalf("%s: theme must be ignored: %v", kind, form)
		}
		if (form.Get("phone_number_collection[enabled]") == "true") != wantShipping {
			t.Fatalf("%s: phone collection must follow shipping collection (%v)", kind, wantShipping)
		}
		if hasShippingCollection(form) != wantShipping {
			t.Fatalf("%s: shipping collection = %v, want %v", kind, hasShippingCollection(form), wantShipping)
		}
	}
}

func TestCreateCheckoutSession_SubscriptionUnknownOrInactiveIs404(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	active, _ := seedSubscriptionPlan(t, pool, "box", true)
	inactive, _ := seedSubscriptionPlan(t, pool, "box_app", false)

	if rec := doCheckoutRequest(t, map[string]any{"type": "subscription", "subscription_plan_id": 999999}); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown: expected 404, got %d", rec.Code)
	}
	if rec := doCheckoutRequest(t, map[string]any{"type": "subscription", "subscription_plan_id": inactive}); rec.Code != http.StatusNotFound {
		t.Fatalf("inactive: expected 404 even though plan %d is active, got %d", active, rec.Code)
	}
	if fake.sessionCount() != 0 {
		t.Fatalf("no Stripe session must be created for a missing plan")
	}
}
