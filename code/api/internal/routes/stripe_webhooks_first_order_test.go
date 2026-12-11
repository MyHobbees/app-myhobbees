package routes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// --- First subscription order ---

type firstOrderScenario struct {
	pool             *pgxpool.Pool
	stripeCustomerID string
	stripeSubID      string
	invoiceID        string
}

func newFirstOrderScenario(t *testing.T, theme *string) *firstOrderScenario {
	t.Helper()
	pool := checkoutDBPool(t)

	var planCount int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM subscription_plans WHERE active = true`).Scan(&planCount); err != nil || planCount == 0 {
		t.Skip("no active subscription_plans row")
	}

	sc := &firstOrderScenario{
		pool:             pool,
		stripeCustomerID: uniqueID("cus_first"),
		stripeSubID:      uniqueID("sub_first"),
		invoiceID:        uniqueID("in_first"),
	}
	if theme != nil {
		insertTestBoxPlan(t, pool, *theme, 1)
		insertTestBoxPlan(t, pool, *theme, 2)
	}

	stripeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":%q,"customer":%q,"status":"active","items":{"data":[{"current_period_end":1900000000}]}}`, sc.stripeSubID, sc.stripeCustomerID)
	}))
	t.Cleanup(stripeAPI.Close)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_first_order")
	t.Setenv("STRIPE_API_BASE", stripeAPI.URL)

	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID)
		pool.Exec(ctx, `DELETE FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, sc.stripeCustomerID)
	})
	return sc
}

func (sc *firstOrderScenario) checkoutEvent(eventID string, theme *string) map[string]any {
	metadata := map[string]any{}
	if theme != nil {
		metadata["theme"] = *theme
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

func (sc *firstOrderScenario) assertSingleOrder(t *testing.T, wantLevel int) {
	t.Helper()
	var orders int
	if err := sc.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID).Scan(&orders); err != nil {
		t.Fatalf("count orders: %v", err)
	}
	if orders != 1 {
		t.Fatalf("expected exactly 1 order for invoice %s, got %d", sc.invoiceID, orders)
	}
	var level int
	if err := sc.pool.QueryRow(context.Background(), `SELECT current_level FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID).Scan(&level); err != nil {
		t.Fatalf("read subscription: %v", err)
	}
	if level != wantLevel {
		t.Fatalf("expected current_level %d, got %d", wantLevel, level)
	}
}

func TestStripeWebhook_FirstOrder_InvoicePaidBeforeCheckout(t *testing.T) {
	theme := "crochet"
	sc := newFirstOrderScenario(t, &theme)

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), &theme))

	sc.assertSingleOrder(t, 2)
}

func TestStripeWebhook_FirstOrder_CheckoutBeforeInvoicePaid(t *testing.T) {
	theme := "crochet"
	sc := newFirstOrderScenario(t, &theme)

	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), &theme))
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))

	sc.assertSingleOrder(t, 2)
}

func TestStripeWebhook_FirstOrder_ReplayedEvents(t *testing.T) {
	theme := "crochet"
	sc := newFirstOrderScenario(t, &theme)
	invoiceEvent := sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create")
	checkoutEvent := sc.checkoutEvent(uniqueID("evt_cs"), &theme)

	sc.post(t, invoiceEvent)
	sc.post(t, checkoutEvent)
	sc.post(t, invoiceEvent)
	sc.post(t, checkoutEvent)
	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv_redelivered"), "subscription_create"))

	sc.assertSingleOrder(t, 2)
}

func TestStripeWebhook_FirstOrder_DiscoveryPicksActiveBox(t *testing.T) {
	sc := newFirstOrderScenario(t, nil)
	insertTestBoxPlan(t, sc.pool, "macrame", 1)

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
	sc.post(t, sc.checkoutEvent(uniqueID("evt_cs"), nil))

	sc.assertSingleOrder(t, 2)
}

func TestStripeWebhook_FirstOrder_UnpaidCheckoutCreatesNoOrderUntilInvoicePaid(t *testing.T) {
	theme := "crochet"
	sc := newFirstOrderScenario(t, &theme)

	event := sc.checkoutEvent(uniqueID("evt_cs"), &theme)
	event["data"].(map[string]any)["object"].(map[string]any)["payment_status"] = "unpaid"
	sc.post(t, event)

	var orders int
	sc.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders WHERE stripe_invoice_id = $1`, sc.invoiceID).Scan(&orders)
	if orders != 0 {
		t.Fatalf("expected no order for an unpaid session, got %d", orders)
	}

	sc.post(t, sc.invoicePaidEvent(uniqueID("evt_inv"), "subscription_create"))
	sc.assertSingleOrder(t, 2)
}

func TestStripeWebhook_FirstOrder_PaidCheckoutWithoutInvoiceIsRetryable(t *testing.T) {
	theme := "crochet"
	sc := newFirstOrderScenario(t, &theme)

	event := sc.checkoutEvent(uniqueID("evt_cs"), &theme)
	delete(event["data"].(map[string]any)["object"].(map[string]any), "invoice")
	rec := postWebhook(t, event)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502 so Stripe retries, got %d (%s)", rec.Code, rec.Body.String())
	}
}
