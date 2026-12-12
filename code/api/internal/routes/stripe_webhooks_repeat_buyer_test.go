package routes

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestStripeWebhook_RepeatBuyerWithNewStripeCustomerReusesCustomerRow(t *testing.T) {
	pool := checkoutDBPool(t)
	boxPlanID := insertTestBoxPlan(t, pool, "tricot", 1)
	email := uniqueID("repeat") + "@test.invalid"
	firstCustomer := uniqueID("cus_repeat_a")
	secondCustomer := uniqueID("cus_repeat_b")
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM orders WHERE customer_id IN (SELECT id FROM customers WHERE email = $1)`, email)
		pool.Exec(ctx, `DELETE FROM customers WHERE email = $1`, email)
	})

	for _, customer := range []string{firstCustomer, secondCustomer} {
		rec := postWebhook(t, eventEnvelope(uniqueID("evt_repeat"), "checkout.session.completed", map[string]any{
			"id":               uniqueID("cs_repeat"),
			"mode":             "payment",
			"customer":         customer,
			"payment_intent":   uniqueID("pi_repeat"),
			"payment_status":   "paid",
			"amount_total":     2990,
			"currency":         "eur",
			"customer_details": map[string]any{"email": email, "name": "Léa Martin"},
			"metadata":         map[string]any{"box_plan_id": fmt.Sprint(boxPlanID)},
		}))
		if rec.Code != http.StatusOK {
			t.Fatalf("purchase with %s: expected 200, got %d (%s)", customer, rec.Code, rec.Body.String())
		}
	}

	var customers, orders int
	var stripeID string
	pool.QueryRow(context.Background(), `SELECT COUNT(*), MAX(stripe_customer_id) FROM customers WHERE email = $1`, email).Scan(&customers, &stripeID)
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders o JOIN customers c ON c.id = o.customer_id WHERE c.email = $1`, email).Scan(&orders)
	if customers != 1 || orders != 2 || stripeID != secondCustomer {
		t.Fatalf("customers=%d orders=%d stripe=%s", customers, orders, stripeID)
	}
}
