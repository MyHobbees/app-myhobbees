package routes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/mail"
)

type accountScenario struct {
	pool             *pgxpool.Pool
	fake             *mail.Fake
	boxPlanID        int64
	stripeCustomerID string
	email            string
}

func newAccountScenario(t *testing.T) *accountScenario {
	t.Helper()
	t.Setenv("APP_BASE_URL", "https://app.test")
	pool := checkoutDBPool(t)
	sc := &accountScenario{
		pool:             pool,
		fake:             useFakeMailer(t),
		boxPlanID:        insertTestBoxPlan(t, pool, "tricot", 1),
		stripeCustomerID: uniqueID("cus_acct"),
		email:            uniqueID("Acct") + "@Test.invalid",
	}
	t.Cleanup(func() {
		ctx := context.Background()
		pool.Exec(ctx, `DELETE FROM email_log WHERE kind = 'account_activation' AND ref IN (SELECT au.id::text FROM app_users au JOIN customers c ON c.id = au.customer_id WHERE c.stripe_customer_id = $1)`, sc.stripeCustomerID)
		pool.Exec(ctx, `DELETE FROM orders WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)`, sc.stripeCustomerID)
		pool.Exec(ctx, `DELETE FROM app_users WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)`, sc.stripeCustomerID)
		pool.Exec(ctx, `DELETE FROM customers WHERE stripe_customer_id = $1`, sc.stripeCustomerID)
	})
	return sc
}

func (sc *accountScenario) purchase(t *testing.T) {
	t.Helper()
	rec := postWebhook(t, eventEnvelope(uniqueID("evt_acct"), "checkout.session.completed", map[string]any{
		"id":               uniqueID("cs_acct"),
		"mode":             "payment",
		"customer":         sc.stripeCustomerID,
		"payment_intent":   uniqueID("pi_acct"),
		"payment_status":   "paid",
		"amount_total":     2990,
		"currency":         "eur",
		"customer_details": map[string]any{"email": sc.email, "name": "Léa Martin"},
		"metadata":         map[string]any{"box_plan_id": fmt.Sprint(sc.boxPlanID)},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func (sc *accountScenario) appUsers(t *testing.T) (count int, status string) {
	t.Helper()
	err := sc.pool.QueryRow(context.Background(), `
		SELECT COUNT(*), COALESCE(MAX(au.status), '')
		FROM app_users au JOIN customers c ON c.id = au.customer_id
		WHERE c.stripe_customer_id = $1
	`, sc.stripeCustomerID).Scan(&count, &status)
	if err != nil {
		t.Fatal(err)
	}
	return count, status
}

func (sc *accountScenario) activationClaims(t *testing.T) int {
	t.Helper()
	var n int
	err := sc.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM email_log WHERE kind = 'account_activation'
			AND ref IN (SELECT au.id::text FROM app_users au JOIN customers c ON c.id = au.customer_id WHERE c.stripe_customer_id = $1)
	`, sc.stripeCustomerID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAccountAtPayment_FirstPurchaseCreatesPendingUserAndSendsOneEmail(t *testing.T) {
	sc := newAccountScenario(t)
	sc.purchase(t)

	if n, status := sc.appUsers(t); n != 1 || status != "pending_activation" {
		t.Fatalf("expected one pending_activation user, got %d (%s)", n, status)
	}
	var stored string
	sc.pool.QueryRow(context.Background(), `
		SELECT au.email FROM app_users au JOIN customers c ON c.id = au.customer_id WHERE c.stripe_customer_id = $1
	`, sc.stripeCustomerID).Scan(&stored)
	if stored != strings.ToLower(sc.email) {
		t.Fatalf("app user email must be normalized, got %q", stored)
	}

	var orders int
	sc.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM orders o JOIN customers c ON c.id = o.customer_id WHERE c.stripe_customer_id = $1`, sc.stripeCustomerID).Scan(&orders)
	if orders != 1 {
		t.Fatalf("order must be recorded, got %d", orders)
	}

	var activations []mail.Message
	for _, m := range sc.fake.Sent() {
		if strings.Contains(m.Subject, "Ton accès à l'app MyHobbees") {
			activations = append(activations, m)
		}
	}
	if len(activations) != 1 {
		t.Fatalf("expected 1 activation email, got %d", len(activations))
	}
	if !strings.Contains(activations[0].Text, "https://app.test/activer?token=") {
		t.Fatalf("activation link missing: %s", activations[0].Text)
	}
	var tokens int
	sc.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM app_user_tokens t JOIN app_users au ON au.id = t.app_user_id JOIN customers c ON c.id = au.customer_id
		WHERE c.stripe_customer_id = $1 AND t.purpose = 'activation' AND t.consumed_at IS NULL AND t.expires_at > NOW() + INTERVAL '6 days'
	`, sc.stripeCustomerID).Scan(&tokens)
	if tokens != 1 {
		t.Fatalf("expected one 7-day activation token, got %d", tokens)
	}
}

func TestAccountAtPayment_SecondPurchaseNeitherDuplicatesNorResends(t *testing.T) {
	sc := newAccountScenario(t)
	sc.purchase(t)
	sc.purchase(t)

	if n, _ := sc.appUsers(t); n != 1 {
		t.Fatalf("expected a single app user, got %d", n)
	}
	var activations int
	for _, m := range sc.fake.Sent() {
		if strings.Contains(m.Subject, "Ton accès à l'app MyHobbees") {
			activations++
		}
	}
	if activations != 1 {
		t.Fatalf("expected 1 activation email in total, got %d", activations)
	}
}

func TestAccountAtPayment_ActiveUserGetsNoActivationEmail(t *testing.T) {
	sc := newAccountScenario(t)
	sc.purchase(t)
	sc.pool.Exec(context.Background(), `
		UPDATE app_users SET status = 'active', activated_at = NOW()
		WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)
	`, sc.stripeCustomerID)
	sc.pool.Exec(context.Background(), `DELETE FROM email_log WHERE kind = 'account_activation' AND ref IN (SELECT au.id::text FROM app_users au JOIN customers c ON c.id = au.customer_id WHERE c.stripe_customer_id = $1)`, sc.stripeCustomerID)
	before := len(sc.fake.Sent())

	sc.purchase(t)

	if n, status := sc.appUsers(t); n != 1 || status != "active" {
		t.Fatalf("active user must stay untouched, got %d (%s)", n, status)
	}
	if got := len(sc.fake.Sent()); got != before+1 {
		t.Fatalf("only the order confirmation may be sent, got %d new emails", got-before)
	}
}

func TestAccountAtPayment_MailFailureKeepsOrderAndAccountThenRetriesOnNextPurchase(t *testing.T) {
	sc := newAccountScenario(t)
	sc.fake.SetErr(errors.New("ses throttled"))
	sc.purchase(t)

	if n, _ := sc.appUsers(t); n != 1 {
		t.Fatalf("account must exist despite the mail failure, got %d", n)
	}
	if sc.activationClaims(t) != 0 {
		t.Fatal("failed send must release its claim")
	}

	sc.fake.SetErr(nil)
	sc.purchase(t)
	if n, _ := sc.appUsers(t); n != 1 {
		t.Fatalf("expected a single app user, got %d", n)
	}
	var activations int
	for _, m := range sc.fake.Sent() {
		if strings.Contains(m.Subject, "Ton accès à l'app MyHobbees") {
			activations++
		}
	}
	if activations != 1 {
		t.Fatalf("expected the activation email to be sent on retry, got %d", activations)
	}
}

func TestAccountAtPayment_MailDisabledStillCreatesAccount(t *testing.T) {
	sc := newAccountScenario(t)
	fake := &mail.Fake{}
	restore := mail.SetDefault(mail.NewService(fake, "bonjour@myhobbees.fr", "", false))
	t.Cleanup(restore)

	sc.purchase(t)
	if n, status := sc.appUsers(t); n != 1 || status != "pending_activation" {
		t.Fatalf("account must be created with mail disabled, got %d (%s)", n, status)
	}
	if len(fake.Sent()) != 0 {
		t.Fatal("nothing must be sent when mail is disabled")
	}
}

func TestAccountAtPayment_SubscriptionKinds(t *testing.T) {
	cases := map[string]int{"app_only": 1, "box_app": 1, "box": 0}
	for kind, want := range cases {
		t.Run(kind, func(t *testing.T) {
			t.Setenv("APP_BASE_URL", "https://app.test")
			fake := useFakeMailer(t)
			sc := newFirstOrderScenario(t, kind)
			t.Cleanup(func() {
				ctx := context.Background()
				sc.pool.Exec(ctx, `DELETE FROM email_log WHERE kind = 'account_activation' AND ref IN (SELECT au.id::text FROM app_users au JOIN customers c ON c.id = au.customer_id WHERE c.stripe_customer_id = $1)`, sc.stripeCustomerID)
				sc.pool.Exec(ctx, `DELETE FROM orders WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)`, sc.stripeCustomerID)
				sc.pool.Exec(ctx, `DELETE FROM subscriptions WHERE stripe_subscription_id = $1`, sc.stripeSubID)
				sc.pool.Exec(ctx, `DELETE FROM app_users WHERE customer_id IN (SELECT id FROM customers WHERE stripe_customer_id = $1)`, sc.stripeCustomerID)
			})

			sc.post(t, sc.checkoutEvent(uniqueID("evt_sub_acct"), true))
			sc.post(t, sc.invoicePaidEvent(uniqueID("evt_sub_inv"), "subscription_create"))

			var users int
			sc.pool.QueryRow(context.Background(), `
				SELECT COUNT(*) FROM app_users au JOIN customers c ON c.id = au.customer_id WHERE c.stripe_customer_id = $1
			`, sc.stripeCustomerID).Scan(&users)
			if users != want {
				t.Fatalf("kind %s: expected %d app users, got %d", kind, want, users)
			}
			activations := 0
			for _, m := range fake.Sent() {
				if strings.Contains(m.Subject, "Ton accès à l'app MyHobbees") {
					activations++
				}
			}
			if activations != want {
				t.Fatalf("kind %s: expected %d activation emails, got %d", kind, want, activations)
			}
		})
	}
}

func TestBillingEmails_PaymentFailedAndCanceledSentOnce(t *testing.T) {
	fake := useFakeMailer(t)
	pool := checkoutDBPool(t)
	localID, stripeSubID := webhookFixture(t, pool, nil, 1)
	_ = localID
	invoiceID := uniqueID("in_failed")
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM email_log WHERE ref IN ($1, $2)`, invoiceID, stripeSubID)
	})

	failed := func() map[string]any {
		return eventEnvelope(uniqueID("evt_failed"), "invoice.payment_failed", map[string]any{
			"id":         invoiceID,
			"amount_due": 2900,
			"currency":   "eur",
			"parent":     map[string]any{"subscription_details": map[string]any{"subscription": stripeSubID}},
		})
	}
	for i := 0; i < 2; i++ {
		if rec := postWebhook(t, failed()); rec.Code != http.StatusOK {
			t.Fatalf("payment_failed #%d: %d", i, rec.Code)
		}
	}
	canceled := func() map[string]any {
		return eventEnvelope(uniqueID("evt_canceled"), "customer.subscription.deleted", map[string]any{
			"id":     stripeSubID,
			"status": "canceled",
			"items":  map[string]any{"data": []map[string]any{{"current_period_end": 1}}},
		})
	}
	for i := 0; i < 2; i++ {
		if rec := postWebhook(t, canceled()); rec.Code != http.StatusOK {
			t.Fatalf("subscription.deleted #%d: %d", i, rec.Code)
		}
	}

	var failedMails, canceledMails int
	for _, m := range fake.Sent() {
		switch {
		case strings.Contains(m.Subject, "paiement MyHobbees a échoué"):
			failedMails++
			if !strings.Contains(m.Text, "29,00") {
				t.Fatalf("amount missing: %s", m.Text)
			}
		case strings.Contains(m.Subject, "abonnement MyHobbees est résilié"):
			canceledMails++
		}
	}
	if failedMails != 1 || canceledMails != 1 {
		t.Fatalf("expected one payment-failed and one cancellation email, got %d and %d", failedMails, canceledMails)
	}
}

func TestBillingEmails_FailureNeverFailsWebhook(t *testing.T) {
	fake := useFakeMailer(t)
	fake.SetErr(errors.New("ses down"))
	pool := checkoutDBPool(t)
	_, stripeSubID := webhookFixture(t, pool, nil, 1)
	invoiceID := uniqueID("in_failed2")

	rec := postWebhook(t, eventEnvelope(uniqueID("evt_failed2"), "invoice.payment_failed", map[string]any{
		"id":     invoiceID,
		"parent": map[string]any{"subscription_details": map[string]any{"subscription": stripeSubID}},
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("mail failure must not fail the webhook, got %d", rec.Code)
	}
	var status string
	pool.QueryRow(context.Background(), `SELECT status FROM subscriptions WHERE stripe_subscription_id = $1`, stripeSubID).Scan(&status)
	if status != "past_due" {
		t.Fatalf("status update must still apply, got %s", status)
	}
	var claims int
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM email_log WHERE kind = 'payment_failed' AND ref = $1`, invoiceID).Scan(&claims)
	if claims != 0 {
		t.Fatal("failed send must release its claim")
	}
}
