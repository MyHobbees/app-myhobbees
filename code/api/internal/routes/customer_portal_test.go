package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/jwt"
	"github.com/myhobbees/api/internal/mail"
)

type portalStripe struct {
	srv   *httptest.Server
	mu    sync.Mutex
	forms []url.Values
	fail  atomic.Bool
}

func newPortalStripe(t *testing.T) *portalStripe {
	t.Helper()
	ps := &portalStripe{}
	ps.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/billing_portal/sessions" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if ps.fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"boom"}}`))
			return
		}
		_ = r.ParseForm()
		ps.mu.Lock()
		ps.forms = append(ps.forms, r.PostForm)
		ps.mu.Unlock()
		_, _ = w.Write([]byte(`{"id":"bps_1","url":"https://billing.stripe.test/p/session_1"}`))
	}))
	t.Cleanup(ps.srv.Close)
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_portal")
	t.Setenv("STRIPE_API_BASE", ps.srv.URL)
	return ps
}

func (p *portalStripe) calls() []url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]url.Values(nil), p.forms...)
}

func seedPortalCustomer(t *testing.T, e *appAuthEnv, withSubscription bool) (customerID int64, email, stripeID string) {
	t.Helper()
	ctx := context.Background()
	n := appAuthSeq.Add(1)
	email = "portal" + time.Now().Format("150405.000000") + "-" + strings.Repeat("x", int(n%5)) + "@test.fr"
	stripeID = "cus_portal_" + email
	if err := e.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id, name) VALUES ($1, $2, 'Portal Test') RETURNING id`, email, stripeID).Scan(&customerID); err != nil {
		t.Fatalf("customer: %v", err)
	}
	var planID int64
	if withSubscription {
		if err := e.pool.QueryRow(ctx, `
			INSERT INTO subscription_plans (name, frequency, price_cents, stripe_product_id, stripe_price_id, kind)
			VALUES ('Portal test plan', 'monthly', 1990, 'prod_portal', 'price_portal', 'app_only') RETURNING id`).Scan(&planID); err != nil {
			t.Fatalf("plan: %v", err)
		}
		if _, err := e.pool.Exec(ctx, `
			INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, current_period_end)
			VALUES ($1, $2, $3, 'active', NOW() + INTERVAL '30 days')`, customerID, planID, "sub_portal_"+email); err != nil {
			t.Fatalf("subscription: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(ctx, `DELETE FROM app_users WHERE customer_id = $1`, customerID)
		_, _ = e.pool.Exec(ctx, `DELETE FROM subscriptions WHERE customer_id = $1`, customerID)
		_, _ = e.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
		if planID != 0 {
			_, _ = e.pool.Exec(ctx, `DELETE FROM subscription_plans WHERE id = $1`, planID)
		}
		_, _ = e.pool.Exec(ctx, `DELETE FROM email_log WHERE kind = $1 AND ref = $2`, emailKindPortalLink, customerRef(customerID))
	})
	return customerID, email, stripeID
}

func customerRef(id int64) string { return strconv.FormatInt(id, 10) }

func portalToken(t *testing.T, stripeID, email string, ttl time.Duration) string {
	t.Helper()
	tok, err := jwt.Sign(appAuthJWTSecret, stripeID, email, false, portalAudience, ttl)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return tok
}

func portalEnv(t *testing.T) *appAuthEnv {
	e := newAppAuthEnv(t)
	t.Setenv("WWW_SHOP_BASE_URL", "https://shop.test")
	prev := CustomerPortalMinDuration
	CustomerPortalMinDuration = 0
	t.Cleanup(func() { CustomerPortalMinDuration = prev })
	router := chi.NewRouter()
	router.Post("/v1/customer-portal/request", CustomerPortalRequest)
	router.Post("/v1/customer-portal/session", CustomerPortalSession)
	router.Group(func(r chi.Router) {
		r.Use(auth.AppMiddleware)
		r.Mount("/v1/app", App())
	})
	e.srv = httptest.NewServer(router)
	t.Cleanup(e.srv.Close)
	return e
}

func tokenFromMail(t *testing.T, msg mail.Message) string {
	t.Helper()
	i := strings.Index(msg.Text, "https://shop.test/gerer-mon-abonnement?token=")
	if i < 0 {
		t.Fatalf("no portal link in mail: %s", msg.Text)
	}
	rest := msg.Text[i+len("https://shop.test/gerer-mon-abonnement?token="):]
	return strings.Fields(rest)[0]
}

func TestCustomerPortalRequest_SendsLinkAndSessionIsSingleUse(t *testing.T) {
	e := portalEnv(t)
	ps := newPortalStripe(t)
	_, email, _ := seedPortalCustomer(t, e, true)

	code, out := e.post("/v1/customer-portal/request", "", map[string]string{"email": "  " + strings.ToUpper(email) + " "})
	if code != http.StatusOK || out["message"] != msgPortalRequested {
		t.Fatalf("request = %d %v", code, out)
	}
	sent := e.mail.Sent()
	if len(sent) != 1 || sent[0].To != email {
		t.Fatalf("expected one mail to %s, got %+v", email, sent)
	}
	token := tokenFromMail(t, sent[0])

	code, out = e.post("/v1/customer-portal/session", "", map[string]string{"token": token})
	if code != http.StatusOK || out["url"] != "https://billing.stripe.test/p/session_1" {
		t.Fatalf("session = %d %v", code, out)
	}
	calls := ps.calls()
	if len(calls) != 1 || !strings.HasPrefix(calls[0].Get("customer"), "cus_portal_") || calls[0].Get("return_url") != "https://shop.test/" {
		t.Fatalf("stripe call = %+v", calls)
	}

	code, _ = e.post("/v1/customer-portal/session", "", map[string]string{"token": token})
	if code != http.StatusNotFound {
		t.Fatalf("replay = %d, want 404", code)
	}
	if len(ps.calls()) != 1 {
		t.Fatalf("replay reached stripe")
	}
}

func TestCustomerPortalRequest_UnknownAndNoSubscriptionAreIndistinguishable(t *testing.T) {
	e := portalEnv(t)
	_, noSubEmail, _ := seedPortalCustomer(t, e, false)

	for _, email := range []string{"nobody-portal@test.fr", noSubEmail, ""} {
		code, out := e.post("/v1/customer-portal/request", "", map[string]string{"email": email})
		if code != http.StatusOK || out["message"] != msgPortalRequested {
			t.Fatalf("%q => %d %v", email, code, out)
		}
	}
	if n := len(e.mail.Sent()); n != 0 {
		t.Fatalf("mails sent = %d, want 0", n)
	}
}

func TestCustomerPortalRequest_CooldownAndReleaseOnFailure(t *testing.T) {
	e := portalEnv(t)
	_, email, _ := seedPortalCustomer(t, e, true)

	e.mail.SetErr(context.DeadlineExceeded)
	e.post("/v1/customer-portal/request", "", map[string]string{"email": email})
	e.mail.SetErr(nil)
	e.post("/v1/customer-portal/request", "", map[string]string{"email": email})
	if n := len(e.mail.Sent()); n != 1 {
		t.Fatalf("after failed send then retry: mails = %d, want 1", n)
	}
	e.post("/v1/customer-portal/request", "", map[string]string{"email": email})
	if n := len(e.mail.Sent()); n != 1 {
		t.Fatalf("cooldown not applied: mails = %d, want 1", n)
	}
}

func TestCustomerPortalRequest_ResponseTimeFloor(t *testing.T) {
	e := portalEnv(t)
	CustomerPortalMinDuration = 300 * time.Millisecond
	start := time.Now()
	e.post("/v1/customer-portal/request", "", map[string]string{"email": "nobody-floor@test.fr"})
	if d := time.Since(start); d < 300*time.Millisecond {
		t.Fatalf("answered in %v, below the floor", d)
	}
}

func TestCustomerPortalRequest_MailDisabled(t *testing.T) {
	e := portalEnv(t)
	t.Cleanup(mail.SetDefault(mail.NewService(nil, "", "", false)))
	_, email, _ := seedPortalCustomer(t, e, true)
	code, out := e.post("/v1/customer-portal/request", "", map[string]string{"email": email})
	if code != http.StatusOK || out["message"] != msgPortalRequested {
		t.Fatalf("request = %d %v", code, out)
	}
}

func TestCustomerPortalSession_RejectsBadTokens(t *testing.T) {
	e := portalEnv(t)
	ps := newPortalStripe(t)
	_, email, stripeID := seedPortalCustomer(t, e, true)
	_, noSubEmail, noSubStripe := seedPortalCustomer(t, e, false)

	appToken, _ := jwt.Sign(appAuthJWTSecret, stripeID, email, false, jwt.AudienceApp, time.Hour)
	cases := map[string]string{
		"empty":       "",
		"garbage":     "not-a-token",
		"expired":     portalToken(t, stripeID, email, -time.Minute),
		"wrong aud":   appToken,
		"no sub":      portalToken(t, noSubStripe, noSubEmail, time.Minute),
		"unknown cus": portalToken(t, "cus_nope", "x@test.fr", time.Minute),
	}
	for name, tok := range cases {
		code, _ := e.post("/v1/customer-portal/session", "", map[string]string{"token": tok})
		if code != http.StatusNotFound {
			t.Fatalf("%s => %d, want 404", name, code)
		}
	}
	if len(ps.calls()) != 0 {
		t.Fatalf("stripe reached for an invalid token")
	}
}

func TestCustomerPortalSession_StripeFailureKeepsTokenUsable(t *testing.T) {
	e := portalEnv(t)
	ps := newPortalStripe(t)
	_, email, stripeID := seedPortalCustomer(t, e, true)
	tok := portalToken(t, stripeID, email, time.Minute)

	ps.fail.Store(true)
	if code, _ := e.post("/v1/customer-portal/session", "", map[string]string{"token": tok}); code != http.StatusBadGateway {
		t.Fatalf("stripe failure => %d, want 502", code)
	}
	ps.fail.Store(false)
	if code, _ := e.post("/v1/customer-portal/session", "", map[string]string{"token": tok}); code != http.StatusOK {
		t.Fatalf("retry => %d, want 200", code)
	}
}

func TestCustomerPortalSession_ConcurrentUseOpensOnce(t *testing.T) {
	e := portalEnv(t)
	ps := newPortalStripe(t)
	_, email, stripeID := seedPortalCustomer(t, e, true)
	tok := portalToken(t, stripeID, email, time.Minute)

	var wg sync.WaitGroup
	var ok atomic.Int32
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, _ := json.Marshal(map[string]string{"token": tok})
			resp, err := http.Post(e.srv.URL+"/v1/customer-portal/session", "application/json", bytes.NewReader(raw))
			if err == nil {
				if resp.StatusCode == http.StatusOK {
					ok.Add(1)
				}
				resp.Body.Close()
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || len(ps.calls()) != 1 {
		t.Fatalf("ok = %d, stripe calls = %d, want 1 and 1", ok.Load(), len(ps.calls()))
	}
}

func TestAppCustomerPortalSession(t *testing.T) {
	e := portalEnv(t)
	ps := newPortalStripe(t)

	_, email, stripeID := seedPortalCustomer(t, e, true)
	var userID int64
	if err := e.pool.QueryRow(context.Background(), `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		SELECT id, email, 'T', 'portal_'||id, 'active' FROM customers WHERE stripe_customer_id = $1 RETURNING id`, stripeID).Scan(&userID); err != nil {
		t.Fatalf("app user: %v", err)
	}
	bearer, _ := jwt.Sign(appAuthJWTSecret, customerRef(userID), email, false, jwt.AudienceApp, time.Hour)

	if code, _ := e.post("/v1/app/billing-portal", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("no bearer => %d", code)
	}
	adminTok, _ := jwt.Sign(appAuthJWTSecret, "1", email, true, jwt.AudienceBackoffice, time.Hour)
	if code, _ := e.post("/v1/app/billing-portal", adminTok, nil); code != http.StatusUnauthorized {
		t.Fatalf("backoffice token => %d", code)
	}

	if code, _ := e.post("/v1/app/billing-portal", portalToken(t, stripeID, email, time.Hour), nil); code != http.StatusUnauthorized {
		t.Fatalf("portal token as bearer => %d", code)
	}

	t.Setenv("APP_BASE_URL", "https://app.test")
	code, out := e.post("/v1/app/billing-portal", bearer, nil)
	if code != http.StatusOK || out["url"] != "https://billing.stripe.test/p/session_1" {
		t.Fatalf("portal = %d %v", code, out)
	}
	calls := ps.calls()
	if len(calls) != 1 || calls[0].Get("customer") != stripeID || calls[0].Get("return_url") != "https://app.test/" {
		t.Fatalf("stripe call = %+v", calls)
	}

	noSubID, noSubEmail, _ := seedPortalCustomer(t, e, false)
	var noSubUser int64
	if err := e.pool.QueryRow(context.Background(), `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, $2, 'T', $3, 'active') RETURNING id`, noSubID, noSubEmail, "portal_nosub_"+noSubEmail).Scan(&noSubUser); err != nil {
		t.Fatalf("app user: %v", err)
	}
	other, _ := jwt.Sign(appAuthJWTSecret, customerRef(noSubUser), noSubEmail, false, jwt.AudienceApp, time.Hour)
	if code, _ := e.post("/v1/app/billing-portal", other, nil); code != http.StatusNotFound {
		t.Fatalf("no subscription => %d, want 404", code)
	}
}
