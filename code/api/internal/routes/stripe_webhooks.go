package routes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/stripe"
)

// StripeWebhook is mounted directly inside app.go's public section: it is
// verified by the Stripe-Signature header against STRIPE_WEBHOOK_SECRET,
// not a JWT.
func StripeWebhook(w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}

	secret := os.Getenv("STRIPE_WEBHOOK_SECRET")
	if secret == "" {
		log.Printf("stripe webhook: STRIPE_WEBHOOK_SECRET not configured")
		httpjson.Error(w, http.StatusInternalServerError, "Webhook non configuré")
		return
	}

	if err := stripe.VerifyWebhookSignature(body, req.Header.Get("Stripe-Signature"), secret); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid signature")
		return
	}

	envelope, err := stripe.ParseEventEnvelope(body)
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid payload")
		return
	}

	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("stripe webhook: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}

	ctx := req.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("stripe webhook: begin tx: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}
	defer tx.Rollback(ctx)

	// The dedup insert and every business write for this event share this
	// one transaction: if a handler below fails, the rollback undoes the
	// dedup row too, so Stripe's retry reprocesses the event instead of
	// silently skipping it forever.
	tag, err := tx.Exec(ctx,
		`INSERT INTO stripe_webhook_events (id, type) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`,
		envelope.ID, envelope.Type,
	)
	if err != nil {
		log.Printf("stripe webhook: dedup insert: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}
	if tag.RowsAffected() == 0 {
		// Already processed.
		if err := tx.Commit(ctx); err != nil {
			log.Printf("stripe webhook: commit no-op: %v", err)
		}
		httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}

	var handlerErr error
	switch envelope.Type {
	case "checkout.session.completed":
		handlerErr = handleCheckoutSessionCompleted(ctx, tx, envelope.Data.Object)
	case "invoice.paid":
		handlerErr = handleInvoicePaid(ctx, tx, envelope.Data.Object)
	case "invoice.payment_failed":
		handlerErr = handleInvoicePaymentFailed(ctx, tx, envelope.Data.Object)
	case "customer.subscription.updated", "customer.subscription.deleted":
		handlerErr = handleSubscriptionStatusChange(ctx, tx, envelope.Data.Object)
	default:
		// Unhandled event type: no-op, fall through to commit/200.
	}

	if handlerErr != nil {
		log.Printf("stripe webhook: %s: %v", envelope.Type, handlerErr)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("stripe webhook: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not process webhook")
		return
	}

	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}

type checkoutSessionPayload struct {
	ID              string `json:"id"`
	Mode            string `json:"mode"`
	Customer        string `json:"customer"`
	CustomerDetails *struct {
		Email string `json:"email"`
	} `json:"customer_details"`
	PaymentIntent string            `json:"payment_intent"`
	Subscription  string            `json:"subscription"`
	Metadata      map[string]string `json:"metadata"`
}

func upsertCustomer(ctx context.Context, tx pgx.Tx, stripeCustomerID, email string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2)
		ON CONFLICT (stripe_customer_id) DO UPDATE SET email = EXCLUDED.email
		RETURNING id
	`, email, stripeCustomerID).Scan(&id)
	return id, err
}

func handleCheckoutSessionCompleted(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	var session checkoutSessionPayload
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}

	var email string
	if session.CustomerDetails != nil {
		email = session.CustomerDetails.Email
	}

	switch session.Mode {
	case "payment":
		customerID, err := upsertCustomer(ctx, tx, session.Customer, email)
		if err != nil {
			return err
		}

		boxPlanID, err := strconv.ParseInt(session.Metadata["box_plan_id"], 10, 64)
		if err != nil {
			return errors.New("checkout.session.completed: missing or invalid metadata.box_plan_id")
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_payment_intent_id)
			VALUES ($1, $2, 'one_off', $3)
		`, boxPlanID, customerID, session.PaymentIntent)
		return err

	case "subscription":
		customerID, err := upsertCustomer(ctx, tx, session.Customer, email)
		if err != nil {
			return err
		}

		client, err := stripe.FromEnv()
		if err != nil {
			return err
		}
		sub, err := client.GetSubscription(ctx, session.Subscription)
		if err != nil {
			return err
		}
		if len(sub.Items.Data) == 0 {
			return errors.New("checkout.session.completed: subscription has no items")
		}

		var subscriptionPlanID int64
		if err := tx.QueryRow(ctx,
			`SELECT id FROM subscription_plans WHERE active = true LIMIT 1`,
		).Scan(&subscriptionPlanID); err != nil {
			return err
		}

		theme := session.Metadata["theme"]
		var themePtr *string
		if theme != "" {
			themePtr = &theme
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, theme, current_level, current_period_end)
			VALUES ($1, $2, $3, $4, $5, 1, to_timestamp($6))
		`, customerID, subscriptionPlanID, sub.ID, sub.Status, themePtr, sub.Items.Data[0].CurrentPeriodEnd)
		return err
	}

	return nil
}

type invoicePayload struct {
	ID     string `json:"id"`
	Parent *struct {
		SubscriptionDetails *struct {
			Subscription string `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
}

func invoiceSubscriptionID(raw json.RawMessage) (string, error) {
	var invoice invoicePayload
	if err := json.Unmarshal(raw, &invoice); err != nil {
		return "", err
	}
	if invoice.Parent == nil || invoice.Parent.SubscriptionDetails == nil {
		return "", nil
	}
	return invoice.Parent.SubscriptionDetails.Subscription, nil
}

func handleInvoicePaid(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	var invoice invoicePayload
	if err := json.Unmarshal(raw, &invoice); err != nil {
		return err
	}
	subID, err := invoiceSubscriptionID(raw)
	if err != nil {
		return err
	}
	if subID == "" {
		// Not a subscription invoice (e.g. a manual invoice) — out of scope.
		return nil
	}

	var localSubscriptionID int64
	var customerID int64
	var theme *string
	var currentLevel int
	err = tx.QueryRow(ctx,
		`SELECT id, customer_id, theme, current_level FROM subscriptions WHERE stripe_subscription_id = $1 FOR UPDATE`,
		subID,
	).Scan(&localSubscriptionID, &customerID, &theme, &currentLevel)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			log.Printf("invoice.paid: no local subscription for stripe_subscription_id=%s", subID)
			return nil
		}
		return err
	}

	var boxPlanID int64
	if theme == nil {
		err = tx.QueryRow(ctx,
			`SELECT id FROM box_plans WHERE active = true ORDER BY random() LIMIT 1`,
		).Scan(&boxPlanID)
	} else {
		err = tx.QueryRow(ctx,
			`SELECT id FROM box_plans WHERE active = true AND theme = $1 AND level = $2`,
			*theme, currentLevel,
		).Scan(&boxPlanID)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			log.Printf("invoice.paid: no active box_plan for subscription %d (theme=%v, level=%d)", localSubscriptionID, theme, currentLevel)
			return nil
		}
		return err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO orders (box_plan_id, subscription_id, customer_id, order_type, stripe_invoice_id)
		VALUES ($1, $2, $3, 'subscription', $4)
	`, boxPlanID, localSubscriptionID, customerID, invoice.ID); err != nil {
		return err
	}

	_, err = tx.Exec(ctx,
		`UPDATE subscriptions SET current_level = LEAST(current_level + 1, 3), updated_at = now() WHERE id = $1`,
		localSubscriptionID,
	)
	return err
}

func handleInvoicePaymentFailed(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	subID, err := invoiceSubscriptionID(raw)
	if err != nil {
		return err
	}
	if subID == "" {
		return nil
	}

	// TODO(#33): trigger the payment-failed email.
	_, err = tx.Exec(ctx,
		`UPDATE subscriptions SET status = 'past_due', updated_at = now() WHERE stripe_subscription_id = $1`,
		subID,
	)
	return err
}

func handleSubscriptionStatusChange(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	var sub stripe.Subscription
	if err := json.Unmarshal(raw, &sub); err != nil {
		return err
	}
	if len(sub.Items.Data) == 0 {
		return errors.New("customer.subscription event: subscription has no items")
	}

	_, err := tx.Exec(ctx, `
		UPDATE subscriptions SET status = $1, current_period_end = to_timestamp($2), updated_at = now()
		WHERE stripe_subscription_id = $3
	`, sub.Status, sub.Items.Data[0].CurrentPeriodEnd, sub.ID)
	return err
}
