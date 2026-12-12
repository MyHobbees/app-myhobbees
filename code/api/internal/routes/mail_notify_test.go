package routes

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/mail"
)

func useFakeMailer(t *testing.T) *mail.Fake {
	t.Helper()
	fake := &mail.Fake{}
	restore := mail.SetDefault(mail.NewService(fake, "MyHobbees <bonjour@myhobbees.fr>", "contact@myhobbees.fr", true))
	t.Cleanup(restore)
	return fake
}

func cleanupEmailLog(t *testing.T, pool *pgxpool.Pool, orderID int64) {
	t.Helper()
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM email_log WHERE ref = $1`, strconv.FormatInt(orderID, 10))
	})
}

func oneOffCheckoutEvent(eventID string, boxPlanID int64, customerID, paymentIntentID, sessionID string) map[string]any {
	return eventEnvelope(eventID, "checkout.session.completed", map[string]any{
		"id":             sessionID,
		"mode":           "payment",
		"customer":       customerID,
		"payment_intent": paymentIntentID,
		"payment_status": "paid",
		"amount_total":   2990,
		"currency":       "eur",
		"customer_details": map[string]any{
			"email": uniqueID("mail-test") + "@test.invalid",
			"name":  "Léa Martin",
		},
		"metadata": map[string]any{"box_plan_id": fmt.Sprintf("%d", boxPlanID)},
	})
}

func TestStripeWebhook_OrderConfirmationEmail_SentOnceOnReplay(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := useFakeMailer(t)
	boxPlanID := insertTestBoxPlan(t, pool, "tricot", 2)

	customerID := uniqueID("cus_mail")
	paymentIntentID := uniqueID("pi_mail")
	sessionID := uniqueID("cs_mail")
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE stripe_customer_id = $1`, customerID)
	})

	rec := postWebhook(t, oneOffCheckoutEvent(uniqueID("evt_mail_a"), boxPlanID, customerID, paymentIntentID, sessionID))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var orderID int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID).Scan(&orderID); err != nil {
		t.Fatal(err)
	}
	cleanupEmailLog(t, pool, orderID)

	msgs := confirmationsOnly(fake.Sent())
	if len(msgs) != 1 {
		t.Fatalf("expected 1 confirmation email, got %d", len(msgs))
	}
	if !strings.Contains(msgs[0].Subject, orderName(orderID)) || !strings.Contains(msgs[0].Text, "29,90") {
		t.Fatalf("unexpected email: %s / %s", msgs[0].Subject, msgs[0].Text)
	}

	replay := postWebhook(t, oneOffCheckoutEvent(uniqueID("evt_mail_b"), boxPlanID, customerID, paymentIntentID, sessionID))
	if replay.Code != http.StatusOK {
		t.Fatalf("replay with a new event id: expected 200, got %d", replay.Code)
	}
	if got := len(confirmationsOnly(fake.Sent())); got != 1 {
		t.Fatalf("a replayed order must not resend, got %d emails", got)
	}
}

func TestStripeWebhook_OrderConfirmationEmail_FailureNeverFailsWebhook(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := useFakeMailer(t)
	fake.SetErr(errors.New("ses throttled"))
	boxPlanID := insertTestBoxPlan(t, pool, "tricot", 3)

	customerID := uniqueID("cus_mailfail")
	paymentIntentID := uniqueID("pi_mailfail")
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE stripe_customer_id = $1`, customerID)
	})

	rec := postWebhook(t, oneOffCheckoutEvent(uniqueID("evt_mailfail"), boxPlanID, customerID, paymentIntentID, uniqueID("cs_mailfail")))
	if rec.Code != http.StatusOK {
		t.Fatalf("mail failure must not fail the webhook, got %d", rec.Code)
	}
	var orderID int64
	if err := pool.QueryRow(context.Background(), `SELECT id FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID).Scan(&orderID); err != nil {
		t.Fatalf("order must still be stored: %v", err)
	}
	cleanupEmailLog(t, pool, orderID)

	var claims int
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM email_log WHERE kind = $1 AND ref = $2`, emailKindOrderConfirmation, strconv.FormatInt(orderID, 10)).Scan(&claims)
	if claims != 0 {
		t.Fatal("a failed send must release its claim so a later attempt can resend")
	}
}

func TestStripeWebhook_NoEmailWhenMailDisabled(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := &mail.Fake{}
	restore := mail.SetDefault(mail.NewService(fake, "bonjour@myhobbees.fr", "", false))
	t.Cleanup(restore)
	boxPlanID := insertTestBoxPlan(t, pool, "tricot", 1)

	customerID := uniqueID("cus_maildis")
	paymentIntentID := uniqueID("pi_maildis")
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM orders WHERE stripe_payment_intent_id = $1`, paymentIntentID)
		pool.Exec(context.Background(), `DELETE FROM customers WHERE stripe_customer_id = $1`, customerID)
	})

	rec := postWebhook(t, oneOffCheckoutEvent(uniqueID("evt_maildis"), boxPlanID, customerID, paymentIntentID, uniqueID("cs_maildis")))
	if rec.Code != http.StatusOK || len(fake.Sent()) != 0 {
		t.Fatalf("disabled mail: code=%d sent=%d", rec.Code, len(fake.Sent()))
	}
}

func TestOrders_MarkShipped_SendsShippingEmailOnce(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := useFakeMailer(t)
	f := seedPaidOrder(t, pool, "one_off", true)
	cleanupEmailLog(t, pool, f.orderID)
	if _, err := pool.Exec(context.Background(),
		`UPDATE orders SET tracking_code = 'TRK9', tracking_url = 'https://track/9' WHERE id = $1`, f.orderID); err != nil {
		t.Fatal(err)
	}

	path := "/" + strconv.FormatInt(f.orderID, 10) + "/shipped"
	for i := 0; i < 2; i++ {
		if rec := serve(Orders(), http.MethodPost, path); rec.Code != http.StatusOK {
			t.Fatalf("shipped #%d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	msgs := fake.Sent()
	if len(msgs) != 1 {
		t.Fatalf("expected exactly 1 shipping email, got %d", len(msgs))
	}
	if !strings.Contains(msgs[0].HTML, "https://track/9") {
		t.Fatalf("tracking link missing: %s", msgs[0].Text)
	}
}

func confirmationsOnly(msgs []mail.Message) []mail.Message {
	var out []mail.Message
	for _, m := range msgs {
		if strings.Contains(m.Subject, "est confirmée") {
			out = append(out, m)
		}
	}
	return out
}

type blockingMailer struct{}

func (blockingMailer) Send(ctx context.Context, _ mail.Message) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestMailTimeout_ReleasesClaim(t *testing.T) {
	pool := checkoutDBPool(t)
	restore := mail.SetDefault(mail.NewService(blockingMailer{}, "bonjour@myhobbees.fr", "", true))
	t.Cleanup(restore)
	f := seedPaidOrder(t, pool, "one_off", true)
	cleanupEmailLog(t, pool, f.orderID)

	previous := mailSendTimeout
	mailSendTimeout = 200 * time.Millisecond
	t.Cleanup(func() { mailSendTimeout = previous })

	sendOrderShippedEmail(context.Background(), pool, f.orderID)

	var claims int
	pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM email_log WHERE ref = $1`, strconv.FormatInt(f.orderID, 10)).Scan(&claims)
	if claims != 0 {
		t.Fatal("claim must be released after a send timeout")
	}
}

func TestOrders_MarkShipped_MailFailureStillSucceeds(t *testing.T) {
	pool := checkoutDBPool(t)
	fake := useFakeMailer(t)
	fake.SetErr(errors.New("ses down"))
	f := seedPaidOrder(t, pool, "one_off", true)
	cleanupEmailLog(t, pool, f.orderID)

	rec := serve(Orders(), http.MethodPost, "/"+strconv.FormatInt(f.orderID, 10)+"/shipped")
	if rec.Code != http.StatusOK {
		t.Fatalf("mail failure must not fail mark shipped, got %d", rec.Code)
	}
	var shipped bool
	pool.QueryRow(context.Background(), `SELECT shipped_at IS NOT NULL FROM orders WHERE id = $1`, f.orderID).Scan(&shipped)
	if !shipped {
		t.Fatal("order must be marked shipped")
	}
}
