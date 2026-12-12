package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/boxtal"
)

type orderFixture struct {
	orderID    int64
	customerID int64
}

func seedPaidOrder(t *testing.T, pool *pgxpool.Pool, orderType string, withAddress bool) orderFixture {
	t.Helper()
	ctx := context.Background()
	planID := insertTestBoxPlan(t, pool, "crochet", 1)

	var f orderFixture
	if err := pool.QueryRow(ctx,
		`INSERT INTO customers (email, stripe_customer_id, name) VALUES ($1, $2, 'Test Client') RETURNING id`,
		uniqueID("orders-test")+"@test.invalid", uniqueID("cus_test"),
	).Scan(&f.customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE customer_id = $1`, f.customerID)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE id = $1`, f.customerID)
	})

	line1 := "1 rue de Test"
	if !withAddress {
		line1 = ""
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_payment_intent_id, amount_cents, currency,
			shipping_name, shipping_line1, shipping_postal_code, shipping_city, shipping_country, shipping_phone)
		VALUES ($1, $2, $3, $4, 4590, 'eur', 'Test Client', NULLIF($5, ''), CASE WHEN $5 = '' THEN NULL ELSE '75001' END,
			CASE WHEN $5 = '' THEN NULL ELSE 'Paris' END, CASE WHEN $5 = '' THEN NULL ELSE 'FR' END,
			CASE WHEN $5 = '' THEN NULL ELSE '+33612345678' END)
		RETURNING id
	`, planID, f.customerID, orderType, uniqueID("pi_test"), line1).Scan(&f.orderID); err != nil {
		t.Fatalf("insert order: %v", err)
	}
	return f
}

func serve(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func stubBoxtal(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	prev := newBoxtalClient
	newBoxtalClient = func() (*boxtal.Client, error) { return boxtal.New("ak_test", "sk_test", srv.URL), nil }
	t.Cleanup(func() { newBoxtalClient = prev })

	prevAttempts, prevDelay := labelPollAttempts, labelPollDelay
	labelPollAttempts, labelPollDelay = 3, time.Millisecond
	t.Cleanup(func() { labelPollAttempts, labelPollDelay = prevAttempts, prevDelay })
}

const boxtalPrefix = "/shipping/v3.1/shipping-order"

func boxtalNotReady(w http.ResponseWriter) {
	w.WriteHeader(http.StatusUnprocessableEntity)
	w.Write([]byte(`{"errors":[{"code":"NoShippingDocumentException","message":"not ready"}]}`))
}

func storedShipping(t *testing.T, pool *pgxpool.Pool, orderID int64) (shipment, label, tracking *string) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT shipping_order_id, label_url, tracking_code FROM orders WHERE id = $1`, orderID,
	).Scan(&shipment, &label, &tracking); err != nil {
		t.Fatal(err)
	}
	return
}

func TestOrders_ListAndDetail(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	rec := serve(Orders(), http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var list []orderSummaryJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range list {
		if o.ID == strconv.FormatInt(f.orderID, 10) {
			found = true
			if o.Total.Amount != "45.90" || o.Total.Currency != "EUR" || o.FulfillmentStatus != "UNFULFILLED" || o.FinancialStatus != "PAID" {
				t.Fatalf("unexpected summary: %+v", o)
			}
		}
	}
	if !found {
		t.Fatal("seeded order not listed")
	}

	rec = serve(Orders(), http.MethodGet, "/"+strconv.FormatInt(f.orderID, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}
	var detail orderDetailJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Address == nil || detail.Address.City != "Paris" || len(detail.LineItems) != 1 || detail.Customer.Name != "Test Client" {
		t.Fatalf("unexpected detail: %+v", detail)
	}

	if rec := serve(Orders(), http.MethodGet, "/99999999"); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestOrders_CreateLabel(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	var creates, docCalls atomic.Int32
	var created map[string]any
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
			_ = json.NewDecoder(r.Body).Decode(&created)
			w.Write([]byte(`{"content":{"id":"BX_1","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_1/shipping-document":
			if docCalls.Add(1) < 2 {
				boxtalNotReady(w)
				return
			}
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/1"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_1/tracking":
			w.Write([]byte(`{"content":[{"trackingNumber":"TRK1","packageTrackingUrl":"https://track/1"}]}`))
		default:
			http.NotFound(w, r)
		}
	})

	path := "/" + strconv.FormatInt(f.orderID, 10) + "/label"
	rec := serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("label: %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["ok"] != true || resp["labelUrl"] != "https://label/1" || resp["trackingCode"] != "TRK1" || resp["trackingUrl"] != "https://track/1" {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}
	if docCalls.Load() != 2 {
		t.Fatalf("expected polling to retry once, got %d document calls", docCalls.Load())
	}

	shipment, label, tracking := storedShipping(t, pool, f.orderID)
	if shipment == nil || *shipment != "BX_1" || label == nil || *label != "https://label/1" || tracking == nil || *tracking != "TRK1" {
		t.Fatalf("unexpected stored label: %v %v %v", shipment, label, tracking)
	}

	shipmentBody := created["shipment"].(map[string]any)
	if contact := shipmentBody["toAddress"].(map[string]any)["contact"].(map[string]any); contact["phone"] != "+33612345678" {
		t.Fatalf("unexpected recipient phone: %+v", contact)
	}
	to := shipmentBody["toAddress"].(map[string]any)["location"].(map[string]any)
	from := shipmentBody["fromAddress"].(map[string]any)["location"].(map[string]any)
	if to["city"] != "Paris" || to["countryIsoCode"] != "FR" || from["city"] != "Osny" || created["shippingOfferCode"] != defaultBoxtalOfferCode {
		t.Fatalf("unexpected boxtal request: %+v", created)
	}
	if shipmentBody["externalId"] != "order-"+strconv.FormatInt(f.orderID, 10) {
		t.Fatalf("unexpected externalId: %v", shipmentBody["externalId"])
	}

	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusConflict {
		t.Fatalf("second label: expected 409, got %d", rec.Code)
	}
	if creates.Load() != 1 {
		t.Fatalf("expected a single purchase, got %d", creates.Load())
	}

	rec = serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/shipped")
	if rec.Code != http.StatusOK {
		t.Fatalf("shipped: %d %s", rec.Code, rec.Body.String())
	}
	rec = serve(Orders(), http.MethodGet, "/"+strconv.FormatInt(f.orderID, 10))
	var detail orderDetailJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &detail)
	if detail.FulfillmentStatus != "FULFILLED" || len(detail.Fulfillments) != 1 || detail.Fulfillments[0].TrackingNumber != "TRK1" {
		t.Fatalf("unexpected fulfilled detail: %+v", detail)
	}
}

func TestOrders_CreateLabel_NotReadyThenResumeWithoutSecondPurchase(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	var creates atomic.Int32
	var ready atomic.Bool
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
			w.Write([]byte(`{"content":{"id":"BX_2","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_2/shipping-document":
			if !ready.Load() {
				boxtalNotReady(w)
				return
			}
			w.Write([]byte(`{"content":[{"type":"LABEL","url":"https://label/2"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_2/tracking":
			w.Write([]byte(`{"content":[{"trackingNumber":"TRK2","packageTrackingUrl":"https://track/2"}]}`))
		default:
			http.NotFound(w, r)
		}
	})

	path := "/" + strconv.FormatInt(f.orderID, 10) + "/label"
	rec := serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "en cours de génération") {
		t.Fatalf("expected 409 not ready, got %d %s", rec.Code, rec.Body.String())
	}
	shipment, label, _ := storedShipping(t, pool, f.orderID)
	if shipment == nil || *shipment != "BX_2" || label != nil {
		t.Fatalf("shipping order id must be kept without label: %v %v", shipment, label)
	}

	ready.Store(true)
	rec = serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume: %d %s", rec.Code, rec.Body.String())
	}
	if creates.Load() != 1 {
		t.Fatalf("resume must not buy a second label, got %d purchases", creates.Load())
	}
	_, label, tracking := storedShipping(t, pool, f.orderID)
	if label == nil || *label != "https://label/2" || tracking == nil || *tracking != "TRK2" {
		t.Fatalf("unexpected stored label: %v %v", label, tracking)
	}
}

func TestOrders_CreateLabel_LabelWithoutTrackingStillSucceeds(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			w.Write([]byte(`{"content":{"id":"BX_9","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_9/shipping-document":
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/9"}]}`))
		default:
			boxtalNotReady(w)
		}
	})

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusOK {
		t.Fatalf("label: %d %s", rec.Code, rec.Body.String())
	}
	_, label, tracking := storedShipping(t, pool, f.orderID)
	if label == nil || *label != "https://label/9" || tracking != nil {
		t.Fatalf("unexpected stored values: %v %v", label, tracking)
	}
}

func TestOrders_CreateLabel_NotConfigured(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	prev := newBoxtalClient
	newBoxtalClient = func() (*boxtal.Client, error) { return nil, boxtal.ErrNotConfigured }
	t.Cleanup(func() { newBoxtalClient = prev })

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusConflict || rec.Body.String() != "{\"error\":\"Boxtal non configuré\"}\n" {
		t.Fatalf("expected 409 not configured, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestOrders_CreateLabel_BoxtalFailureLeavesOrderUnchanged(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"errors":[{"code":"Boom","message":"secret upstream detail"}]}`))
	})

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "{\"error\":\"Could not create label\"}\n" {
		t.Fatalf("expected generic message, got %s", body)
	}

	shipment, label, _ := storedShipping(t, pool, f.orderID)
	if shipment != nil || label != nil {
		t.Fatalf("order must be unchanged, got %v %v", shipment, label)
	}
}

func TestOrders_CreateLabel_MissingAddress(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", false)
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) { t.Error("boxtal must not be called") })

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
	}
}

func TestOrders_CreateLabel_MissingPhone(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	if _, err := pool.Exec(context.Background(), `UPDATE orders SET shipping_phone = '  ' WHERE id = $1`, f.orderID); err != nil {
		t.Fatal(err)
	}
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) { t.Error("boxtal must not be called") })

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Téléphone du destinataire manquant") {
		t.Fatalf("expected 409 missing phone, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestOrders_CreateLabel_ConcurrentRaceCancelsDuplicate(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	var cancelled atomic.Value
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			if _, err := pool.Exec(context.Background(),
				`UPDATE orders SET shipping_order_id = 'BX_WINNER' WHERE id = $1`, f.orderID); err != nil {
				t.Errorf("simulate concurrent request: %v", err)
			}
			w.Write([]byte(`{"content":{"id":"BX_DUP","status":"PENDING"}}`))
		case r.Method == http.MethodDelete:
			cancelled.Store(r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected boxtal call: %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d %s", rec.Code, rec.Body.String())
	}
	if got, _ := cancelled.Load().(string); got != boxtalPrefix+"/BX_DUP" {
		t.Fatalf("expected duplicate boxtal order to be cancelled, got %q", got)
	}
	shipment, _, _ := storedShipping(t, pool, f.orderID)
	if shipment == nil || *shipment != "BX_WINNER" {
		t.Fatalf("winner must stay stored, got %v", shipment)
	}
}

func TestCustomers_ListAndDetail(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	rec := serve(Customers(), http.MethodGet, "/"+strconv.FormatInt(f.customerID, 10))
	if rec.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", rec.Code, rec.Body.String())
	}
	var detail customerDetailJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Name != "Test Client" || detail.OrdersCount != 1 || detail.AmountSpent.Amount != "45.90" || len(detail.Orders) != 1 {
		t.Fatalf("unexpected customer: %+v", detail)
	}

	rec = serve(Customers(), http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := serve(Customers(), http.MethodGet, "/99999999"); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestSalesOverview(t *testing.T) {
	pool := checkoutDBPool(t)
	seedPaidOrder(t, pool, "one_off", true)

	rec := serve(Analytics(), http.MethodGet, "/sales?days=7")
	if rec.Code != http.StatusOK {
		t.Fatalf("sales: %d %s", rec.Code, rec.Body.String())
	}
	var out salesOverviewJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Orders < 1 || out.OneOffRevenue < 45.9 || len(out.RevenueByDay) != 8 || len(out.TopProducts) < 1 {
		t.Fatalf("unexpected sales overview: %+v", out)
	}
}

func TestStripeWebhook_CheckoutCompleted_StoresAmountAndShipping(t *testing.T) {
	pool := checkoutDBPool(t)
	planID := insertTestBoxPlan(t, pool, "tricot", 1)
	cus := uniqueID("cus_wh")
	pi := uniqueID("pi_wh")
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, pi)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE stripe_customer_id = $1`, cus)
	})

	rec := postWebhook(t, eventEnvelope(uniqueID("evt"), "checkout.session.completed", map[string]any{
		"id": "cs_1", "mode": "payment", "customer": cus, "payment_intent": pi,
		"amount_total": 3900, "currency": "eur",
		"customer_details": map[string]any{"email": uniqueID("wh") + "@test.invalid", "name": "Jeanne", "phone": "+33611223344"},
		"metadata":         map[string]any{"box_plan_id": strconv.FormatInt(planID, 10)},
		"collected_information": map[string]any{"shipping_details": map[string]any{
			"name":    "Jeanne D",
			"address": map[string]any{"line1": "5 rue X", "postal_code": "31000", "city": "Toulouse", "country": "FR"},
		}},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body.String())
	}

	var cents int
	var cur, city string
	var phone *string
	if err := pool.QueryRow(context.Background(),
		`SELECT amount_cents, currency, shipping_city, shipping_phone FROM orders WHERE stripe_payment_intent_id = $1`, pi,
	).Scan(&cents, &cur, &city, &phone); err != nil {
		t.Fatal(err)
	}
	if cents != 3900 || cur != "eur" || city != "Toulouse" || phone == nil || *phone != "+33611223344" {
		t.Fatalf("unexpected order: %d %s %s %v", cents, cur, city, phone)
	}
}

func TestOrders_CreateLabel_SecondPostFillsMissingTracking(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	var creates atomic.Int32
	var trackingReady atomic.Bool
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
			w.Write([]byte(`{"content":{"id":"BX_T","status":"PENDING"}}`))
		case r.URL.Path == boxtalPrefix+"/BX_T/shipping-document":
			w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/t"}]}`))
		case r.URL.Path == boxtalPrefix+"/BX_T/tracking":
			if !trackingReady.Load() {
				boxtalNotReady(w)
				return
			}
			w.Write([]byte(`{"content":[{"trackingNumber":"TRKT","packageTrackingUrl":"https://track/t"}]}`))
		default:
			http.NotFound(w, r)
		}
	})

	path := "/" + strconv.FormatInt(f.orderID, 10) + "/label"
	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusOK {
		t.Fatalf("label: %d %s", rec.Code, rec.Body.String())
	}
	_, _, tracking := storedShipping(t, pool, f.orderID)
	if tracking != nil {
		t.Fatalf("tracking must be empty, got %v", *tracking)
	}

	rec := serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("still missing tracking must answer 200, got %d %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["labelUrl"] != "https://label/t" || resp["trackingCode"] != "" {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}

	trackingReady.Store(true)
	rec = serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("refetch: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["labelUrl"] != "https://label/t" || resp["trackingCode"] != "TRKT" || resp["trackingUrl"] != "https://track/t" {
		t.Fatalf("unexpected response: %s", rec.Body.String())
	}
	_, _, tracking = storedShipping(t, pool, f.orderID)
	if tracking == nil || *tracking != "TRKT" {
		t.Fatalf("tracking not stored: %v", tracking)
	}

	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusConflict {
		t.Fatalf("label and tracking stored: expected 409, got %d", rec.Code)
	}
	if creates.Load() != 1 {
		t.Fatalf("expected a single purchase, got %d", creates.Load())
	}
}

func TestOrders_CreateLabel_CancelledBoxtalOrderIsReset(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)

	var creates atomic.Int32
	stubBoxtal(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == boxtalPrefix:
			creates.Add(1)
			w.Write([]byte(`{"content":{"id":"BX_C","status":"PENDING"}}`))
		case r.Method == http.MethodGet && r.URL.Path == boxtalPrefix+"/BX_C":
			w.Write([]byte(`{"content":{"id":"BX_C","status":"CANCELLED"}}`))
		case strings.HasPrefix(r.URL.Path, boxtalPrefix+"/BX_C/"):
			boxtalNotReady(w)
		default:
			http.NotFound(w, r)
		}
	})

	path := "/" + strconv.FormatInt(f.orderID, 10) + "/label"
	rec := serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "Commande Boxtal annulée, relancez la création de l'étiquette") {
		t.Fatalf("expected cancelled 409, got %d %s", rec.Code, rec.Body.String())
	}
	shipment, label, _ := storedShipping(t, pool, f.orderID)
	if shipment != nil || label != nil {
		t.Fatalf("shipping order id must be cleared: %v %v", shipment, label)
	}

	serve(Orders(), http.MethodPost, path)
	if creates.Load() != 2 {
		t.Fatalf("expected a new purchase after reset, got %d", creates.Load())
	}
}

func TestRecipientAddress_SingleTokenName(t *testing.T) {
	a := recipientAddress("Madonna", "1 rue", "", "75001", "Paris", "FR", "", "")
	if a.Contact.FirstName != "Madonna" || a.Contact.LastName != "Madonna" {
		t.Fatalf("unexpected contact: %+v", a.Contact)
	}
	a = recipientAddress("Jean Dupont", "1 rue", "", "75001", "Paris", "FR", "", "+33612345678")
	if a.Contact.FirstName != "Jean" || a.Contact.LastName != "Dupont" || a.Contact.Phone != "+33612345678" {
		t.Fatalf("unexpected contact: %+v", a.Contact)
	}
}
