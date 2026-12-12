package routes

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/myhobbees/api/internal/entitlements"
)

var activerLink = regexp.MustCompile(`/activer\?token=([A-Za-z0-9_-]+)`)

func TestAppAuth_ExpiredActivationLinkCanBeRequestedAgain(t *testing.T) {
	e := newAppAuthEnv(t)
	id, email := e.seedUser("pending_activation", "")
	expired := e.issue(id, "activation", time.Hour)
	stale := e.issue(id, "activation", time.Hour)
	e.pool.Exec(context.Background(), `UPDATE app_user_tokens SET created_at = NOW() - INTERVAL '2 days', expires_at = NOW() - INTERVAL '1 day' WHERE app_user_id = $1`, id)

	status, body := e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": email})
	if status != http.StatusOK {
		t.Fatalf("request = %d", status)
	}
	if body["message"] != msgResetRequested {
		t.Fatalf("unexpected body: %v", body)
	}

	sent := e.mail.Sent()
	if len(sent) != 1 || sent[0].Subject != "Ton accès à l'app MyHobbees" || !strings.Contains(sent[0].Text, email) {
		t.Fatalf("expected one activation email, got %+v", sent)
	}
	m := activerLink.FindStringSubmatch(sent[0].Text)
	if m == nil {
		t.Fatalf("activation link missing: %s", sent[0].Text)
	}

	if code, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": expired, "password": "a-long-enough-pass"}); code != http.StatusNotFound {
		t.Fatalf("expired link = %d, want 404", code)
	}
	if code, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": stale, "password": "a-long-enough-pass"}); code != http.StatusNotFound {
		t.Fatalf("superseded link = %d, want 404", code)
	}
	if code, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": m[1], "password": "a-long-enough-pass"}); code != http.StatusOK {
		t.Fatalf("new link = %d, want 200", code)
	}

	if status, _ := e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": email}); status != http.StatusOK {
		t.Fatalf("request after activation = %d", status)
	}
	sent = e.mail.Sent()
	if len(sent) != 2 || !strings.Contains(sent[1].Subject, "Réinitialise") {
		t.Fatalf("an active account must get the reset email, got %+v", sent)
	}
}

func TestAppAuth_ActivationRequestHasCooldownAndHidesAccountState(t *testing.T) {
	e := newAppAuthEnv(t)
	_, pending := e.seedUser("pending_activation", "")
	_, disabled := e.seedUser("disabled", "correct-horse-1")

	var bodies []string
	for _, addr := range []string{pending, pending, disabled, "ghost-pending@test.fr"} {
		status, body := e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": addr})
		if status != http.StatusOK {
			t.Fatalf("%s = %d", addr, status)
		}
		bodies = append(bodies, fmt.Sprint(body))
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Fatalf("responses differ: %q vs %q", b, bodies[0])
		}
	}
	sent := e.mail.Sent()
	if len(sent) != 1 || !strings.EqualFold(sent[0].To, pending) {
		t.Fatalf("only the first pending request may send, got %d", len(sent))
	}
}

func TestAccountAtPayment_EmailCaseCollisionLinksPurchaseToExistingUser(t *testing.T) {
	sc := newAccountScenario(t)
	sc.purchase(t)

	other := &accountScenario{pool: sc.pool, fake: sc.fake, boxPlanID: sc.boxPlanID, stripeCustomerID: uniqueID("cus_case"), email: strings.ToUpper(sc.email)}
	t.Cleanup(func() {
		ctx := context.Background()
		sc.pool.Exec(ctx, `DELETE FROM orders WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)`, other.stripeCustomerID)
		sc.pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, other.stripeCustomerID)
	})
	other.purchase(t)

	var users int
	var appUserID int64
	sc.pool.QueryRow(context.Background(), `SELECT COUNT(*), COALESCE(MAX(id), 0) FROM app_users WHERE LOWER(email) = LOWER($1)`, sc.email).Scan(&users, &appUserID)
	if users != 1 {
		t.Fatalf("expected a single app user, got %d", users)
	}

	sc.pool.Exec(context.Background(), `DELETE FROM orders WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)`, sc.stripeCustomerID)
	facts, err := entitlements.LoadFacts(context.Background(), sc.pool, appUserID)
	if err != nil || !facts.HasPaidOneOff {
		t.Fatalf("the purchase under the other-case email must grant access, facts=%+v err=%v", facts, err)
	}
}

func TestBillingEmails_CanceledSkipsNeverPaidSubscription(t *testing.T) {
	fake := useFakeMailer(t)
	pool := checkoutDBPool(t)
	_, stripeSubID := webhookFixture(t, pool, nil, 1)
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM email_log WHERE ref = $1`, stripeSubID) })

	rec := postWebhook(t, eventEnvelope(uniqueID("evt_exp"), "customer.subscription.deleted", map[string]any{
		"id":     stripeSubID,
		"status": "incomplete_expired",
		"items":  map[string]any{"data": []map[string]any{{"current_period_end": 1}}},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if len(fake.Sent()) != 0 {
		t.Fatalf("an unpaid subscription must not get a cancellation email, got %d", len(fake.Sent()))
	}
}

func TestBillingEmails_CanceledMentionsAccessOnlyWhenEntitled(t *testing.T) {
	fake := useFakeMailer(t)
	pool := checkoutDBPool(t)
	_, stripeSubID := webhookFixture(t, pool, nil, 1)
	var customerID int64
	pool.QueryRow(context.Background(), `SELECT customer_id FROM subscriptions WHERE stripe_subscription_id = $1`, stripeSubID).Scan(&customerID)
	var appUserID int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		SELECT id, email, 'T', 'u_' || id, 'active', NOW() FROM customers WHERE id = $1 RETURNING id
	`, customerID).Scan(&appUserID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM email_log WHERE ref = $1`, stripeSubID)
		pool.Exec(context.Background(), `DELETE FROM app_users WHERE id = $1`, appUserID)
	})
	end := time.Now().Add(10 * 24 * time.Hour)

	rec := postWebhook(t, eventEnvelope(uniqueID("evt_cx"), "customer.subscription.deleted", map[string]any{
		"id":     stripeSubID,
		"status": "canceled",
		"items":  map[string]any{"data": []map[string]any{{"current_period_end": end.Unix()}}},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	sent := fake.Sent()
	if len(sent) != 1 || !strings.Contains(sent[0].Text, end.Format("02/01/2006")) {
		t.Fatalf("expected the access end date, got %+v", sent)
	}
}

func TestBillingEmails_CanceledReleasesClaimWhenSubscriptionMissing(t *testing.T) {
	fake := useFakeMailer(t)
	pool := checkoutDBPool(t)
	ghost := uniqueID("sub_ghost")

	rec := postWebhook(t, eventEnvelope(uniqueID("evt_ghost"), "customer.subscription.deleted", map[string]any{
		"id":     ghost,
		"status": "canceled",
		"items":  map[string]any{"data": []map[string]any{{"current_period_end": 1}}},
	}))
	if rec.Code != http.StatusOK || len(fake.Sent()) != 0 {
		t.Fatalf("code=%d sent=%d", rec.Code, len(fake.Sent()))
	}
	var claims int
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM email_log WHERE kind = 'subscription_canceled' AND ref = $1`, ghost).Scan(&claims)
	if claims != 0 {
		t.Fatal("claim must be released when the subscription is not local")
	}
}

func TestBillingEmails_PaymentFailedWordingFollowsNextAttempt(t *testing.T) {
	fake := useFakeMailer(t)
	pool := checkoutDBPool(t)
	_, stripeSubID := webhookFixture(t, pool, nil, 1)
	invoices := []string{uniqueID("in_retry"), uniqueID("in_final")}
	t.Cleanup(func() { pool.Exec(context.Background(), `DELETE FROM email_log WHERE ref = ANY($1)`, invoices) })

	for i, next := range []any{time.Now().Add(72 * time.Hour).Unix(), nil} {
		rec := postWebhook(t, eventEnvelope(uniqueID("evt_pf"), "invoice.payment_failed", map[string]any{
			"id":                   invoices[i],
			"amount_due":           2900,
			"currency":             "eur",
			"next_payment_attempt": next,
			"parent":               map[string]any{"subscription_details": map[string]any{"subscription": stripeSubID}},
		}))
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
	}
	sent := fake.Sent()
	if len(sent) != 2 {
		t.Fatalf("expected 2 emails, got %d", len(sent))
	}
	if !strings.Contains(sent[0].Text, "retenterons automatiquement") {
		t.Fatalf("retry wording missing: %s", sent[0].Text)
	}
	if strings.Contains(sent[1].Text, "retenterons automatiquement") || !strings.Contains(sent[1].Text, "ne retenterons pas") {
		t.Fatalf("final wording wrong: %s", sent[1].Text)
	}
}
