package routes

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/auth"
)

type fakePromoStripe struct {
	mu          sync.Mutex
	calls       []fakeStripeCall
	version     []string
	failing     string
	failMessage string
	paged       bool
}

func newFakePromoStripe(t *testing.T) *fakePromoStripe {
	t.Helper()
	f := &fakePromoStripe{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, fakeStripeCall{Method: r.Method, Path: r.URL.Path, Form: r.Form})
		f.version = append(f.version, r.Header.Get("Stripe-Version"))
		w.Header().Set("Content-Type", "application/json")
		if f.failing != "" && strings.HasSuffix(r.URL.Path, f.failing) {
			w.WriteHeader(http.StatusBadRequest)
			message := f.failMessage
			if message == "" {
				message = "An active promotion code with this code already exists."
			}
			_, _ = w.Write([]byte(`{"error":{"message":"` + message + `"}}`))
			return
		}
		if f.paged && r.URL.Path == "/v1/promotion_codes" && r.Method == http.MethodGet {
			if r.URL.Query().Get("starting_after") == "" {
				_, _ = w.Write([]byte(`{"data":[{"id":"promo_a","code":"A","active":true,"promotion":{"coupon":{"id":"c"}}}],"has_more":true}`))
			} else {
				_, _ = w.Write([]byte(`{"data":[{"id":"promo_b","code":"B","active":true,"promotion":{"coupon":{"id":"c"}}}],"has_more":false}`))
			}
			return
		}
		switch {
		case r.URL.Path == "/v1/coupons" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":"cpn_1"}`))
		case r.URL.Path == "/v1/promotion_codes" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":"promo_1","code":"SUMMER10","active":true,"times_redeemed":0,"created":1700000000,"max_redemptions":5,"expires_at":1900000000,"promotion":{"type":"coupon","coupon":{"id":"cpn_1","percent_off":10}}}`))
		case r.URL.Path == "/v1/promotion_codes":
			_, _ = w.Write([]byte(`{"data":[{"id":"promo_1","code":"SUMMER10","active":true,"times_redeemed":2,"created":1700000000,"expires_at":null,"max_redemptions":null,"promotion":{"type":"coupon","coupon":{"id":"cpn_1","amount_off":500,"currency":"eur"}}}]}`))
		case strings.HasPrefix(r.URL.Path, "/v1/promotion_codes/"):
			_, _ = w.Write([]byte(`{"id":"promo_1","code":"SUMMER10","active":false,"times_redeemed":2,"created":1700000000,"promotion":{"type":"coupon","coupon":{"id":"cpn_1","percent_off":10}}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_fake")
	t.Setenv("STRIPE_API_BASE", srv.URL)
	return f
}

func (f *fakePromoStripe) find(method, path string) *fakeStripeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.calls {
		if f.calls[i].Method == method && f.calls[i].Path == path {
			return &f.calls[i]
		}
	}
	return nil
}

func promoServer(t *testing.T) *httptest.Server {
	t.Helper()
	t.Setenv("JWT_SECRET", adminsTestJWTSecret)
	r := chi.NewRouter()
	r.Use(auth.Middleware)
	r.Mount("/promo-codes", PromoCodes())
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

func TestPromoCodes_RequiresAuth(t *testing.T) {
	srv := promoServer(t)
	res := doJSON(t, http.MethodGet, srv.URL+"/promo-codes", "", nil)
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", res.StatusCode)
	}
}

func TestPromoCodes_NotConfigured(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "")
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)
	res := doJSON(t, http.MethodGet, srv.URL+"/promo-codes", token, nil)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409, got %d", res.StatusCode)
	}
}

func TestPromoCodes_CreatePercent(t *testing.T) {
	fake := newFakePromoStripe(t)
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)
	expires := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)

	res := doJSON(t, http.MethodPost, srv.URL+"/promo-codes", token, map[string]any{
		"code": " summer10 ", "percent_off": 10, "max_redemptions": 5, "expires_at": expires,
	})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", res.StatusCode)
	}
	got := decodeJSON[promoCodeJSON](t, res)
	if got.ID != "promo_1" || got.PercentOff == nil || *got.PercentOff != 10 || got.ExpiresAt == nil {
		t.Fatalf("unexpected body: %+v", got)
	}

	coupon := fake.find(http.MethodPost, "/v1/coupons")
	if coupon == nil || coupon.Form.Get("percent_off") != "10" || coupon.Form.Has("amount_off") || coupon.Form.Get("duration") != "once" {
		t.Fatalf("unexpected coupon call: %+v", coupon)
	}
	promo := fake.find(http.MethodPost, "/v1/promotion_codes")
	if promo == nil {
		t.Fatalf("promotion code not created")
	}
	want := url.Values{"promotion[type]": {"coupon"}, "promotion[coupon]": {"cpn_1"}, "code": {"SUMMER10"}, "max_redemptions": {"5"}}
	for k, v := range want {
		if promo.Form.Get(k) != v[0] {
			t.Fatalf("%s = %q, want %q", k, promo.Form.Get(k), v[0])
		}
	}
	if promo.Form.Get("expires_at") == "" {
		t.Fatalf("expires_at missing: %v", promo.Form)
	}
	if fake.version[0] != "2025-09-30.clover" {
		t.Fatalf("Stripe-Version = %q", fake.version[0])
	}
}

func TestPromoCodes_CreateAmount(t *testing.T) {
	fake := newFakePromoStripe(t)
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/promo-codes", token, map[string]any{"code": "WELCOME5", "amount_off_cents": 500})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", res.StatusCode)
	}
	coupon := fake.find(http.MethodPost, "/v1/coupons")
	if coupon.Form.Get("amount_off") != "500" || coupon.Form.Get("currency") != "eur" || coupon.Form.Has("percent_off") {
		t.Fatalf("unexpected coupon form: %v", coupon.Form)
	}
}

func TestPromoCodes_CreateValidation(t *testing.T) {
	fake := newFakePromoStripe(t)
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)

	cases := map[string]map[string]any{
		"empty code":       {"code": "", "percent_off": 10},
		"bad chars":        {"code": "A B!", "percent_off": 10},
		"neither":          {"code": "ABC"},
		"both":             {"code": "ABC", "percent_off": 10, "amount_off_cents": 500},
		"percent over":     {"code": "ABC", "percent_off": 101},
		"percent zero":     {"code": "ABC", "percent_off": 0},
		"percent decimals": {"code": "ABC", "percent_off": 12.345},
		"negative amount":  {"code": "ABC", "amount_off_cents": -5},
		"zero redemption":  {"code": "ABC", "percent_off": 10, "max_redemptions": 0},
		"bad date":         {"code": "ABC", "percent_off": 10, "expires_at": "tomorrow"},
		"past date":        {"code": "ABC", "percent_off": 10, "expires_at": past},
	}
	for name, body := range cases {
		res := doJSON(t, http.MethodPost, srv.URL+"/promo-codes", token, body)
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d", name, res.StatusCode)
		}
	}
	if len(fake.calls) != 0 {
		t.Fatalf("validation failures must not reach Stripe: %v", fake.calls)
	}
}

func TestPromoCodes_CreateStripeFailureCleansCoupon(t *testing.T) {
	fake := newFakePromoStripe(t)
	fake.failing = "/promotion_codes"
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/promo-codes", token, map[string]any{"code": "DUP", "percent_off": 10})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for a duplicate code, got %d", res.StatusCode)
	}
	if fake.find(http.MethodDelete, "/v1/coupons/cpn_1") == nil {
		t.Fatalf("orphan coupon must be deleted")
	}
}

func TestPromoCodes_CreateOtherStripeFailureIs502(t *testing.T) {
	fake := newFakePromoStripe(t)
	fake.failing = "/coupons"
	fake.failMessage = "Invalid API Key provided"
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/promo-codes", token, map[string]any{"code": "ABC", "percent_off": 10})
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", res.StatusCode)
	}
}

func TestPromoCodes_CreateAcceptsTwoDecimals(t *testing.T) {
	newFakePromoStripe(t)
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/promo-codes", token, map[string]any{"code": "ABC", "percent_off": 12.34})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", res.StatusCode)
	}
}

func TestPromoCodes_ListPaginates(t *testing.T) {
	fake := newFakePromoStripe(t)
	fake.paged = true
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodGet, srv.URL+"/promo-codes", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	got := decodeJSON[[]promoCodeJSON](t, res)
	if len(got) != 2 || got[0].ID != "promo_a" || got[1].ID != "promo_b" {
		t.Fatalf("unexpected list: %+v", got)
	}
	if len(fake.calls) != 2 || fake.calls[1].Form.Get("starting_after") != "promo_a" {
		t.Fatalf("second page must start after promo_a: %+v", fake.calls)
	}
}

func TestPromoCodes_List(t *testing.T) {
	newFakePromoStripe(t)
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodGet, srv.URL+"/promo-codes", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	got := decodeJSON[[]promoCodeJSON](t, res)
	if len(got) != 1 || got[0].AmountOffCents == nil || *got[0].AmountOffCents != 500 || got[0].TimesRedeemed != 2 || got[0].ExpiresAt != nil {
		t.Fatalf("unexpected list: %+v", got)
	}
}

func TestPromoCodes_Disable(t *testing.T) {
	fake := newFakePromoStripe(t)
	srv := promoServer(t)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodDelete, srv.URL+"/promo-codes/promo_1", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	if got := decodeJSON[promoCodeJSON](t, res); got.Active {
		t.Fatalf("code must be inactive: %+v", got)
	}
	call := fake.find(http.MethodPost, "/v1/promotion_codes/promo_1")
	if call == nil || call.Form.Get("active") != "false" {
		t.Fatalf("unexpected disable call: %+v", call)
	}
}
