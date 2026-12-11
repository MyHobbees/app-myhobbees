package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/easypost"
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
			shipping_name, shipping_line1, shipping_postal_code, shipping_city, shipping_country)
		VALUES ($1, $2, $3, $4, 4590, 'eur', 'Test Client', NULLIF($5, ''), CASE WHEN $5 = '' THEN NULL ELSE '75001' END,
			CASE WHEN $5 = '' THEN NULL ELSE 'Paris' END, CASE WHEN $5 = '' THEN NULL ELSE 'FR' END)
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

func stubEasyPost(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	prev := newEasyPostClient
	newEasyPostClient = func() (*easypost.Client, error) { return easypost.New("EZTK_test", srv.URL), nil }
	t.Cleanup(func() { newEasyPostClient = prev })
	t.Setenv("EASYPOST_FROM_ADDRESS", `{"name":"MyHobbees","street1":"10 rue Source","city":"Lyon","zip":"69001","country":"FR"}`)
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
	stubEasyPost(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/shipments":
			w.Write([]byte(`{"id":"shp_1","rates":[{"id":"rate_1","rate":"5.00"}]}`))
		case "/v2/shipments/shp_1/buy":
			w.Write([]byte(`{"id":"shp_1","tracking_code":"TRK1","postage_label":{"label_url":"https://label/1"},"tracker":{"public_url":"https://track/1"}}`))
		default:
			http.NotFound(w, r)
		}
	})

	path := "/" + strconv.FormatInt(f.orderID, 10) + "/label"
	rec := serve(Orders(), http.MethodPost, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("label: %d %s", rec.Code, rec.Body.String())
	}

	var label, tracking, shipment string
	if err := pool.QueryRow(context.Background(),
		`SELECT label_url, tracking_code, easypost_shipment_id FROM orders WHERE id = $1`, f.orderID,
	).Scan(&label, &tracking, &shipment); err != nil {
		t.Fatal(err)
	}
	if label != "https://label/1" || tracking != "TRK1" || shipment != "shp_1" {
		t.Fatalf("unexpected stored label: %s %s %s", label, tracking, shipment)
	}

	if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusConflict {
		t.Fatalf("second label: expected 409, got %d", rec.Code)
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

func TestOrders_CreateLabel_EasyPostFailureLeavesOrderUnchanged(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	stubEasyPost(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"message":"secret upstream detail"}}`))
	})

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "{\"error\":\"Could not create label\"}\n" {
		t.Fatalf("expected generic message, got %s", body)
	}

	var shipment *string
	if err := pool.QueryRow(context.Background(), `SELECT easypost_shipment_id FROM orders WHERE id = $1`, f.orderID).Scan(&shipment); err != nil {
		t.Fatal(err)
	}
	if shipment != nil {
		t.Fatalf("order must be unchanged, got shipment %s", *shipment)
	}
}

func TestOrders_CreateLabel_MissingAddress(t *testing.T) {
	pool := checkoutDBPool(t)
	f := seedPaidOrder(t, pool, "one_off", false)
	stubEasyPost(t, func(w http.ResponseWriter, r *http.Request) { t.Error("easypost must not be called") })

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/label")
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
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
		"customer_details": map[string]any{"email": uniqueID("wh") + "@test.invalid", "name": "Jeanne"},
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
	if err := pool.QueryRow(context.Background(),
		`SELECT amount_cents, currency, shipping_city FROM orders WHERE stripe_payment_intent_id = $1`, pi,
	).Scan(&cents, &cur, &city); err != nil {
		t.Fatal(err)
	}
	if cents != 3900 || cur != "eur" || city != "Toulouse" {
		t.Fatalf("unexpected order: %d %s %s", cents, cur, city)
	}
}
