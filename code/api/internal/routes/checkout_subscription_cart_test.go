package routes

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// --- Checkout session ---

func TestCreateCheckoutSession_CartWithSubscriptionUsesSubscriptionMode(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	couture, couturePrice := seedPricedBoxPlan(t, pool, "couture", 1, 2490)
	peinture, peinturePrice := seedPricedBoxPlan(t, pool, "peinture", 2, 2790)
	planID, subPrice := seedSubscriptionPlan(t, pool, "box_app", true)

	rec := doCheckoutRequest(t, map[string]any{
		"type": "cart",
		"items": []map[string]any{
			{"box_plan_id": couture, "quantity": 2},
			{"box_plan_id": peinture, "quantity": 1},
		},
		"subscription_plan_id": planID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	form := fake.lastSession(t)
	if form.Get("mode") != "subscription" {
		t.Fatalf("expected subscription mode, got %q", form.Get("mode"))
	}
	if form.Get("line_items[0][price]") != subPrice || form.Get("line_items[0][quantity]") != "1" {
		t.Fatalf("recurring price must be line 0: %v", form)
	}
	if form.Get("line_items[1][price]") != couturePrice || form.Get("line_items[1][quantity]") != "2" {
		t.Fatalf("unexpected couture line: %v", form)
	}
	if form.Get("line_items[2][price]") != peinturePrice || form.Get("line_items[2][quantity]") != "1" {
		t.Fatalf("unexpected peinture line: %v", form)
	}
	if want := fmt.Sprintf("%d:2:2490,%d:1:2790", couture, peinture); form.Get("metadata[cart]") != want {
		t.Fatalf("metadata[cart] = %q, want %q", form.Get("metadata[cart]"), want)
	}
	if form.Get("metadata[subscription_plan_id]") != fmt.Sprint(planID) {
		t.Fatalf("missing plan metadata: %v", form)
	}
	if form.Get("allow_promotion_codes") != "true" {
		t.Fatalf("allow_promotion_codes must be enabled: %v", form)
	}
	if form.Has("customer_creation") {
		t.Fatalf("customer_creation is not allowed in subscription mode")
	}
	if !hasShippingCollection(form) {
		t.Fatalf("boxes in the cart must collect a shipping address")
	}
}

func TestCreateCheckoutSession_AppOnlyAloneHasNoShippingButWithBoxHasOne(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	box, _ := seedPricedBoxPlan(t, pool, "couture", 1, 2490)
	planID, _ := seedSubscriptionPlan(t, pool, "app_only", true)

	rec := doCheckoutRequest(t, map[string]any{"type": "cart", "items": []map[string]any{}, "subscription_plan_id": planID})
	if rec.Code != http.StatusOK {
		t.Fatalf("empty items with a subscription must be accepted, got %d (%s)", rec.Code, rec.Body.String())
	}
	form := fake.lastSession(t)
	if form.Get("mode") != "subscription" || hasShippingCollection(form) || form.Has("metadata[cart]") {
		t.Fatalf("app_only alone: unexpected session %v", form)
	}

	rec = doCheckoutRequest(t, map[string]any{
		"type":                 "cart",
		"items":                []map[string]any{{"box_plan_id": box, "quantity": 1}},
		"subscription_plan_id": planID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if form := fake.lastSession(t); !hasShippingCollection(form) {
		t.Fatalf("app_only with a box must collect a shipping address: %v", form)
	}
}

func TestCreateCheckoutSession_CartWithSubscriptionValidation(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	id, _ := seedPricedBoxPlan(t, pool, "couture", 1, 2490)
	inactive, _ := seedSubscriptionPlan(t, pool, "box", false)

	cases := map[string]struct {
		body map[string]any
		code int
	}{
		"empty items without subscription": {map[string]any{"type": "cart", "items": []map[string]any{}}, http.StatusBadRequest},
		"quantity 11 with subscription": {map[string]any{
			"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": 11}}, "subscription_plan_id": inactive,
		}, http.StatusBadRequest},
		"inactive subscription": {map[string]any{
			"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": 1}}, "subscription_plan_id": inactive,
		}, http.StatusNotFound},
		"unknown subscription": {map[string]any{"type": "cart", "subscription_plan_id": 999999}, http.StatusNotFound},
	}
	for name, c := range cases {
		if rec := doCheckoutRequest(t, c.body); rec.Code != c.code {
			t.Fatalf("%s: expected %d, got %d (%s)", name, c.code, rec.Code, rec.Body.String())
		}
	}
	if fake.sessionCount() != 0 {
		t.Fatalf("no Stripe session must be created for an invalid cart")
	}
}

func TestCreateCheckoutSession_LegacySubscriptionIgnoresStrayItems(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	box, _ := seedPricedBoxPlan(t, pool, "couture", 1, 2490)
	planID, _ := seedSubscriptionPlan(t, pool, "app_only", true)

	rec := doCheckoutRequest(t, map[string]any{
		"type":                 "subscription",
		"subscription_plan_id": planID,
		"items":                []map[string]any{{"box_plan_id": box, "quantity": 1}, {"box_plan_id": box, "quantity": 99}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	form := fake.lastSession(t)
	if form.Has("metadata[cart]") || form.Has("line_items[1][price]") || hasShippingCollection(form) {
		t.Fatalf("stray items must be ignored: %v", form)
	}
}

func TestCreateCheckoutSession_SendsBrandingAndFrench(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := newFakeStripeAPI(t)
	id, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)

	rec := doCheckoutRequest(t, map[string]any{"type": "cart", "items": []map[string]any{{"box_plan_id": id, "quantity": 1}}})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	form := fake.lastSession(t)
	checks := map[string]string{
		"locale":                                 "fr",
		"branding_settings[display_name]":        "MyHobbees",
		"branding_settings[button_color]":        "#4e6e58",
		"branding_settings[logo][url]":           "https://shop.test/logo-checkout.png",
		"branding_settings[icon][url]":           "https://shop.test/logo-checkout.png",
		"branding_settings[border_style]":        "rounded",
		"custom_text[submit][message]":           checkoutSubmitMessage,
		"custom_text[shipping_address][message]": checkoutShippingMessage,
	}
	for key, want := range checks {
		if form.Get(key) != want {
			t.Fatalf("%s = %q, want %q", key, form.Get(key), want)
		}
	}
}

// --- Webhooks ---

type cartSubscriptionScenario struct {
	pool             *pgxpool.Pool
	kind             string
	planID           int64
	stripeCustomerID string
	stripeSubID      string
	invoiceID        string
	sessionID        string
	couture          int64
	peinture         int64
}

func newCartSubscriptionScenario(t *testing.T, kind string) *cartSubscriptionScenario {
	t.Helper()
	pool := checkoutDBPool(t)
	sc := &cartSubscriptionScenario{
		pool:             pool,
		kind:             kind,
		stripeCustomerID: uniqueID("cus_cartsub"),
		stripeSubID:      uniqueID("sub_cartsub"),
		invoiceID:        uniqueID("in_cartsub"),
		sessionID:        uniqueID("cs_cartsub"),
	}
	var priceID string
	sc.planID, priceID = seedSubscriptionPlan(t, pool, kind, true)
	sc.couture, _ = seedPricedBoxPlan(t, pool, "couture", 1, 2490)
	sc.peinture, _ = seedPricedBoxPlan(t, pool, "peinture", 2, 2790)

	fake := newFakeStripeAPI(t)
	fake.setSubscription(sc.stripeSubID, sc.stripeCustomerID, priceID)

	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE stripe_invoice_id = $1 OR stripe_checkout_session_id = $2`, sc.invoiceID, sc.sessionID)
		pool.Exec(ctx, `DELETE FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, sc.stripeCustomerID)
	})
	return sc
}

func (sc *cartSubscriptionScenario) checkoutEvent(eventID string, withBoxes bool, amountTotal int) map[string]any {
	metadata := map[string]any{"subscription_plan_id": fmt.Sprint(sc.planID)}
	if withBoxes {
		metadata["cart"] = fmt.Sprintf("%d:2:2490,%d:1:2790", sc.couture, sc.peinture)
	}
	return eventEnvelope(eventID, "checkout.session.completed", map[string]any{
		"id":             sc.sessionID,
		"mode":           "subscription",
		"customer":       sc.stripeCustomerID,
		"subscription":   sc.stripeSubID,
		"invoice":        sc.invoiceID,
		"payment_status": "paid",
		"amount_total":   amountTotal,
		"currency":       "eur",
		"customer_details": map[string]any{
			"email": uniqueID("cartsub") + "@test.invalid",
		},
		"shipping_details": map[string]any{
			"name": "Camille Dupont",
			"address": map[string]any{
				"line1": "1 rue des Fils", "postal_code": "75001", "city": "Paris", "country": "FR",
			},
		},
		"metadata": metadata,
	})
}

func (sc *cartSubscriptionScenario) invoicePaidEvent(eventID string, amountPaid int) map[string]any {
	return eventEnvelope(eventID, "invoice.paid", map[string]any{
		"id":             sc.invoiceID,
		"amount_paid":    amountPaid,
		"currency":       "eur",
		"billing_reason": "subscription_create",
		"parent": map[string]any{
			"subscription_details": map[string]any{"subscription": sc.stripeSubID},
		},
	})
}

func (sc *cartSubscriptionScenario) post(t *testing.T, body map[string]any) {
	t.Helper()
	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func (sc *cartSubscriptionScenario) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := sc.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func (sc *cartSubscriptionScenario) assertState(t *testing.T, wantSubOrder, wantBoxOrder bool, wantSubAmount, wantBoxAmount int) {
	t.Helper()
	if n := sc.count(t, `SELECT COUNT(*) FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID); n != 1 {
		t.Fatalf("expected 1 subscription row, got %d", n)
	}

	wantSub := 0
	if wantSubOrder {
		wantSub = 1
	}
	if n := sc.count(t, `SELECT COUNT(*) FROM orders WHERE stripe_invoice_id = $1 AND order_type = 'subscription'`, sc.invoiceID); n != wantSub {
		t.Fatalf("expected %d subscription orders, got %d", wantSub, n)
	}
	if wantSubOrder {
		if n := sc.count(t, `SELECT COUNT(*) FROM orders WHERE stripe_invoice_id = $1 AND amount_cents = $2`, sc.invoiceID, wantSubAmount); n != 1 {
			t.Fatalf("subscription order amount must be %d", wantSubAmount)
		}
		if n := sc.count(t, `SELECT COUNT(*) FROM order_items oi JOIN orders o ON o.id = oi.order_id WHERE o.stripe_invoice_id = $1`, sc.invoiceID); n != 0 {
			t.Fatalf("the subscription order must not carry order_items")
		}
	}

	wantBox := 0
	if wantBoxOrder {
		wantBox = 1
	}
	if n := sc.count(t, `SELECT COUNT(*) FROM orders WHERE stripe_checkout_session_id = $1 AND order_type = 'one_off' AND subscription_id IS NULL`, sc.sessionID); n != wantBox {
		t.Fatalf("expected %d box orders, got %d", wantBox, n)
	}
	if !wantBoxOrder {
		return
	}
	if n := sc.count(t, `SELECT COUNT(*) FROM orders WHERE stripe_checkout_session_id = $1 AND amount_cents = $2 AND shipping_city = 'Paris'`, sc.sessionID, wantBoxAmount); n != 1 {
		t.Fatalf("box order amount must be %d with the shipping address", wantBoxAmount)
	}
	if n := sc.count(t, `
		SELECT COUNT(*) FROM order_items oi JOIN orders o ON o.id = oi.order_id
		WHERE o.stripe_checkout_session_id = $1
		AND ((oi.box_plan_id = $2 AND oi.quantity = 2 AND oi.unit_price_cents = 2490)
		  OR (oi.box_plan_id = $3 AND oi.quantity = 1 AND oi.unit_price_cents = 2790))
	`, sc.sessionID, sc.couture, sc.peinture); n != 2 {
		t.Fatalf("expected the 2 box order items, got %d", n)
	}
	if n := sc.count(t, `SELECT COUNT(*) FROM order_items oi JOIN orders o ON o.id = oi.order_id WHERE o.stripe_checkout_session_id = $1`, sc.sessionID); n != 2 {
		t.Fatalf("expected exactly 2 order items, got %d", n)
	}
}

const cartSubscriptionTotal = 3000 + 2*2490 + 2790

func TestStripeWebhook_CartWithSubscription_BoxAppCreatesSubscriptionAndSeparateBoxOrder(t *testing.T) {
	sc := newCartSubscriptionScenario(t, "box_app")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), cartSubscriptionTotal))
	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), true, cartSubscriptionTotal))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv_again"), cartSubscriptionTotal))

	sc.assertState(t, true, true, 3000, 2*2490+2790)
}

func TestStripeWebhook_CartWithSubscription_CheckoutBeforeInvoiceAndReplays(t *testing.T) {
	sc := newCartSubscriptionScenario(t, "box_app")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)
	checkout := sc.checkoutEvent(uniqueID("evt_cs"), true, cartSubscriptionTotal)
	invoice := sc.invoicePaidEvent(uniqueID("evt_inv"), cartSubscriptionTotal)

	sc.post(t, checkout)
	sc.post(t, invoice)
	sc.post(t, checkout)
	sc.post(t, invoice)
	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs_redelivered"), true, cartSubscriptionTotal))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv_redelivered"), cartSubscriptionTotal))

	sc.assertState(t, true, true, 3000, 2*2490+2790)
}

func TestStripeWebhook_CartWithSubscription_AppOnlyWithBoxCreatesOnlyBoxOrder(t *testing.T) {
	sc := newCartSubscriptionScenario(t, "app_only")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), true, cartSubscriptionTotal))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), cartSubscriptionTotal))

	sc.assertState(t, false, true, 0, 2*2490+2790)
}

func TestStripeWebhook_CartWithSubscription_AppOnlyAloneCreatesNoOrder(t *testing.T) {
	sc := newCartSubscriptionScenario(t, "app_only")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), 3000))
	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), false, 3000))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv2"), 3000))

	sc.assertState(t, false, false, 0, 0)
	if n := sc.count(t, `SELECT COUNT(*) FROM orders WHERE stripe_checkout_session_id = $1`, sc.sessionID); n != 0 {
		t.Fatalf("app_only alone must not create any order, got %d", n)
	}
}

func TestStripeWebhook_CartWithSubscription_AsyncPaymentCreatesBoxOrder(t *testing.T) {
	sc := newCartSubscriptionScenario(t, "box_app")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	unpaid := sc.checkoutEvent(uniqueID("evt_cs"), true, cartSubscriptionTotal)
	unpaid["data"].(map[string]any)["object"].(map[string]any)["payment_status"] = "unpaid"
	sc.post(t, unpaid)
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), cartSubscriptionTotal))
	async := sc.checkoutEvent(uniqueID("evt_async"), true, cartSubscriptionTotal)
	async["type"] = "checkout.session.async_payment_succeeded"
	sc.post(t, async)

	if n := sc.count(t, `SELECT COUNT(*) FROM order_items oi JOIN orders o ON o.id = oi.order_id WHERE o.stripe_checkout_session_id = $1`, sc.sessionID); n != 2 {
		t.Fatalf("expected the box order items after async success, got %d", n)
	}
	if n := sc.count(t, `SELECT COUNT(*) FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID); n != 1 {
		t.Fatalf("expected one subscription order, got %d", n)
	}
}

func TestStripeWebhook_CartWithSubscription_SubscriptionOnlyStillCreatesFirstOrder(t *testing.T) {
	sc := newCartSubscriptionScenario(t, "box")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), false, 3000))

	sc.assertState(t, true, false, 3000, 0)
}

func TestBoxPlanThemes_CoutureAndPeintureAreAllowedByTheSchema(t *testing.T) {
	pool := checkoutDBPool(t)
	for _, theme := range []string{"couture", "peinture"} {
		id := insertTestBoxPlan(t, pool, theme, 3)
		var got string
		if err := pool.QueryRow(context.Background(), `SELECT theme FROM box_plans WHERE id = $1`, id).Scan(&got); err != nil || got != theme {
			t.Fatalf("theme %s not stored: %v %q", theme, err, got)
		}
	}
	_, err := pool.Exec(context.Background(), `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id)
		VALUES ('inconnu', 1, 'x', 'theme-inconnu-test', 1, 'p', 'p')`)
	if err == nil || !strings.Contains(err.Error(), "box_plans_theme_check") {
		t.Fatalf("an unknown theme must still be rejected, got %v", err)
	}
}
