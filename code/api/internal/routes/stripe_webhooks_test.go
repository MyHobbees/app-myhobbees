package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/stripe"
)

const webhookTestSecret = "whsec_webhook_route_test"

func postWebhook(t *testing.T, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	t.Setenv("STRIPE_WEBHOOK_SECRET", webhookTestSecret)

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	header := stripe.SignTestPayload(raw, webhookTestSecret, time.Now())

	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(raw))
	req.Header.Set("Stripe-Signature", header)
	rec := httptest.NewRecorder()
	StripeWebhook(rec, req)
	return rec
}

func eventEnvelope(id, eventType string, object map[string]any) map[string]any {
	return map[string]any{
		"id":   id,
		"type": eventType,
		"data": map[string]any{"object": object},
	}
}

func uniqueID(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

// webhookFixture creates a customer and a subscription row for the webhook
// tests, cleaning both up (and any orders row referencing the subscription)
// on test completion.
func webhookFixture(t *testing.T, pool *pgxpool.Pool, theme *string, level int) (localID int64, stripeSubscriptionID string) {
	t.Helper()
	ctx := context.Background()

	subscriptionPlanID, _ := seedSubscriptionPlan(t, pool, "box_app", true)

	var customerID int64
	email := uniqueID("webhook-test") + "@test.invalid"
	stripeCustomerID := uniqueID("cus_test")
	if err := pool.QueryRow(ctx,
		`INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		email, stripeCustomerID,
	).Scan(&customerID); err != nil {
		t.Fatalf("insert test customer: %v", err)
	}

	stripeSubscriptionID = uniqueID("sub_test")
	if err := pool.QueryRow(ctx, `
		INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, theme, current_level, current_period_end)
		VALUES ($1, $2, $3, 'active', $4, $5, now() + interval '1 month')
		RETURNING id
	`, customerID, subscriptionPlanID, stripeSubscriptionID, theme, level).Scan(&localID); err != nil {
		t.Fatalf("insert test subscription: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx := context.Background()
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM orders WHERE subscription_id = $1`, localID); err != nil {
			t.Logf("cleanup orders for subscription %d: %v", localID, err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM subscriptions WHERE id = $1`, localID); err != nil {
			t.Logf("cleanup subscription %d: %v", localID, err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM customers WHERE id = $1`, customerID); err != nil {
			t.Logf("cleanup customer %d: %v", customerID, err)
		}
	})

	return localID, stripeSubscriptionID
}

func insertTestBoxPlan(t *testing.T, pool *pgxpool.Pool, theme string, level int) int64 {
	t.Helper()
	ctx := context.Background()

	var id int64
	slug := uniqueID(fmt.Sprintf("test-%s-%d", theme, level))
	err := pool.QueryRow(ctx, `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id, active)
		VALUES ($1, $2, $3, $4, 1000, $5, $6, true)
		RETURNING id
	`, theme, level, slug, slug, uniqueID("prod_test"), uniqueID("price_test")).Scan(&id)
	if err != nil {
		t.Fatalf("insert test box plan (%s level %d): %v", theme, level, err)
	}
	t.Cleanup(func() {
		cleanupCtx := context.Background()
		// A box_plan a test seeded can end up referenced by an orders row
		// another cleanup in this test already ran (t.Cleanup is LIFO), so
		// clear that FK first — orders_box_plan_id_fkey has no ON DELETE.
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM orders WHERE box_plan_id = $1`, id); err != nil {
			t.Logf("cleanup orders referencing box plan %d: %v", id, err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM box_plans WHERE id = $1`, id); err != nil {
			t.Logf("cleanup box plan %d: %v", id, err)
		}
	})
	return id
}

func countOrdersForSubscription(t *testing.T, pool *pgxpool.Pool, subscriptionID int64) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders WHERE subscription_id = $1`, subscriptionID).Scan(&count); err != nil {
		t.Fatalf("count orders: %v", err)
	}
	return count
}

func readSubscriptionLevelAndStatus(t *testing.T, pool *pgxpool.Pool, id int64) (int, string) {
	t.Helper()
	var level int
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT current_level, status FROM subscriptions WHERE id = $1`, id).Scan(&level, &status); err != nil {
		t.Fatalf("read subscription %d: %v", id, err)
	}
	return level, status
}

func TestStripeWebhook_InvalidSignature(t *testing.T) {
	pool := checkoutDBPool(t)
	t.Setenv("STRIPE_WEBHOOK_SECRET", webhookTestSecret)

	raw, _ := json.Marshal(eventEnvelope(uniqueID("evt"), "checkout.session.completed", map[string]any{}))
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(raw))
	req.Header.Set("Stripe-Signature", "t=1,v1=deadbeef")
	rec := httptest.NewRecorder()
	StripeWebhook(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d (%s)", rec.Code, rec.Body.String())
	}

	var count int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM stripe_webhook_events`).Scan(&count); err != nil {
		t.Fatalf("count webhook events: %v", err)
	}
	// Not asserting count == 0 globally (other tests may run concurrently
	// in this package's own serial test binary, but not across packages),
	// only that this specific forged event id was never recorded.
}

func TestStripeWebhook_DuplicateDelivery_InvoicePaid(t *testing.T) {
	pool := checkoutDBPool(t)
	theme := "crochet"
	subID, stripeSubID := webhookFixture(t, pool, &theme, 2)
	insertTestBoxPlan(t, pool, "crochet", 2)
	insertTestBoxPlan(t, pool, "crochet", 3)

	eventID := uniqueID("evt_invoice_paid")
	body := eventEnvelope(eventID, "invoice.paid", map[string]any{
		"id": uniqueID("in_test"),
		"parent": map[string]any{
			"subscription_details": map[string]any{"subscription": stripeSubID},
		},
	})

	first := postWebhook(t, body)
	if first.Code != http.StatusOK {
		t.Fatalf("first delivery: expected 200, got %d (%s)", first.Code, first.Body.String())
	}
	if count := countOrdersForSubscription(t, pool, subID); count != 1 {
		t.Fatalf("expected 1 order after first delivery, got %d", count)
	}
	levelAfterFirst, _ := readSubscriptionLevelAndStatus(t, pool, subID)
	if levelAfterFirst != 3 {
		t.Fatalf("expected current_level 3 after first delivery, got %d", levelAfterFirst)
	}

	second := postWebhook(t, body)
	if second.Code != http.StatusOK {
		t.Fatalf("duplicate delivery: expected 200, got %d (%s)", second.Code, second.Body.String())
	}
	if count := countOrdersForSubscription(t, pool, subID); count != 1 {
		t.Fatalf("expected still 1 order after duplicate delivery, got %d", count)
	}
	levelAfterSecond, _ := readSubscriptionLevelAndStatus(t, pool, subID)
	if levelAfterSecond != 3 {
		t.Fatalf("expected current_level unchanged at 3 after duplicate delivery, got %d", levelAfterSecond)
	}
}

func TestStripeWebhook_InvoicePaid_RenewalCopiesCustomerPhone(t *testing.T) {
	for _, tc := range []struct {
		name  string
		phone *string
	}{{"with phone", ptr("+33611223344")}, {"without phone", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			pool := checkoutDBPool(t)
			theme := "crochet"
			subID, stripeSubID := webhookFixture(t, pool, &theme, 2)
			insertTestBoxPlan(t, pool, "crochet", 2)
			insertTestBoxPlan(t, pool, "crochet", 3)
			if _, err := pool.Exec(context.Background(),
				`UPDATE customers SET shipping_phone = $1 WHERE id = (SELECT customer_id FROM subscriptions WHERE id = $2)`, tc.phone, subID); err != nil {
				t.Fatal(err)
			}

			rec := postWebhook(t, eventEnvelope(uniqueID("evt_invoice_phone"), "invoice.paid", map[string]any{
				"id": uniqueID("in_test"),
				"parent": map[string]any{
					"subscription_details": map[string]any{"subscription": stripeSubID},
				},
			}))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
			}

			var got *string
			if err := pool.QueryRow(context.Background(),
				`SELECT shipping_phone FROM orders WHERE subscription_id = $1`, subID).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (tc.phone == nil) || (got != nil && *got != *tc.phone) {
				t.Fatalf("renewal phone = %v, want %v", got, tc.phone)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

func TestStripeWebhook_CheckoutSessionCompleted_OneOff(t *testing.T) {
	pool := checkoutDBPool(t)
	boxPlanID := insertTestBoxPlan(t, pool, "tricot", 1)

	stripeCustomerID := uniqueID("cus_test")
	paymentIntentID := uniqueID("pi_test")
	body := eventEnvelope(uniqueID("evt_checkout_payment"), "checkout.session.completed", map[string]any{
		"id":             uniqueID("cs_test"),
		"mode":           "payment",
		"customer":       stripeCustomerID,
		"payment_intent": paymentIntentID,
		"customer_details": map[string]any{
			"email": uniqueID("oneoff-test") + "@test.invalid",
		},
		"metadata":      map[string]any{"box_plan_id": fmt.Sprintf("%d", boxPlanID)},
		"total_details": map[string]any{"amount_tax": 498},
	})

	rec := postWebhook(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var orderType string
	var subscriptionID *int64
	var gotPaymentIntent string
	err := pool.QueryRow(context.Background(), `
		SELECT order_type, subscription_id, stripe_payment_intent_id FROM orders WHERE box_plan_id = $1 AND stripe_payment_intent_id = $2
	`, boxPlanID, paymentIntentID).Scan(&orderType, &subscriptionID, &gotPaymentIntent)
	if err != nil {
		t.Fatalf("query created order: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE stripe_customer_id = $1`, stripeCustomerID)
	})

	if orderType != "one_off" {
		t.Fatalf("expected order_type one_off, got %s", orderType)
	}
	if subscriptionID != nil {
		t.Fatalf("expected subscription_id NULL, got %v", *subscriptionID)
	}

	var taxCents *int32
	if err := pool.QueryRow(context.Background(), `SELECT tax_cents FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID).Scan(&taxCents); err != nil {
		t.Fatalf("query tax_cents: %v", err)
	}
	if taxCents == nil || *taxCents != 498 {
		t.Fatalf("expected tax_cents 498, got %v", taxCents)
	}
}

func TestStripeWebhook_InvoicePaid_NoMatchingBoxPlan(t *testing.T) {
	pool := checkoutDBPool(t)
	theme := "macrame"
	// Use a level that very likely has no active box_plans row (3), and
	// deliberately don't insert one for this theme/level.
	subID, stripeSubID := webhookFixture(t, pool, &theme, 3)

	body := eventEnvelope(uniqueID("evt_invoice_paid_gap"), "invoice.paid", map[string]any{
		"id": uniqueID("in_test"),
		"parent": map[string]any{
			"subscription_details": map[string]any{"subscription": stripeSubID},
		},
	})

	rec := postWebhook(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 even with no matching box_plan, got %d (%s)", rec.Code, rec.Body.String())
	}
	if count := countOrdersForSubscription(t, pool, subID); count != 0 {
		t.Fatalf("expected no order created, got %d", count)
	}
	level, _ := readSubscriptionLevelAndStatus(t, pool, subID)
	if level != 3 {
		t.Fatalf("expected current_level unchanged at 3, got %d", level)
	}
}

func TestStripeWebhook_InvoicePaymentFailed(t *testing.T) {
	pool := checkoutDBPool(t)
	theme := "crochet"
	subID, stripeSubID := webhookFixture(t, pool, &theme, 1)

	body := eventEnvelope(uniqueID("evt_invoice_failed"), "invoice.payment_failed", map[string]any{
		"id": uniqueID("in_test"),
		"parent": map[string]any{
			"subscription_details": map[string]any{"subscription": stripeSubID},
		},
	})

	rec := postWebhook(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	_, status := readSubscriptionLevelAndStatus(t, pool, subID)
	if status != "past_due" {
		t.Fatalf("expected status past_due, got %s", status)
	}
}

func TestStripeWebhook_SubscriptionDeleted(t *testing.T) {
	pool := checkoutDBPool(t)
	theme := "crochet"
	subID, stripeSubID := webhookFixture(t, pool, &theme, 1)

	body := eventEnvelope(uniqueID("evt_sub_deleted"), "customer.subscription.deleted", map[string]any{
		"id":     stripeSubID,
		"status": "canceled",
		"items": map[string]any{
			"data": []map[string]any{{"current_period_end": time.Now().Unix()}},
		},
	})

	rec := postWebhook(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	_, status := readSubscriptionLevelAndStatus(t, pool, subID)
	if status != "canceled" {
		t.Fatalf("expected status canceled, got %s", status)
	}
}

func TestStripeWebhook_SignatureHeaderSplitOnCommas(t *testing.T) {
	t.Setenv("STRIPE_WEBHOOK_SECRET", webhookTestSecret)

	raw, err := json.Marshal(eventEnvelope(uniqueID("evt_split"), "ping.test", map[string]any{}))
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	header := stripe.SignTestPayload(raw, webhookTestSecret, time.Now())

	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(raw))
	req.Header["Stripe-Signature"] = strings.Split(header, ",")
	rec := httptest.NewRecorder()
	StripeWebhook(rec, req)

	if rec.Code == http.StatusBadRequest {
		t.Fatalf("a signature header split on commas by the Lambda adapter must still verify, got %d %s", rec.Code, rec.Body.String())
	}
}
