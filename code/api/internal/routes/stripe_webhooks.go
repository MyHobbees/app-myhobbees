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
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/stripe"
	"github.com/myhobbees/api/internal/subscription"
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

	if err := stripe.VerifyWebhookSignature(body, strings.Join(req.Header.Values("Stripe-Signature"), ","), secret); err != nil {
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
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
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

	notifyAfterWebhookCommit(ctx, pool, envelope.Type, envelope.Data.Object)
	autoPurchaseLabelsAfterWebhookCommit(ctx, pool, envelope.Type, envelope.Data.Object)

	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}

type stripeShippingDetails struct {
	Name    string `json:"name"`
	Address *struct {
		Line1      string `json:"line1"`
		Line2      string `json:"line2"`
		PostalCode string `json:"postal_code"`
		City       string `json:"city"`
		State      string `json:"state"`
		Country    string `json:"country"`
	} `json:"address"`
}

func (s checkoutSessionPayload) taxCents() *int64 {
	if s.TotalDetails == nil {
		return nil
	}
	return &s.TotalDetails.AmountTax
}

type checkoutSessionPayload struct {
	ID              string `json:"id"`
	Mode            string `json:"mode"`
	Customer        string `json:"customer"`
	CustomerDetails *struct {
		Email string `json:"email"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
	} `json:"customer_details"`
	PaymentIntent  string `json:"payment_intent"`
	Subscription   string `json:"subscription"`
	Invoice        string `json:"invoice"`
	PaymentStatus  string `json:"payment_status"`
	AmountTotal    *int64 `json:"amount_total"`
	AmountSubtotal *int64 `json:"amount_subtotal"`
	TotalDetails   *struct {
		AmountTax int64 `json:"amount_tax"`
	} `json:"total_details"`
	Currency        string                 `json:"currency"`
	Metadata        map[string]string      `json:"metadata"`
	ShippingDetails *stripeShippingDetails `json:"shipping_details"`
	CollectedInfo   *struct {
		ShippingDetails *stripeShippingDetails `json:"shipping_details"`
	} `json:"collected_information"`
}

type shippingAddress struct {
	Name       string
	Line1      string
	Line2      string
	PostalCode string
	City       string
	State      string
	Country    string
	Phone      string
}

func (s checkoutSessionPayload) shipping() shippingAddress {
	var phone string
	if s.CustomerDetails != nil {
		phone = s.CustomerDetails.Phone
	}
	details := s.ShippingDetails
	if details == nil && s.CollectedInfo != nil {
		details = s.CollectedInfo.ShippingDetails
	}
	if details == nil || details.Address == nil {
		return shippingAddress{Phone: phone}
	}
	a := details.Address
	return shippingAddress{
		Name: details.Name, Line1: a.Line1, Line2: a.Line2,
		PostalCode: a.PostalCode, City: a.City, State: a.State, Country: a.Country, Phone: phone,
	}
}

func upsertCustomer(ctx context.Context, tx pgx.Tx, stripeCustomerID, email, name string, ship shippingAddress) (int64, error) {
	if _, err := tx.Exec(ctx, `
		UPDATE customers SET stripe_customer_id = $2
		WHERE email = $1 AND stripe_customer_id <> $2
			AND NOT EXISTS (SELECT 1 FROM customers WHERE stripe_customer_id = $2)
	`, email, stripeCustomerID); err != nil {
		return 0, err
	}

	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO customers (email, stripe_customer_id, name, shipping_name, shipping_line1, shipping_line2, shipping_postal_code, shipping_city, shipping_state, shipping_country, shipping_phone)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (stripe_customer_id) DO UPDATE SET
			email = EXCLUDED.email,
			name = COALESCE(EXCLUDED.name, customers.name),
			shipping_name = COALESCE(EXCLUDED.shipping_name, customers.shipping_name),
			shipping_line1 = COALESCE(EXCLUDED.shipping_line1, customers.shipping_line1),
			shipping_line2 = CASE WHEN EXCLUDED.shipping_line1 IS NULL THEN customers.shipping_line2 ELSE EXCLUDED.shipping_line2 END,
			shipping_postal_code = COALESCE(EXCLUDED.shipping_postal_code, customers.shipping_postal_code),
			shipping_city = COALESCE(EXCLUDED.shipping_city, customers.shipping_city),
			shipping_state = CASE WHEN EXCLUDED.shipping_line1 IS NULL THEN customers.shipping_state ELSE EXCLUDED.shipping_state END,
			shipping_country = COALESCE(EXCLUDED.shipping_country, customers.shipping_country),
			shipping_phone = COALESCE(EXCLUDED.shipping_phone, customers.shipping_phone)
		RETURNING id
	`, email, stripeCustomerID, nullIfEmpty(name), nullIfEmpty(ship.Name), nullIfEmpty(ship.Line1), nullIfEmpty(ship.Line2),
		nullIfEmpty(ship.PostalCode), nullIfEmpty(ship.City), nullIfEmpty(ship.State), nullIfEmpty(ship.Country), nullIfEmpty(ship.Phone)).Scan(&id)
	return id, err
}

func handleCheckoutSessionCompleted(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	var session checkoutSessionPayload
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}

	var email, name string
	if session.CustomerDetails != nil {
		email = session.CustomerDetails.Email
		name = session.CustomerDetails.Name
	}
	ship := session.shipping()

	switch session.Mode {
	case "payment":
		customerID, err := upsertCustomer(ctx, tx, session.Customer, email, name, ship)
		if err != nil {
			return err
		}

		items, err := parseCartMetadata(ctx, tx, session.Metadata)
		if err != nil {
			return err
		}

		var orderID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_payment_intent_id, amount_cents, currency,
				shipping_name, shipping_line1, shipping_line2, shipping_postal_code, shipping_city, shipping_state, shipping_country, shipping_phone, tax_cents)
			VALUES ($1, $2, 'one_off', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			ON CONFLICT (stripe_payment_intent_id) DO NOTHING
			RETURNING id
		`, items[0].BoxPlanID, customerID, session.PaymentIntent, session.AmountTotal, nullIfEmpty(session.Currency),
			nullIfEmpty(ship.Name), nullIfEmpty(ship.Line1), nullIfEmpty(ship.Line2), nullIfEmpty(ship.PostalCode),
			nullIfEmpty(ship.City), nullIfEmpty(ship.State), nullIfEmpty(ship.Country), nullIfEmpty(ship.Phone), session.taxCents()).Scan(&orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return provisionAppUserIfPaid(ctx, tx, customerID, session.PaymentStatus)
		}
		if err != nil {
			return err
		}

		for _, item := range items {
			if _, err := tx.Exec(ctx, `
				INSERT INTO order_items (order_id, box_plan_id, quantity, unit_price_cents)
				VALUES ($1, $2, $3, $4)
			`, orderID, item.BoxPlanID, item.Quantity, item.UnitCents); err != nil {
				return err
			}
		}
		return provisionAppUserIfPaid(ctx, tx, customerID, session.PaymentStatus)

	case "subscription":
		customerID, err := upsertCustomer(ctx, tx, session.Customer, email, name, ship)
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

		subscriptionPlanID, kind, err := resolveSubscriptionPlan(ctx, tx, session.Metadata, sub.Items.Data[0].Price.ID)
		if err != nil {
			return err
		}

		var localSubscriptionID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, theme, current_level, current_period_end)
			VALUES ($1, $2, $3, $4, NULL, 1, to_timestamp($5))
			ON CONFLICT (stripe_subscription_id) DO UPDATE SET updated_at = now()
			RETURNING id
		`, customerID, subscriptionPlanID, sub.ID, sub.Status, sub.Items.Data[0].CurrentPeriodEnd).Scan(&localSubscriptionID)
		if err != nil {
			return err
		}

		if session.PaymentStatus != "paid" && session.PaymentStatus != "no_payment_required" {
			return nil
		}
		if session.Invoice == "" {
			return errors.New("checkout.session.completed: paid subscription session has no invoice")
		}

		if kind != "box" || session.Metadata["cart"] != "" {
			if err := provisionAppUser(ctx, tx, customerID); err != nil {
				return err
			}
		}

		var boxes []cartItem
		if session.Metadata["cart"] != "" {
			boxes, err = parseCartMetadata(ctx, tx, session.Metadata)
			if err != nil {
				return err
			}
		}

		subscriptionAmount := session.AmountTotal
		subscriptionTax := session.taxCents()
		var boxesTax *int64
		var boxesTotal, boxesPaid int64
		for _, item := range boxes {
			boxesTotal += int64(item.Quantity) * int64(item.UnitCents)
		}
		boxesPaid = boxesTotal
		if boxesTotal > 0 && subscriptionAmount != nil {
			total := *subscriptionAmount
			if session.AmountSubtotal != nil && *session.AmountSubtotal > 0 {
				boxesPaid = (boxesTotal*total + *session.AmountSubtotal/2) / *session.AmountSubtotal
			}
			if boxesPaid > total {
				boxesPaid = total
			}
			remainder := total - boxesPaid
			subscriptionAmount = &remainder
			if subscriptionTax != nil && total > 0 {
				boxesShare := (*subscriptionTax*boxesPaid + total/2) / total
				remainderTax := *subscriptionTax - boxesShare
				subscriptionTax, boxesTax = &remainderTax, &boxesShare
			}
		}

		if err := createSubscriptionOrder(ctx, tx, localSubscriptionID, customerID, kind, nil, 1, nil, session.Invoice, subscriptionAmount, subscriptionTax, session.Currency); err != nil {
			return err
		}
		if len(boxes) == 0 {
			return nil
		}
		return createCartBoxOrder(ctx, tx, customerID, session.ID, boxes, boxesPaid, boxesTax, session.Currency, ship)
	}

	return nil
}

func createCartBoxOrder(ctx context.Context, tx pgx.Tx, customerID int64, checkoutSessionID string, items []cartItem, totalCents int64, taxCents *int64, currency string, ship shippingAddress) error {
	var orderID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_checkout_session_id, amount_cents, currency,
			shipping_name, shipping_line1, shipping_line2, shipping_postal_code, shipping_city, shipping_state, shipping_country, shipping_phone, tax_cents)
		VALUES ($1, $2, 'one_off', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (stripe_checkout_session_id) DO NOTHING
		RETURNING id
	`, items[0].BoxPlanID, customerID, checkoutSessionID, totalCents, nullIfEmpty(currency),
		nullIfEmpty(ship.Name), nullIfEmpty(ship.Line1), nullIfEmpty(ship.Line2), nullIfEmpty(ship.PostalCode),
		nullIfEmpty(ship.City), nullIfEmpty(ship.State), nullIfEmpty(ship.Country), nullIfEmpty(ship.Phone), taxCents).Scan(&orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	for _, item := range items {
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_items (order_id, box_plan_id, quantity, unit_price_cents)
			VALUES ($1, $2, $3, $4)
		`, orderID, item.BoxPlanID, item.Quantity, item.UnitCents); err != nil {
			return err
		}
	}
	return nil
}

type invoicePayload struct {
	ID         string `json:"id"`
	AmountPaid *int64 `json:"amount_paid"`
	AmountDue  *int64 `json:"amount_due"`
	TotalTaxes []struct {
		Amount int64 `json:"amount"`
	} `json:"total_taxes"`
	Currency      string `json:"currency"`
	BillingReason string `json:"billing_reason"`
	Parent        *struct {
		SubscriptionDetails *struct {
			Subscription string `json:"subscription"`
		} `json:"subscription_details"`
	} `json:"parent"`
	NextPaymentAttempt *int64 `json:"next_payment_attempt"`
}

func (i invoicePayload) taxCents() *int64 {
	if i.TotalTaxes == nil {
		return nil
	}
	var sum int64
	for _, t := range i.TotalTaxes {
		sum += t.Amount
	}
	return &sum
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
	var override *int
	var kind string
	err = tx.QueryRow(ctx, `
		SELECT s.id, s.customer_id, s.theme, s.current_level, s.next_level_override, sp.kind
		FROM subscriptions s
		JOIN subscription_plans sp ON sp.id = s.subscription_plan_id
		WHERE s.stripe_subscription_id = $1
		FOR UPDATE OF s`,
		subID,
	).Scan(&localSubscriptionID, &customerID, &theme, &currentLevel, &override, &kind)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			log.Printf("invoice.paid: no local subscription for stripe_subscription_id=%s (billing_reason=%s)", subID, invoice.BillingReason)
			return nil
		}
		return err
	}

	if kind != "box" {
		if err := provisionAppUser(ctx, tx, customerID); err != nil {
			return err
		}
	}

	if invoice.BillingReason == "subscription_create" {
		override = nil
	}

	return createSubscriptionOrder(ctx, tx, localSubscriptionID, customerID, kind, theme, currentLevel, override, invoice.ID, invoice.AmountPaid, invoice.taxCents(), invoice.Currency)
}

// --- Subscription order creation ---

func createSubscriptionOrder(ctx context.Context, tx pgx.Tx, localSubscriptionID, customerID int64, kind string, theme *string, currentLevel int, override *int, invoiceID string, amountCents, taxCents *int64, currency string) error {
	if kind == "app_only" {
		return nil
	}

	var err error
	var boxPlanID int64
	boxLevel, advanceChain := subscription.RenewalBoxLevel(currentLevel, override)
	if theme == nil {
		err = tx.QueryRow(ctx,
			`SELECT id FROM box_plans WHERE active = true ORDER BY random() LIMIT 1`,
		).Scan(&boxPlanID)
	} else {
		err = tx.QueryRow(ctx,
			`SELECT id FROM box_plans WHERE active = true AND theme = $1 AND level = $2`,
			*theme, boxLevel,
		).Scan(&boxPlanID)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			log.Printf("subscription order: no active box_plan for subscription %d (theme=%v, level=%d)", localSubscriptionID, theme, boxLevel)
			return nil
		}
		return err
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO orders (box_plan_id, subscription_id, customer_id, order_type, stripe_invoice_id, amount_cents, currency,
			shipping_name, shipping_line1, shipping_line2, shipping_postal_code, shipping_city, shipping_state, shipping_country, shipping_phone, tax_cents)
		SELECT $1, $2, $3, 'subscription', $4, $5, $6,
			shipping_name, shipping_line1, shipping_line2, shipping_postal_code, shipping_city, shipping_state, shipping_country, shipping_phone, $7
		FROM customers WHERE id = $3
		ON CONFLICT (stripe_invoice_id) DO NOTHING
	`, boxPlanID, localSubscriptionID, customerID, invoiceID, amountCents, nullIfEmpty(currency), taxCents)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}

	if theme == nil {
		return nil
	}
	if !advanceChain {
		_, err = tx.Exec(ctx,
			`UPDATE subscriptions SET next_level_override = NULL, updated_at = now() WHERE id = $1`,
			localSubscriptionID,
		)
		return err
	}
	_, err = tx.Exec(ctx,
		`UPDATE subscriptions SET current_level = LEAST(current_level + 1, 3), updated_at = now() WHERE id = $1`,
		localSubscriptionID,
	)
	return err
}

// --- Checkout metadata ---

type cartItem struct {
	BoxPlanID int64
	Quantity  int
	UnitCents int
}

func parseCartMetadata(ctx context.Context, tx pgx.Tx, metadata map[string]string) ([]cartItem, error) {
	if raw := metadata["cart"]; raw != "" {
		var items []cartItem
		for _, part := range strings.Split(raw, ",") {
			fields := strings.Split(part, ":")
			if len(fields) != 3 {
				return nil, errors.New("checkout.session.completed: invalid metadata.cart")
			}
			boxPlanID, err1 := strconv.ParseInt(fields[0], 10, 64)
			quantity, err2 := strconv.Atoi(fields[1])
			unitCents, err3 := strconv.Atoi(fields[2])
			if err1 != nil || err2 != nil || err3 != nil {
				return nil, errors.New("checkout.session.completed: invalid metadata.cart")
			}
			items = append(items, cartItem{BoxPlanID: boxPlanID, Quantity: quantity, UnitCents: unitCents})
		}
		return items, nil
	}

	boxPlanID, err := strconv.ParseInt(metadata["box_plan_id"], 10, 64)
	if err != nil {
		return nil, errors.New("checkout.session.completed: missing or invalid metadata.cart or metadata.box_plan_id")
	}
	var unitCents int
	if err := tx.QueryRow(ctx, `SELECT price_cents FROM box_plans WHERE id = $1`, boxPlanID).Scan(&unitCents); err != nil {
		return nil, err
	}
	return []cartItem{{BoxPlanID: boxPlanID, Quantity: 1, UnitCents: unitCents}}, nil
}

func resolveSubscriptionPlan(ctx context.Context, tx pgx.Tx, metadata map[string]string, stripePriceID string) (id int64, kind string, err error) {
	if raw := metadata["subscription_plan_id"]; raw != "" {
		planID, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil {
			return 0, "", errors.New("checkout.session.completed: invalid metadata.subscription_plan_id")
		}
		err = tx.QueryRow(ctx, `SELECT id, kind FROM subscription_plans WHERE id = $1`, planID).Scan(&id, &kind)
		return id, kind, err
	}
	if stripePriceID == "" {
		return 0, "", errors.New("checkout.session.completed: cannot resolve the subscription plan")
	}
	err = tx.QueryRow(ctx, `SELECT id, kind FROM subscription_plans WHERE stripe_price_id = $1`, stripePriceID).Scan(&id, &kind)
	return id, kind, err
}

func handleInvoicePaymentFailed(ctx context.Context, tx pgx.Tx, raw json.RawMessage) error {
	subID, err := invoiceSubscriptionID(raw)
	if err != nil {
		return err
	}
	if subID == "" {
		return nil
	}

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
