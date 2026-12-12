package easypost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFromEnv_NotConfigured(t *testing.T) {
	t.Setenv("EASYPOST_API_KEY", "")
	if _, err := FromEnv(); err != ErrNotConfigured {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
}

func TestLowestRate(t *testing.T) {
	rate, err := LowestRate([]Rate{{ID: "a", Rate: "9.50"}, {ID: "b", Rate: "4.20"}, {ID: "c", Rate: "x"}})
	if err != nil || rate.ID != "b" {
		t.Fatalf("expected b, got %+v (%v)", rate, err)
	}
	if _, err := LowestRate(nil); err != ErrNoRates {
		t.Fatalf("expected ErrNoRates, got %v", err)
	}
}

func TestClient_BuyLowestRate(t *testing.T) {
	var buyBody map[string]map[string]string
	var user string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ = r.BasicAuth()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/shipments":
			_, _ = w.Write([]byte(`{"id":"shp_1","rates":[{"id":"rate_hi","rate":"12.00"},{"id":"rate_lo","rate":"5.00"}]}`))
		case "/v2/shipments/shp_1/buy":
			_ = json.NewDecoder(r.Body).Decode(&buyBody)
			_, _ = w.Write([]byte(`{"id":"shp_1","tracking_code":"TRK123","postage_label":{"label_url":"https://label"},"tracker":{"public_url":"https://track"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := &Client{apiKey: "EZTK_test", baseURL: srv.URL, http: srv.Client()}
	ship, err := client.BuyLowestRate(context.Background(), Address{Street1: "1 rue"}, Address{Street1: "2 rue"}, Parcel{Length: 10, Width: 10, Height: 5, Weight: 16})
	if err != nil {
		t.Fatalf("BuyLowestRate: %v", err)
	}
	if user != "EZTK_test" {
		t.Fatalf("unexpected basic auth user: %q", user)
	}
	if buyBody["rate"]["id"] != "rate_lo" {
		t.Fatalf("expected lowest rate bought, got %+v", buyBody)
	}
	if ship.ID != "shp_1" || ship.TrackingCode != "TRK123" || ship.LabelURL() != "https://label" || ship.TrackingURL() != "https://track" {
		t.Fatalf("unexpected shipment: %+v", ship)
	}
}

func TestClient_ErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"code":"ADDRESS.VERIFY.FAILURE","message":"bad address"}}`))
	}))
	defer srv.Close()

	client := &Client{apiKey: "k", baseURL: srv.URL, http: srv.Client()}
	if _, err := client.CreateShipment(context.Background(), Address{}, Address{}, Parcel{}); err == nil {
		t.Fatal("expected error")
	}
}
