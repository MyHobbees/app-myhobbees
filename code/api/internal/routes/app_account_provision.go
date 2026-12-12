package routes

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/entitlements"
	"github.com/myhobbees/api/internal/mail"
	"github.com/myhobbees/api/internal/stripe"
)

const (
	emailKindAccountActivation    = "account_activation"
	emailKindPaymentFailed        = "payment_failed"
	emailKindSubscriptionCanceled = "subscription_canceled"
)

var usernameUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

func provisionAppUser(ctx context.Context, tx pgx.Tx, customerID int64) error {
	var email string
	var name, shippingName *string
	if err := tx.QueryRow(ctx, `SELECT email, name, shipping_name FROM customers WHERE id = $1`, customerID).Scan(&email, &name, &shippingName); err != nil {
		return err
	}
	email = normalizeAppEmail(email)
	if email == "" {
		log.Printf("app account: customer %d has no email, no app user created", customerID)
		return nil
	}
	local, _, _ := strings.Cut(email, "@")
	displayName := customerDisplayName(name, shippingName, local)
	base := strings.Trim(usernameUnsafe.ReplaceAllString(local, "_"), "_")
	if len(base) > 20 {
		base = base[:20]
	}
	if base == "" {
		base = "user"
	}
	username := base + "_" + strconv.FormatInt(customerID, 10)

	tag, err := tx.Exec(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, $2, $3, $4, 'pending_activation')
		ON CONFLICT DO NOTHING
	`, customerID, email, displayName, username)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_users WHERE customer_id = $1)`, customerID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			log.Printf("app account: customer %d not provisioned, email or username already taken", customerID)
		}
	}
	return nil
}

func provisionAppUserIfPaid(ctx context.Context, tx pgx.Tx, customerID int64, paymentStatus string) error {
	if paymentStatus != "paid" && paymentStatus != "no_payment_required" {
		return nil
	}
	return provisionAppUser(ctx, tx, customerID)
}

func claimEmailRef(ctx context.Context, pool *pgxpool.Pool, kind, ref string) (bool, error) {
	tag, err := pool.Exec(ctx,
		`INSERT INTO email_log (kind, ref) VALUES ($1, $2) ON CONFLICT (kind, ref) DO NOTHING`,
		kind, ref,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func releaseEmailRef(pool *pgxpool.Pool, kind, ref string) {
	ctx, cancel := mailContext(context.Background())
	defer cancel()
	if _, err := pool.Exec(ctx, `DELETE FROM email_log WHERE kind = $1 AND ref = $2`, kind, ref); err != nil {
		log.Printf("mail: release %s for %s: %v", kind, ref, err)
	}
}

func sendOnce(parent context.Context, pool *pgxpool.Pool, kind, ref string, send func(ctx context.Context) error) {
	ctx, cancel := mailContext(parent)
	defer cancel()
	claimed, err := claimEmailRef(ctx, pool, kind, ref)
	if err != nil {
		log.Printf("mail: claim %s %s: %v", kind, ref, err)
		return
	}
	if !claimed {
		return
	}
	if err := send(ctx); err != nil {
		log.Printf("mail: %s %s: %s", kind, ref, mailErrorClass(err))
		releaseEmailRef(pool, kind, ref)
	}
}

func mailErrorClass(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "timeout"
	case errors.Is(err, mail.ErrDisabled):
		return "disabled"
	case errors.Is(err, pgx.ErrNoRows):
		return "not_found"
	default:
		return "send_failed"
	}
}

func reissueAppActivation(ctx, mailCtx context.Context, pool *pgxpool.Pool, svc *mail.Service, appUserID int64, name, address string) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("app auth: activation reissue %d: begin", appUserID)
		return
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `
		UPDATE app_user_tokens SET consumed_at = NOW()
		WHERE app_user_id = $1 AND purpose = $2 AND consumed_at IS NULL
	`, appUserID, appTokenPurposeActivation); err != nil {
		log.Printf("app auth: activation reissue %d: invalidate", appUserID)
		return
	}
	token, err := IssueAppUserToken(ctx, tx, appUserID, appTokenPurposeActivation, AppActivationTTL)
	if err != nil {
		log.Printf("app auth: activation reissue %d: token", appUserID)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("app auth: activation reissue %d: commit", appUserID)
		return
	}
	if err := svc.SendAccountActivation(mailCtx, mail.AccountActivation{To: address, Name: name, URL: appLink("/activer", token), Welcome: true}); err != nil {
		log.Printf("app auth: activation reissue %d: %s", appUserID, mailErrorClass(err))
	}
}

func sendPendingActivations(ctx context.Context, pool *pgxpool.Pool, stripeCustomerID, stripeSubscriptionID any) {
	lookupCtx, cancel := mailContext(ctx)
	rows, err := pool.Query(lookupCtx, `
		SELECT au.id
		FROM app_users au
		JOIN customers c ON c.id = au.customer_id
		WHERE au.status = 'pending_activation'
			AND (c.stripe_customer_id = $1
				OR c.id = (SELECT customer_id FROM subscriptions WHERE stripe_subscription_id = $2)
				OR LOWER(au.email) IN (
					SELECT LOWER(b.email) FROM customers b
					WHERE b.stripe_customer_id = $1
						OR b.id = (SELECT customer_id FROM subscriptions WHERE stripe_subscription_id = $2)))
		ORDER BY au.id
	`, stripeCustomerID, stripeSubscriptionID)
	if err != nil {
		cancel()
		log.Printf("mail: find pending app users: %v", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			log.Printf("mail: scan pending app users: %v", err)
			break
		}
		ids = append(ids, id)
	}
	rows.Close()
	cancel()
	for _, id := range ids {
		sendOnce(ctx, pool, emailKindAccountActivation, strconv.FormatInt(id, 10), func(c context.Context) error {
			return SendAppActivationEmail(c, pool, id)
		})
	}
}

func neverPaidSubscriptionStatus(status string) bool {
	return status == "incomplete" || status == "incomplete_expired"
}

func loadCatalogueAccess(ctx context.Context, pool *pgxpool.Pool, customerID int64) (entitlements.Access, bool) {
	var appUserID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM app_users WHERE customer_id = $1`, customerID).Scan(&appUserID); err != nil {
		return entitlements.Access{}, false
	}
	access, err := entitlements.CatalogueAccess(ctx, pool, appUserID)
	return access, err == nil
}

type subscriptionMailData struct {
	email, name, planName, status string
	customerID                    int64
}

func loadSubscriptionMailData(ctx context.Context, pool *pgxpool.Pool, stripeSubscriptionID string) (subscriptionMailData, error) {
	var d subscriptionMailData
	var name, shippingName *string
	err := pool.QueryRow(ctx, `
		SELECT c.email, c.name, c.shipping_name, sp.name, s.status, c.id
		FROM subscriptions s
		JOIN customers c ON c.id = s.customer_id
		JOIN subscription_plans sp ON sp.id = s.subscription_plan_id
		WHERE s.stripe_subscription_id = $1
	`, stripeSubscriptionID).Scan(&d.email, &name, &shippingName, &d.planName, &d.status, &d.customerID)
	if err != nil {
		return d, err
	}
	d.name = customerDisplayName(name, shippingName, "")
	return d, nil
}

func notifyAccountEmails(ctx context.Context, pool *pgxpool.Pool, eventType string, raw json.RawMessage) {
	switch eventType {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		var s checkoutSessionPayload
		if err := json.Unmarshal(raw, &s); err != nil {
			return
		}
		if s.PaymentStatus != "paid" && s.PaymentStatus != "no_payment_required" {
			return
		}
		sendPendingActivations(ctx, pool, nullIfEmpty(s.Customer), nullIfEmpty(s.Subscription))
	case "invoice.paid":
		subID, err := invoiceSubscriptionID(raw)
		if err != nil || subID == "" {
			return
		}
		sendPendingActivations(ctx, pool, nil, subID)
	case "invoice.payment_failed":
		notifyPaymentFailed(ctx, pool, raw)
	case "customer.subscription.deleted":
		notifySubscriptionCanceled(ctx, pool, raw)
	}
}

func notifyPaymentFailed(ctx context.Context, pool *pgxpool.Pool, raw json.RawMessage) {
	var inv invoicePayload
	if err := json.Unmarshal(raw, &inv); err != nil || inv.ID == "" {
		return
	}
	subID, err := invoiceSubscriptionID(raw)
	if err != nil || subID == "" {
		return
	}
	svc := mail.Default(ctx)
	sendOnce(ctx, pool, emailKindPaymentFailed, inv.ID, func(c context.Context) error {
		d, err := loadSubscriptionMailData(c, pool, subID)
		if err != nil {
			return err
		}
		return svc.SendPaymentFailed(c, mail.PaymentFailed{
			To: d.email, Name: d.name, PlanName: d.planName, AmountCents: inv.AmountDue, Currency: inv.Currency,
			WillRetry: inv.NextPaymentAttempt != nil,
		})
	})
}

func notifySubscriptionCanceled(ctx context.Context, pool *pgxpool.Pool, raw json.RawMessage) {
	var sub stripe.Subscription
	if err := json.Unmarshal(raw, &sub); err != nil || sub.ID == "" {
		return
	}
	if neverPaidSubscriptionStatus(sub.Status) {
		return
	}
	svc := mail.Default(ctx)
	sendOnce(ctx, pool, emailKindSubscriptionCanceled, sub.ID, func(c context.Context) error {
		d, err := loadSubscriptionMailData(c, pool, sub.ID)
		if err != nil {
			return err
		}
		if neverPaidSubscriptionStatus(d.status) {
			return nil
		}
		out := mail.SubscriptionCanceled{To: d.email, Name: d.name, PlanName: d.planName}
		if access, ok := loadCatalogueAccess(c, pool, d.customerID); ok && access.HasAccess && access.AccessUntil != nil {
			out.AccessUntil = access.AccessUntil
		}
		return svc.SendSubscriptionCanceled(c, out)
	})
}
