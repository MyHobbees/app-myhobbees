package stripe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestFromEnv_NotConfigured(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "")
	if _, err := FromEnv(); err != ErrNotConfigured {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
}

func TestFromEnv_APIBaseOverride(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_abc")
	t.Setenv("STRIPE_API_BASE", "http://localhost:1234/")
	c, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if c.baseURL != "http://localhost:1234" {
		t.Fatalf("unexpected base url: %s", c.baseURL)
	}
	t.Setenv("STRIPE_API_BASE", "")
	c, _ = FromEnv()
	if c.baseURL != "https://api.stripe.com" {
		t.Fatalf("unexpected default base url: %s", c.baseURL)
	}
}

func TestClient_CatalogueCalls(t *testing.T) {
	var got []string
	var prices []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		got = append(got, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/v1/prices" {
			prices = append(prices, r.PostForm)
		}
		_, _ = w.Write([]byte(`{"id":"obj_1"}`))
	}))
	defer srv.Close()
	client := &Client{secretKey: "sk_test_abc", baseURL: srv.URL, http: srv.Client()}
	ctx := context.Background()

	if id, err := client.CreateProduct(ctx, "Box"); err != nil || id != "obj_1" {
		t.Fatalf("CreateProduct: %q %v", id, err)
	}
	if err := client.UpdateProductName(ctx, "prod_1", "Box 2"); err != nil {
		t.Fatalf("UpdateProductName: %v", err)
	}
	if _, err := client.CreatePrice(ctx, "prod_1", 2990, false); err != nil {
		t.Fatalf("CreatePrice one-time: %v", err)
	}
	if _, err := client.CreatePrice(ctx, "prod_1", 3490, true); err != nil {
		t.Fatalf("CreatePrice recurring: %v", err)
	}
	if err := client.ArchivePrice(ctx, "price_1"); err != nil {
		t.Fatalf("ArchivePrice: %v", err)
	}

	want := []string{"POST /v1/products", "POST /v1/products/prod_1", "POST /v1/prices", "POST /v1/prices", "POST /v1/prices/price_1"}
	if len(got) != len(want) {
		t.Fatalf("calls: got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("call %d: got %s want %s", i, got[i], want[i])
		}
	}
	if prices[0].Get("recurring[interval]") != "" || prices[1].Get("recurring[interval]") != "month" {
		t.Fatalf("unexpected recurring params: %v", prices)
	}
}

func TestClient_CreateCheckoutSession(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = r.ParseForm()
		gotBody = r.Form.Encode()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_123","url":"https://checkout.stripe.com/c/pay/cs_test_123"}`))
	}))
	defer srv.Close()

	client := &Client{secretKey: "sk_test_abc", baseURL: srv.URL, http: srv.Client()}

	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("line_items[0][price]", "price_123")
	form.Set("line_items[0][quantity]", "1")

	session, err := client.CreateCheckoutSession(context.Background(), form)
	if err != nil {
		t.Fatalf("CreateCheckoutSession: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("expected POST, got %s", gotMethod)
	}
	if gotPath != "/v1/checkout/sessions" {
		t.Fatalf("unexpected path: %s", gotPath)
	}
	if gotAuth != "Bearer sk_test_abc" {
		t.Fatalf("unexpected Authorization header: %s", gotAuth)
	}
	if gotBody != form.Encode() {
		t.Fatalf("unexpected form body: %s", gotBody)
	}
	if session.ID != "cs_test_123" || session.URL != "https://checkout.stripe.com/c/pay/cs_test_123" {
		t.Fatalf("unexpected session: %+v", session)
	}
}

func TestClient_GetSubscription(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/subscriptions/sub_123" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "sub_123",
			"customer": "cus_123",
			"status": "active",
			"items": {"data": [{"current_period_end": 1700000000}]}
		}`))
	}))
	defer srv.Close()

	client := &Client{secretKey: "sk_test_abc", baseURL: srv.URL, http: srv.Client()}

	sub, err := client.GetSubscription(context.Background(), "sub_123")
	if err != nil {
		t.Fatalf("GetSubscription: %v", err)
	}
	if sub.ID != "sub_123" || sub.Status != "active" {
		t.Fatalf("unexpected subscription: %+v", sub)
	}
	if len(sub.Items.Data) != 1 || sub.Items.Data[0].CurrentPeriodEnd != 1700000000 {
		t.Fatalf("unexpected items: %+v", sub.Items)
	}
}

func TestClient_ErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"No such price: 'bad'"}}`))
	}))
	defer srv.Close()

	client := &Client{secretKey: "sk_test_abc", baseURL: srv.URL, http: srv.Client()}

	_, err := client.CreateCheckoutSession(context.Background(), url.Values{})
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := err.Error(); got != "stripe responded with status 400: No such price: 'bad'" {
		t.Fatalf("unexpected error message: %s", got)
	}
}
