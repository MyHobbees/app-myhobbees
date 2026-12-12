package routes

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// --- Subscription first order ---

type firstOrderScenario struct {
	pool             *pgxpool.Pool
	planID           int64
	priceID          string
	stripeCustomerID string
	stripeSubID      string
	invoiceID        string
}

func newFirstOrderScenario(t *testing.T, kind string) *firstOrderScenario {
	t.Helper()
	pool := checkoutDBPool(t)

	sc := &firstOrderScenario{
		pool:             pool,
		stripeCustomerID: uniqueID("cus_first"),
		stripeSubID:      uniqueID("sub_first"),
		invoiceID:        uniqueID("in_first"),
	}
	sc.planID, sc.priceID = seedSubscriptionPlan(t, pool, kind, true)

	fake := newFakeStripeAPI(t)
	fake.setSubscription(sc.stripeSubID, sc.stripeCustomerID, sc.priceID)

	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID)
		pool.Exec(ctx, `DELETE FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, sc.stripeCustomerID)
	})
	return sc
}

func (sc *firstOrderScenario) checkoutEvent(eventID string, withPlanMetadata bool) map[string]any {
	metadata := map[string]any{}
	if withPlanMetadata {
		metadata["subscription_plan_id"] = fmt.Sprint(sc.planID)
	}
	return eventEnvelope(eventID, "checkout.session.completed", map[string]any{
		"id":             uniqueID("cs_first"),
		"mode":           "subscription",
		"customer":       sc.stripeCustomerID,
		"subscription":   sc.stripeSubID,
		"invoice":        sc.invoiceID,
		"payment_status": "paid",
		"amount_total":   2900,
		"currency":       "eur",
		"customer_details": map[string]any{
			"email": uniqueID("first-order") + "@test.invalid",
			"phone": "+33600000001",
		},
		"metadata": metadata,
	})
}

func (sc *firstOrderScenario) invoicePaidEvent(eventID, billingReason string) map[string]any {
	return eventEnvelope(eventID, "invoice.paid", map[string]any{
		"id":             sc.invoiceID,
		"amount_paid":    2900,
		"currency":       "eur",
		"billing_reason": billingReason,
		"parent": map[string]any{
			"subscription_details": map[string]any{"subscription": sc.stripeSubID},
		},
	})
}

func (sc *firstOrderScenario) post(t *testing.T, body map[string]any) {
	t.Helper()
	rec := postWebhook(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func (sc *firstOrderScenario) orderCount(t *testing.T) int {
	t.Helper()
	var orders int
	if err := sc.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID).Scan(&orders); err != nil {
		t.Fatalf("count orders: %v", err)
	}
	return orders
}

func (sc *firstOrderScenario) assertSubscriptionRow(t *testing.T) {
	t.Helper()
	var plan int64
	var theme *string
	var level int
	err := sc.pool.QueryRow(context.Background(),
		`SELECT subscription_plan_id, theme, current_level FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID,
	).Scan(&plan, &theme, &level)
	if err != nil {
		t.Fatalf("read subscription: %v", err)
	}
	if plan != sc.planID || theme != nil || level != 1 {
		t.Fatalf("unexpected subscription row: plan=%d theme=%v level=%d", plan, theme, level)
	}
}

func (sc *firstOrderScenario) assertSingleOrder(t *testing.T) {
	t.Helper()
	if n := sc.orderCount(t); n != 1 {
		t.Fatalf("expected exactly 1 order for invoice %s, got %d", sc.invoiceID, n)
	}
	var phone *string
	if err := sc.pool.QueryRow(context.Background(), `SELECT shipping_phone FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID).Scan(&phone); err != nil {
		t.Fatalf("read phone: %v", err)
	}
	if phone == nil || *phone != "+33600000001" {
		t.Fatalf("expected first subscription order to carry the checkout phone, got %v", phone)
	}
	sc.assertSubscriptionRow(t)
}

func (sc *firstOrderScenario) assertNoOrder(t *testing.T) {
	t.Helper()
	if n := sc.orderCount(t); n != 0 {
		t.Fatalf("expected no order for invoice %s, got %d", sc.invoiceID, n)
	}
	sc.assertSubscriptionRow(t)
}

func TestStripeWebhook_FirstOrder_ShippedKinds(t *testing.T) {
	for _, kind := range []string{"box", "box_app"} {
		t.Run(kind+"/invoice paid before checkout", func(t *testing.T) {
			sc := newFirstOrderScenario(t, kind)
			insertTestBoxPlan(t, sc.pool, "crochet", 1)
			sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
			sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), true))
			sc.assertSingleOrder(t)
		})
		t.Run(kind+"/checkout before invoice paid", func(t *testing.T) {
			sc := newFirstOrderScenario(t, kind)
			insertTestBoxPlan(t, sc.pool, "crochet", 1)
			sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), true))
			sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
			sc.assertSingleOrder(t)
		})
	}
}

func TestStripeWebhook_FirstOrder_ReplayedEvents(t *testing.T) {
	sc := newFirstOrderScenario(t, "box_app")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)
	invoiceEvent := sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create")
	checkoutEvent := sc.checkoutEvent(uniqueID("evt_cs"), true)

	sc.post(t, invoiceEvent)
	sc.post(t, checkoutEvent)
	sc.post(t, invoiceEvent)
	sc.post(t, checkoutEvent)
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv_redelivered"), "subscription_create"))

	sc.assertSingleOrder(t)
}

func TestStripeWebhook_FirstOrder_AppOnlyCreatesNoOrder(t *testing.T) {
	sc := newFirstOrderScenario(t, "app_only")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), true))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv_again"), "subscription_create"))

	sc.assertNoOrder(t)
}

func TestStripeWebhook_FirstOrder_AppOnlyCheckoutFirstCreatesNoOrder(t *testing.T) {
	sc := newFirstOrderScenario(t, "app_only")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), true))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))

	sc.assertNoOrder(t)
}

func TestStripeWebhook_FirstOrder_ResolvesPlanFromStripePrice(t *testing.T) {
	sc := newFirstOrderScenario(t, "app_only")
	seedSubscriptionPlan(t, sc.pool, "box", true)

	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), false))

	sc.assertNoOrder(t)
}

func TestStripeWebhook_FirstOrder_UnpaidCheckoutCreatesNoOrderUntilInvoicePaid(t *testing.T) {
	sc := newFirstOrderScenario(t, "box_app")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	event := sc.checkoutEvent(uniqueID("evt_cs"), true)
	event["data"].(map[string]any)["object"].(map[string]any)["payment_status"] = "unpaid"
	sc.post(t, event)
	sc.assertNoOrder(t)

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
	sc.assertSingleOrder(t)
}

func TestStripeWebhook_FirstOrder_PaidCheckoutWithoutInvoiceIsRetryable(t *testing.T) {
	sc := newFirstOrderScenario(t, "box_app")
	insertTestBoxPlan(t, sc.pool, "crochet", 1)

	event := sc.checkoutEvent(uniqueID("evt_cs"), true)
	delete(event["data"].(map[string]any)["object"].(map[string]any), "invoice")
	rec := postWebhook(t, event)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 so Stripe retries, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// --- Cart order ---

func TestStripeWebhook_CartCreatesOneOrderWithItems(t *testing.T) {
	pool := checkoutDBPool(t)
	idA, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)
	idB, _ := seedPricedBoxPlan(t, pool, "tricot", 1, 3190)
	customer := uniqueID("cus_cart")
	paymentIntent := uniqueID("pi_cart")
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntent)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, customer)
	})

	event := eventEnvelope(uniqueID("evt_cart"), "checkout.session.completed", map[string]any{
		"id":             uniqueID("cs_cart"),
		"mode":           "payment",
		"customer":       customer,
		"payment_intent": paymentIntent,
		"payment_status": "paid",
		"amount_total":   9170,
		"currency":       "eur",
		"customer_details": map[string]any{
			"email": uniqueID("cart") + "@test.invalid",
			"phone": "+33699887766",
		},
		"metadata": map[string]any{"cart": fmtCart(idA, 2, 2990, idB, 1, 3190)},
	})
	for i := 0; i < 2; i++ {
		if rec := postWebhook(t, event); rec.Code != http.StatusOK {
			t.Fatalf("delivery %d: expected 200, got %d (%s)", i, rec.Code, rec.Body.String())
		}
	}

	var orders int
	var orderID int64
	var total int32
	if err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*), COALESCE(MAX(id), 0), COALESCE(MAX(amount_cents), 0) FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntent,
	).Scan(&orders, &orderID, &total); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if orders != 1 || total != 9170 {
		t.Fatalf("expected one order totalling 9170, got %d orders, total %d", orders, total)
	}
	var phone *string
	if err := pool.QueryRow(context.Background(), `SELECT shipping_phone FROM orders WHERE id = $1`, orderID).Scan(&phone); err != nil {
		t.Fatalf("read phone: %v", err)
	}
	if phone == nil || *phone != "+33699887766" {
		t.Fatalf("expected cart order phone +33699887766, got %v", phone)
	}

	rows, err := pool.Query(context.Background(),
		`SELECT box_plan_id, quantity, unit_price_cents FROM order_items WHERE order_id = $1 ORDER BY id`, orderID)
	if err != nil {
		t.Fatalf("read items: %v", err)
	}
	defer rows.Close()
	type item struct {
		plan       int64
		qty, price int
	}
	var got []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.plan, &it.qty, &it.price); err != nil {
			t.Fatalf("scan item: %v", err)
		}
		got = append(got, it)
	}
	want := []item{{idA, 2, 2990}, {idB, 1, 3190}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("unexpected items %+v, want %+v", got, want)
	}
}

func TestStripeWebhook_LegacyOneOffCreatesSingleItem(t *testing.T) {
	pool := checkoutDBPool(t)
	id, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 2990)
	customer := uniqueID("cus_legacy")
	paymentIntent := uniqueID("pi_legacy")
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntent)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, customer)
	})

	event := eventEnvelope(uniqueID("evt_legacy"), "checkout.session.completed", map[string]any{
		"id":             uniqueID("cs_legacy"),
		"mode":           "payment",
		"customer":       customer,
		"payment_intent": paymentIntent,
		"payment_status": "paid",
		"amount_total":   2990,
		"currency":       "eur",
		"customer_details": map[string]any{
			"email": uniqueID("legacy") + "@test.invalid",
		},
		"metadata": map[string]any{"box_plan_id": fmt.Sprint(id)},
	})
	if rec := postWebhook(t, event); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var qty, price int
	if err := pool.QueryRow(context.Background(), `
		SELECT oi.quantity, oi.unit_price_cents FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE o.stripe_payment_intent_id = $1 AND oi.box_plan_id = $2`, paymentIntent, id,
	).Scan(&qty, &price); err != nil {
		t.Fatalf("read item: %v", err)
	}
	if qty != 1 || price != 2990 {
		t.Fatalf("unexpected item qty=%d price=%d", qty, price)
	}
}

func fmtCart(idA int64, qtyA, priceA int, idB int64, qtyB, priceB int) string {
	return fmt.Sprintf("%d:%d:%d,%d:%d:%d", idA, qtyA, priceA, idB, qtyB, priceB)
}

func TestStripeWebhook_DiscountedPaymentCartRecordsAmountPaid(t *testing.T) {
	pool := checkoutDBPool(t)
	idA, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 3000)
	customer := uniqueID("cus_disc")
	paymentIntent := uniqueID("pi_disc")
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntent)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, customer)
	})

	event := eventEnvelope(uniqueID("evt_disc"), "checkout.session.completed", map[string]any{
		"id":              uniqueID("cs_disc"),
		"mode":            "payment",
		"customer":        customer,
		"payment_intent":  paymentIntent,
		"payment_status":  "paid",
		"amount_subtotal": 6000,
		"amount_total":    3000,
		"currency":        "eur",
		"customer_details": map[string]any{
			"email": uniqueID("disc") + "@test.invalid",
		},
		"metadata": map[string]any{"cart": fmt.Sprintf("%d:2:3000", idA)},
	})
	if rec := postWebhook(t, event); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var total, unit int
	if err := pool.QueryRow(context.Background(), `
		SELECT o.amount_cents, oi.unit_price_cents FROM orders o
		JOIN order_items oi ON oi.order_id = o.id
		WHERE o.stripe_payment_intent_id = $1`, paymentIntent,
	).Scan(&total, &unit); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if total != 3000 || unit != 3000 {
		t.Fatalf("order must record the paid 3000 with list item price 3000, got total=%d unit=%d", total, unit)
	}
}

func TestStripeWebhook_DiscountedSubscriptionCartSpreadsDiscount(t *testing.T) {
	sc := newFirstOrderScenario(t, "box")
	pool := sc.pool
	boxID, _ := seedPricedBoxPlan(t, pool, "crochet", 1, 4000)
	sessionID := uniqueID("cs_discsub")
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_checkout_session_id = $1`, sessionID)
	})

	event := eventEnvelope(uniqueID("evt_discsub"), "checkout.session.completed", map[string]any{
		"id":              sessionID,
		"mode":            "subscription",
		"customer":        sc.stripeCustomerID,
		"subscription":    sc.stripeSubID,
		"invoice":         sc.invoiceID,
		"payment_status":  "paid",
		"amount_subtotal": 7000,
		"amount_total":    3501,
		"currency":        "eur",
		"customer_details": map[string]any{
			"email": uniqueID("discsub") + "@test.invalid",
		},
		"metadata": map[string]any{
			"subscription_plan_id": fmt.Sprint(sc.planID),
			"cart":                 fmt.Sprintf("%d:1:4000", boxID),
		},
	})
	sc.post(t, event)

	var subAmount, boxAmount int
	if err := pool.QueryRow(context.Background(), `SELECT amount_cents FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID).Scan(&subAmount); err != nil {
		t.Fatalf("read subscription order: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT amount_cents FROM orders WHERE stripe_checkout_session_id = $1`, sessionID).Scan(&boxAmount); err != nil {
		t.Fatalf("read box order: %v", err)
	}
	if boxAmount != 2001 || subAmount != 1500 || subAmount+boxAmount != 3501 {
		t.Fatalf("discount must be spread proportionally and sum to amount_total: sub=%d box=%d", subAmount, boxAmount)
	}

	var unit int
	if err := pool.QueryRow(context.Background(), `
		SELECT oi.unit_price_cents FROM order_items oi JOIN orders o ON o.id = oi.order_id
		WHERE o.stripe_checkout_session_id = $1`, sessionID).Scan(&unit); err != nil {
		t.Fatalf("read item: %v", err)
	}
	if unit != 4000 {
		t.Fatalf("order items keep list prices, got %d", unit)
	}
}
