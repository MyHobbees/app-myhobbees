package boxtal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFromEnv_NotConfigured(t *testing.T) {
	t.Setenv("BOXTAL_ACCESS_KEY", "")
	t.Setenv("BOXTAL_SECRET_KEY", "")
	if _, err := FromEnv(); err != ErrNotConfigured {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
	t.Setenv("BOXTAL_ACCESS_KEY", "ak")
	if _, err := FromEnv(); err != ErrNotConfigured {
		t.Fatalf("expected ErrNotConfigured with only one key, got %v", err)
	}
}

func TestFromEnv_SandboxByDefault(t *testing.T) {
	t.Setenv("BOXTAL_ACCESS_KEY", "ak")
	t.Setenv("BOXTAL_SECRET_KEY", "sk")

	t.Setenv("BOXTAL_ENV", "")
	c, err := FromEnv()
	if err != nil || c.baseURL != sandboxBaseURL {
		t.Fatalf("expected sandbox, got %v (%v)", c, err)
	}
	t.Setenv("BOXTAL_ENV", "production")
	c, err = FromEnv()
	if err != nil || c.baseURL != productionBaseURL {
		t.Fatalf("expected production, got %v (%v)", c, err)
	}
}

func TestClient_CreateShippingOrder(t *testing.T) {
	var body map[string]any
	var user, pass string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ = r.BasicAuth()
		if r.Method != http.MethodPost || r.URL.Path != "/shipping/v3.1/shipping-order" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"content":{"id":"ORD-1","status":"PENDING"}}`))
	}))
	defer srv.Close()

	c := New("ak", "sk", srv.URL)
	order, err := c.CreateShippingOrder(context.Background(), OrderRequest{
		OfferCode:  "POFR-ColissimoAccess",
		From:       Address{Type: "BUSINESS", Location: Location{City: "Osny"}},
		To:         Address{Type: "RESIDENTIAL", Location: Location{City: "Paris"}},
		Parcel:     Parcel{Weight: 0.9, Length: 30, Width: 23, Height: 10},
		ExternalID: "order-7",
	})
	if err != nil {
		t.Fatalf("CreateShippingOrder: %v", err)
	}
	if order.ID != "ORD-1" || order.Status != "PENDING" {
		t.Fatalf("unexpected order: %+v", order)
	}
	if user != "ak" || pass != "sk" {
		t.Fatalf("unexpected basic auth: %q %q", user, pass)
	}
	if body["shippingOfferCode"] != "POFR-ColissimoAccess" || body["labelType"] != "PDF_A4" {
		t.Fatalf("unexpected body: %+v", body)
	}
	shipment := body["shipment"].(map[string]any)
	pkgs := shipment["packages"].([]any)
	if shipment["externalId"] != "order-7" || len(pkgs) != 1 || pkgs[0].(map[string]any)["weight"] != 0.9 {
		t.Fatalf("unexpected shipment: %+v", shipment)
	}
	if id := pkgs[0].(map[string]any)["content"].(map[string]any)["id"]; id != "content:v1:30100" {
		t.Fatalf("content id %v, the sandbox only accepts DOCUMENT, MERCHANDISE or content:v1:<n>", id)
	}
}

func TestClient_CreateShippingOrder_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":[{"code":"InvalidOffer","message":"bad offer"}]}`))
	}))
	defer srv.Close()

	_, err := New("ak", "sk", srv.URL).CreateShippingOrder(context.Background(), OrderRequest{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 400 || apiErr.Code != "InvalidOffer" || apiErr.Message != "bad offer" {
		t.Fatalf("unexpected error: %v", err)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"content":{}}`))
	}))
	defer empty.Close()
	if _, err := New("ak", "sk", empty.URL).CreateShippingOrder(context.Background(), OrderRequest{}); err == nil {
		t.Fatal("expected error for missing order id")
	}
}

func TestClient_ShippingDocumentsAndTracking(t *testing.T) {
	ready := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/shipping/v3.1/shipping-order/ORD-1/shipping-document":
			if !ready {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"errors":[{"code":"NoShippingDocumentException","message":"none"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"content":[{"type":"LABEL","format":"PDF_A4","url":"https://label/1"}]}`))
		case "/shipping/v3.1/shipping-order/ORD-1/tracking":
			if !ready {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"errors":[{"code":"UnexpectedException","message":"none"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"content":[{"trackingNumber":"TRK1","packageTrackingUrl":"https://track/1"}]}`))
		case "/shipping/v3.1/shipping-order/ORD-500/shipping-document":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`boom`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New("ak", "sk", srv.URL)
	ctx := context.Background()

	docs, err := c.ShippingDocuments(ctx, "ORD-1")
	if err != nil || len(docs) != 0 {
		t.Fatalf("not ready must be empty without error: %v %v", docs, err)
	}
	tracking, err := c.Tracking(ctx, "ORD-1")
	if err != nil || len(tracking) != 0 {
		t.Fatalf("not ready must be empty without error: %v %v", tracking, err)
	}

	ready = true
	docs, err = c.ShippingDocuments(ctx, "ORD-1")
	if err != nil || LabelURL(docs) != "https://label/1" {
		t.Fatalf("unexpected docs: %v %v", docs, err)
	}
	tracking, err = c.Tracking(ctx, "ORD-1")
	first, ok := FirstTracking(tracking)
	if err != nil || !ok || first.TrackingNumber != "TRK1" || first.PackageTrackingURL != "https://track/1" {
		t.Fatalf("unexpected tracking: %v %v", tracking, err)
	}

	if _, err := c.ShippingDocuments(ctx, "ORD-500"); err == nil {
		t.Fatal("expected error for upstream 500")
	}
}

func TestClient_CancelShippingOrder(t *testing.T) {
	var method, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	if err := New("ak", "sk", srv.URL).CancelShippingOrder(context.Background(), "ORD-1"); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodDelete || path != "/shipping/v3.1/shipping-order/ORD-1" {
		t.Fatalf("unexpected request: %s %s", method, path)
	}
}

func TestHelpers_EmptyResults(t *testing.T) {
	if LabelURL([]Document{{Type: "INVOICE", URL: "x"}}) != "" {
		t.Fatal("expected no label")
	}
	if _, ok := FirstTracking([]Tracking{{}}); ok {
		t.Fatal("expected no tracking")
	}
}

func TestClient_GetShippingOrder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/shipping/v3.1/shipping-order/ORD-1" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"content":{"id":"ORD-1","status":"CANCELLED"}}`))
	}))
	defer srv.Close()

	c := New("ak", "sk", srv.URL)
	order, err := c.GetShippingOrder(context.Background(), "ORD-1")
	if err != nil || order.ID != "ORD-1" || order.Status != "CANCELLED" {
		t.Fatalf("unexpected order: %+v %v", order, err)
	}
	if _, err := c.GetShippingOrder(context.Background(), "ORD-2"); err == nil {
		t.Fatal("expected error for unknown order")
	}
}
