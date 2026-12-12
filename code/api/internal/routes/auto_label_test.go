package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
)

func autoLabelBoxtalStub(t *testing.T, creates *atomic.Int32, failCreate bool) {
	t.Helper()
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
			if failCreate {
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"errors":[{"code":"Boom","message":"down"}]}`))
				return
			}
			w.Write([]byte(`{"content":{"id":"BX_AUTO","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_AUTO/shipping-document":
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/auto"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_AUTO/tracking":
			w.Write([]byte(`{"content":[{"trackingNumber":"TRKAUTO","packageTrackingUrl":"https://track/auto"}]}`))
		default:
			http.NotFound(w, r)
		}
	})
}

func oneOffPaymentEvent(t *testing.T, phone string) (paymentIntentID string, body map[string]any) {
	t.Helper()
	pool := checkoutDBPool(t)
	boxPlanID := insertTestBoxPlan(t, pool, "tricot", 1)
	stripeCustomerID := uniqueID("cus_test")
	paymentIntentID = uniqueID("pi_test")
	details := map[string]any{"email": uniqueID("autolabel") + "@test.invalid", "name": "Test Client"}
	if phone != "" {
		details["phone"] = phone
	}
	body = eventEnvelope(uniqueID("evt_auto"), "checkout.session.completed", map[string]any{
		"id":               uniqueID("cs_test"),
		"mode":             "payment",
		"payment_status":   "paid",
		"customer":         stripeCustomerID,
		"payment_intent":   paymentIntentID,
		"amount_total":     4590,
		"currency":         "eur",
		"customer_details": details,
		"shipping_details": map[string]any{
			"name":    "Test Client",
			"address": map[string]any{"line1": "1 rue de Test", "postal_code": "75001", "city": "Paris", "country": "FR"},
		},
		"metadata": map[string]any{"box_plan_id": fmt.Sprintf("%d", boxPlanID)},
	})
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE stripe_customer_id = $1`, stripeCustomerID)
	})
	return paymentIntentID, body
}

func orderShippingByPaymentIntent(t *testing.T, paymentIntentID string) (shipment, label, tracking *string) {
	t.Helper()
	pool := checkoutDBPool(t)
	if err := pool.QueryRow(context.Background(),
		`SELECT shipping_order_id, label_url, tracking_code FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID,
	).Scan(&shipment, &label, &tracking); err != nil {
		t.Fatalf("query order: %v", err)
	}
	return
}

func TestAutoLabel_DisabledByDefault(t *testing.T) {
	var creates atomic.Int32
	autoLabelBoxtalStub(t, &creates, false)
	pi, body := oneOffPaymentEvent(t, "+33612345678")

	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	if creates.Load() != 0 {
		t.Fatalf("flag off must not buy a label, got %d purchases", creates.Load())
	}
	if shipment, _, _ := orderShippingByPaymentIntent(t, pi); shipment != nil {
		t.Fatalf("unexpected shipping order %v", *shipment)
	}
}

func TestAutoLabel_PurchasesOnceOnPayment(t *testing.T) {
	t.Setenv("BOXTAL_AUTO_LABEL", "true")
	var creates atomic.Int32
	autoLabelBoxtalStub(t, &creates, false)
	pi, body := oneOffPaymentEvent(t, "+33612345678")

	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	shipment, label, tracking := orderShippingByPaymentIntent(t, pi)
	if shipment == nil || *shipment != "BX_AUTO" || label == nil || *label != "https://label/auto" || tracking == nil || *tracking != "TRKAUTO" {
		t.Fatalf("unexpected stored label: %v %v %v", shipment, label, tracking)
	}

	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("replayed webhook: %d", rec.Code)
	}
	object := body["data"].(map[string]any)["object"].(map[string]any)
	if rec := postWebhook(t, eventEnvelope(uniqueID("evt_auto_again"), "checkout.session.completed", object)); rec.Code != http.StatusOK {
		t.Fatalf("second event for same payment: %d", rec.Code)
	}
	if creates.Load() != 1 {
		t.Fatalf("expected a single purchase, got %d", creates.Load())
	}
}

func TestAutoLabel_InvoicePaidRenewal(t *testing.T) {
	t.Setenv("BOXTAL_AUTO_LABEL", "true")
	pool := checkoutDBPool(t)
	theme := "crochet"
	insertTestBoxPlan(t, pool, theme, 1)
	localID, stripeSubID := webhookFixture(t, pool, &theme, 1)
	if _, err := pool.Exec(context.Background(), `
		UPDATE customers SET shipping_name = 'Test Client', shipping_line1 = '1 rue de Test', shipping_postal_code = '75001',
			shipping_city = 'Paris', shipping_country = 'FR', shipping_phone = '+33612345678'
		WHERE id = (SELECT customer_id FROM subscriptions WHERE id = $1)
	`, localID); err != nil {
		t.Fatal(err)
	}
	var creates atomic.Int32
	autoLabelBoxtalStub(t, &creates, false)

	rec := postWebhook(t, eventEnvelope(uniqueID("evt_inv"), "invoice.paid", map[string]any{
		"id":          uniqueID("in_test"),
		"amount_paid": 2990,
		"currency":    "eur",
		"parent":      map[string]any{"subscription_details": map[string]any{"subscription": stripeSubID}},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	var label *string
	if err := pool.QueryRow(context.Background(), `SELECT label_url FROM orders WHERE subscription_id = $1`, localID).Scan(&label); err != nil {
		t.Fatal(err)
	}
	if label == nil || *label != "https://label/auto" || creates.Load() != 1 {
		t.Fatalf("renewal label not purchased: %v, purchases %d", label, creates.Load())
	}
}

func TestAutoLabel_MissingPhoneSkipsPurchase(t *testing.T) {
	t.Setenv("BOXTAL_AUTO_LABEL", "true")
	var creates atomic.Int32
	autoLabelBoxtalStub(t, &creates, false)
	pi, body := oneOffPaymentEvent(t, "")

	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	if creates.Load() != 0 {
		t.Fatalf("missing phone must not call boxtal, got %d purchases", creates.Load())
	}
	if shipment, _, _ := orderShippingByPaymentIntent(t, pi); shipment != nil {
		t.Fatalf("unexpected shipping order %v", *shipment)
	}
}

func TestAutoLabel_BoxtalFailureNeverFailsWebhook(t *testing.T) {
	t.Setenv("BOXTAL_AUTO_LABEL", "true")
	var creates atomic.Int32
	autoLabelBoxtalStub(t, &creates, true)
	pi, body := oneOffPaymentEvent(t, "+33612345678")

	rec := postWebhook(t, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook must answer 200 on boxtal failure, got %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]bool
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if !resp["ok"] || creates.Load() != 1 {
		t.Fatalf("unexpected result: %s, purchases %d", rec.Body.String(), creates.Load())
	}
	if shipment, label, _ := orderShippingByPaymentIntent(t, pi); shipment != nil || label != nil {
		t.Fatalf("failed purchase must leave the order untouched: %v %v", shipment, label)
	}
}

func TestAutoLabel_BoxtalNotConfiguredNeverFailsWebhook(t *testing.T) {
	t.Setenv("BOXTAL_AUTO_LABEL", "true")
	t.Setenv("BOXTAL_ACCESS_KEY", "")
	t.Setenv("BOXTAL_SECRET_KEY", "")
	pi, body := oneOffPaymentEvent(t, "+33612345678")

	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}
	if shipment, _, _ := orderShippingByPaymentIntent(t, pi); shipment != nil {
		t.Fatalf("unexpected shipping order %v", *shipment)
	}
}

func TestAutoLabelEnabled(t *testing.T) {
	for value, want := range map[string]bool{"": false, "false": false, "1": false, "true": true} {
		t.Setenv("BOXTAL_AUTO_LABEL", value)
		if got := autoLabelEnabled(); got != want {
			t.Fatalf("BOXTAL_AUTO_LABEL=%q: got %v want %v", value, got, want)
		}
	}
}

func TestSkipsAutoLabel(t *testing.T) {
	create := json.RawMessage(`{"billing_reason":"subscription_create"}`)
	cycle := json.RawMessage(`{"billing_reason":"subscription_cycle"}`)
	if !skipsAutoLabel("invoice.paid", create) || skipsAutoLabel("invoice.paid", cycle) || skipsAutoLabel("checkout.session.completed", create) {
		t.Fatal("only subscription_create invoices must be skipped")
	}
}
