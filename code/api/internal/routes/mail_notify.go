package routes

import (
	"context"
	"encoding/json"
	"log"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/mail"
)

const (
	emailKindOrderConfirmation = "order_confirmation"
	emailKindOrderShipped      = "order_shipped"
	mailSendTimeout            = 10 * time.Second
)

// Every function below is best-effort: a mail problem is logged and
// swallowed, so it can never fail or retry the Stripe webhook nor the
// back-office action that triggered it. email_log (kind, ref) makes each
// email once-only, so a replayed event or a second click never resends.

func mailContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), mailSendTimeout)
}

func claimEmail(ctx context.Context, pool *pgxpool.Pool, kind string, orderID int64) (bool, error) {
	tag, err := pool.Exec(ctx,
		`INSERT INTO email_log (kind, ref) VALUES ($1, $2) ON CONFLICT (kind, ref) DO NOTHING`,
		kind, strconv.FormatInt(orderID, 10),
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func releaseEmail(ctx context.Context, pool *pgxpool.Pool, kind string, orderID int64) {
	if _, err := pool.Exec(ctx, `DELETE FROM email_log WHERE kind = $1 AND ref = $2`, kind, strconv.FormatInt(orderID, 10)); err != nil {
		log.Printf("mail: release %s for order %d: %v", kind, orderID, err)
	}
}

type orderMailData struct {
	email, name, currency, trackingCode, trackingURL string
	planName                                         string
	amountCents                                      *int64
	ship                                             mail.Address
}

func loadOrderMailData(ctx context.Context, pool *pgxpool.Pool, orderID int64) (orderMailData, error) {
	var d orderMailData
	var name, shipName, line1, line2, zip, city, country, currency, trackingCode, trackingURL *string
	var cents *int32
	err := pool.QueryRow(ctx, `
		SELECT c.email, c.name, o.shipping_name, o.shipping_line1, o.shipping_line2, o.shipping_postal_code,
			o.shipping_city, o.shipping_country, o.currency, o.amount_cents, o.tracking_code, o.tracking_url, bp.name
		FROM orders o
		JOIN customers c ON c.id = o.customer_id
		JOIN box_plans bp ON bp.id = o.box_plan_id
		WHERE o.id = $1
	`, orderID).Scan(&d.email, &name, &shipName, &line1, &line2, &zip, &city, &country, &currency, &cents, &trackingCode, &trackingURL, &d.planName)
	if err != nil {
		return d, err
	}
	d.name = customerDisplayName(name, shipName, "")
	d.currency = strOrEmpty(currency)
	d.trackingCode = strOrEmpty(trackingCode)
	d.trackingURL = strOrEmpty(trackingURL)
	if cents != nil {
		v := int64(*cents)
		d.amountCents = &v
	}
	d.ship = mail.Address{
		Name: strOrEmpty(shipName), Line1: strOrEmpty(line1), Line2: strOrEmpty(line2),
		PostalCode: strOrEmpty(zip), City: strOrEmpty(city), Country: strOrEmpty(country),
	}
	return d, nil
}

func loadOrderMailItems(ctx context.Context, pool *pgxpool.Pool, orderID int64, fallbackName string, fallbackCents *int64) ([]mail.OrderItem, error) {
	rows, err := pool.Query(ctx, `
		SELECT bp.name, oi.quantity, oi.unit_price_cents
		FROM order_items oi JOIN box_plans bp ON bp.id = oi.box_plan_id
		WHERE oi.order_id = $1 ORDER BY oi.id
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []mail.OrderItem
	for rows.Next() {
		var it mail.OrderItem
		if err := rows.Scan(&it.Name, &it.Quantity, &it.UnitPriceCents); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		it := mail.OrderItem{Name: fallbackName, Quantity: 1}
		if fallbackCents != nil {
			it.UnitPriceCents = *fallbackCents
		}
		items = append(items, it)
	}
	return items, nil
}

func sendOrderConfirmationEmail(parent context.Context, pool *pgxpool.Pool, orderID int64) {
	ctx, cancel := mailContext(parent)
	defer cancel()
	svc := mail.Default(ctx)
	if !svc.Enabled() {
		return
	}
	claimed, err := claimEmail(ctx, pool, emailKindOrderConfirmation, orderID)
	if err != nil {
		log.Printf("mail: claim order confirmation %d: %v", orderID, err)
		return
	}
	if !claimed {
		return
	}
	if err := deliverOrderConfirmation(ctx, pool, svc, orderID); err != nil {
		log.Printf("mail: order confirmation %d: %v", orderID, err)
		releaseEmail(ctx, pool, emailKindOrderConfirmation, orderID)
	}
}

func deliverOrderConfirmation(ctx context.Context, pool *pgxpool.Pool, svc *mail.Service, orderID int64) error {
	d, err := loadOrderMailData(ctx, pool, orderID)
	if err != nil {
		return err
	}
	items, err := loadOrderMailItems(ctx, pool, orderID, d.planName, d.amountCents)
	if err != nil {
		return err
	}
	return svc.SendOrderConfirmation(ctx, mail.OrderConfirmation{
		To: d.email, Name: d.name, OrderNumber: orderName(orderID), Items: items,
		TotalCents: d.amountCents, Currency: d.currency, Shipping: d.ship,
	})
}

func sendOrderShippedEmail(parent context.Context, pool *pgxpool.Pool, orderID int64) {
	ctx, cancel := mailContext(parent)
	defer cancel()
	svc := mail.Default(ctx)
	if !svc.Enabled() {
		return
	}
	claimed, err := claimEmail(ctx, pool, emailKindOrderShipped, orderID)
	if err != nil {
		log.Printf("mail: claim order shipped %d: %v", orderID, err)
		return
	}
	if !claimed {
		return
	}
	if err := deliverOrderShipped(ctx, pool, svc, orderID); err != nil {
		log.Printf("mail: order shipped %d: %v", orderID, err)
		releaseEmail(ctx, pool, emailKindOrderShipped, orderID)
	}
}

func deliverOrderShipped(ctx context.Context, pool *pgxpool.Pool, svc *mail.Service, orderID int64) error {
	d, err := loadOrderMailData(ctx, pool, orderID)
	if err != nil {
		return err
	}
	return svc.SendOrderShipped(ctx, mail.OrderShipped{
		To: d.email, Name: d.name, OrderNumber: orderName(orderID),
		TrackingURL: d.trackingURL, TrackingCode: d.trackingCode, Shipping: d.ship,
	})
}

// notifyAfterWebhookCommit runs once the webhook transaction is committed,
// so an email is never sent for a rolled-back event.
func notifyAfterWebhookCommit(ctx context.Context, pool *pgxpool.Pool, eventType string, raw json.RawMessage) {
	if !mail.Default(ctx).Enabled() {
		return
	}
	var paymentIntent, checkoutSession, invoice any
	switch eventType {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		var s checkoutSessionPayload
		if err := json.Unmarshal(raw, &s); err != nil {
			return
		}
		if s.PaymentStatus != "paid" && s.PaymentStatus != "no_payment_required" {
			return
		}
		paymentIntent, checkoutSession, invoice = nullIfEmpty(s.PaymentIntent), nullIfEmpty(s.ID), nullIfEmpty(s.Invoice)
	case "invoice.paid":
		var inv invoicePayload
		if err := json.Unmarshal(raw, &inv); err != nil {
			return
		}
		invoice = nullIfEmpty(inv.ID)
	default:
		return
	}

	lookupCtx, cancel := mailContext(ctx)
	defer cancel()
	rows, err := pool.Query(lookupCtx, `
		SELECT id FROM orders
		WHERE stripe_payment_intent_id = $1 OR stripe_checkout_session_id = $2 OR stripe_invoice_id = $3
		ORDER BY id
	`, paymentIntent, checkoutSession, invoice)
	if err != nil {
		log.Printf("mail: find orders for %s: %v", eventType, err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			log.Printf("mail: scan orders for %s: %v", eventType, err)
			break
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		sendOrderConfirmationEmail(ctx, pool, id)
	}
}
