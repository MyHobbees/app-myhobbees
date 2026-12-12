package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func findOrder(t *testing.T, path string, id int64) *orderSummaryJSON {
	t.Helper()
	rec := serve(Orders(), http.MethodGet, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var list []orderSummaryJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for i := range list {
		if list[i].ID == strconv.FormatInt(id, 10) {
			return &list[i]
		}
	}
	return nil
}

func TestOrders_ListExposesTypeBoxAndTracking(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	if _, err := pool.Exec(context.Background(),
		`UPDATE orders SET label_url = 'https://label/9', tracking_code = 'TRK9', tracking_url = 'https://track/9', shipped_at = now() WHERE id = $1`, f.orderID,
	); err != nil {
		t.Fatal(err)
	}

	o := findOrder(t, "/", f.orderID)
	if o == nil {
		t.Fatal("seeded order not listed")
	}
	if o.OrderType != "one_off" || o.Box == nil || o.Box.Theme != "crochet" || o.Box.Level != 1 || o.Box.Name == "" {
		t.Fatalf("unexpected type/box: %+v", o)
	}
	if o.FulfillmentStatus != "FULFILLED" || o.TrackingURL != "https://track/9" || o.TrackingCode != "TRK9" || o.LabelURL != "https://label/9" || o.ShippedAt == "" {
		t.Fatalf("unexpected tracking: %+v", o)
	}
	if o.Customer == nil || o.Customer.Email == "" {
		t.Fatalf("missing customer email: %+v", o)
	}
}

func TestOrders_ListTypeFilter(t *testing.T) {
	pool := checkoutDBPool(t)
	oneOff := seedPaidOrder(t, pool, "one_off", true)

	if o := findOrder(t, "/?type=one_off", oneOff.orderID); o == nil {
		t.Fatal("one_off filter dropped a one_off order")
	}
	if o := findOrder(t, "/?type=subscription", oneOff.orderID); o != nil {
		t.Fatalf("subscription filter leaked a one_off order: %+v", o)
	}
	if rec := serve(Orders(), http.MethodGet, "/?type=bogus"); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid type, got %d", rec.Code)
	}
}

func TestOrders_SubscriptionOrderShowsPaymentFailedAndCanceled(t *testing.T) {
	pool := checkoutDBPool(t)
	theme := "crochet"
	subID, _ := webhookFixture(t, pool, &theme, 1)
	planID := insertTestBoxPlan(t, pool, "crochet", 3)
	ctx := context.Background()

	var orderID int64
	var olderID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO orders (box_plan_id, subscription_id, customer_id, order_type, stripe_invoice_id, amount_cents, currency, created_at)
		SELECT $1, s.id, s.customer_id, 'subscription', $2, 3990, 'eur', now() - interval '1 month' FROM subscriptions s WHERE s.id = $3
		RETURNING id
	`, planID, uniqueID("in_test"), subID).Scan(&olderID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO orders (box_plan_id, subscription_id, customer_id, order_type, stripe_invoice_id, amount_cents, currency)
		SELECT $1, s.id, s.customer_id, 'subscription', $2, 3990, 'eur' FROM subscriptions s WHERE s.id = $3
		RETURNING id
	`, planID, uniqueID("in_test"), subID).Scan(&orderID); err != nil {
		t.Fatal(err)
	}

	if o := findOrder(t, "/", orderID); o == nil || o.FinancialStatus != "PAID" || o.OrderType != "subscription" || o.SubscriptionStatus != "active" {
		t.Fatalf("unexpected active order: %+v", o)
	}

	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'past_due' WHERE id = $1`, subID); err != nil {
		t.Fatal(err)
	}
	if o := findOrder(t, "/", orderID); o == nil || o.FinancialStatus != "PAYMENT_FAILED" || o.SubscriptionStatus != "past_due" {
		t.Fatalf("unexpected past_due order: %+v", o)
	}
	if o := findOrder(t, "/", olderID); o == nil || o.FinancialStatus != "PAID" || o.SubscriptionStatus != "past_due" {
		t.Fatalf("older order of a past_due subscription must stay PAID: %+v", o)
	}

	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'canceled' WHERE id = $1`, subID); err != nil {
		t.Fatal(err)
	}
	if o := findOrder(t, "/", orderID); o == nil || o.FinancialStatus != "PAID" || o.SubscriptionStatus != "canceled" {
		t.Fatalf("unexpected canceled order: %+v", o)
	}

	rec := serve(Orders(), http.MethodGet, "/"+strconv.FormatInt(orderID, 10))
	var detail orderDetailJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil || detail.SubscriptionStatus != "canceled" || detail.OrderType != "subscription" {
		t.Fatalf("unexpected detail: %v %+v", err, detail)
	}
}

func TestOrders_ListBoxCountForMultiBoxOrder(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	otherPlan := insertTestBoxPlan(t, pool, "tricot", 2)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO order_items (order_id, box_plan_id, quantity, unit_price_cents) SELECT id, box_plan_id, 1, 1000 FROM orders WHERE id = $1`, f.orderID,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO order_items (order_id, box_plan_id, quantity, unit_price_cents) VALUES ($1, $2, 1, 1000)`, f.orderID, otherPlan,
	); err != nil {
		t.Fatal(err)
	}

	o := findOrder(t, "/", f.orderID)
	if o == nil || o.Box == nil || o.Box.Count != 2 {
		t.Fatalf("expected box count 2: %+v", o)
	}
}
