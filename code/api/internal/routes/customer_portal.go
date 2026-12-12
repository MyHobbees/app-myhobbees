package routes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/jwt"
	"github.com/myhobbees/api/internal/mail"
)

const (
	portalAudience        = "customer-portal"
	portalLinkTTL         = 30 * time.Minute
	portalLinkCooldown    = time.Minute
	portalMinDuration     = 750 * time.Millisecond
	emailKindPortalLink   = "customer_portal_link"
	emailKindPortalUsed   = "customer_portal_used"
	msgPortalRequested    = "Si ce compte existe, vous recevrez un email"
	msgPortalUnavailable  = "Could not open the customer portal"
	portalSubscriptionSQL = `EXISTS (SELECT 1 FROM subscriptions s WHERE s.customer_id = c.id)`
)

var CustomerPortalMinDuration = portalMinDuration

func shopPortalReturnURL() string {
	return strings.TrimRight(os.Getenv("WWW_SHOP_BASE_URL"), "/") + "/"
}

func appPortalReturnURL() string {
	return strings.TrimRight(os.Getenv("APP_BASE_URL"), "/") + "/"
}

func shopPortalLink(token string) string {
	return strings.TrimRight(os.Getenv("WWW_SHOP_BASE_URL"), "/") + "/gerer-mon-abonnement?token=" + token
}

func CustomerPortalRequest(w http.ResponseWriter, req *http.Request) {
	started := time.Now()
	var body struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	email := normalizeAppEmail(body.Email)
	respond := func() {
		time.Sleep(time.Until(started.Add(CustomerPortalMinDuration)))
		httpjson.OK(w, http.StatusOK, map[string]string{"message": msgPortalRequested})
	}

	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("customer portal: db pool: %v", err)
		respond()
		return
	}

	var (
		customerID       int64
		stripeCustomerID string
		address          string
		name             *string
	)
	err = pool.QueryRow(ctx, `
		SELECT c.id, c.stripe_customer_id, c.email, c.name FROM customers c
		WHERE LOWER(c.email) = $1 AND `+portalSubscriptionSQL+`
	`, email).Scan(&customerID, &stripeCustomerID, &address, &name)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("customer portal: lookup: %v", err)
		}
		respond()
		return
	}

	mailCtx, cancel := mailContext(ctx)
	defer cancel()
	svc := mail.Default(mailCtx)
	if !svc.Enabled() {
		respond()
		return
	}

	var claimed int64
	err = pool.QueryRow(ctx, `
		INSERT INTO email_log (kind, ref) VALUES ($1, $2)
		ON CONFLICT (kind, ref) DO UPDATE SET created_at = NOW()
		WHERE email_log.created_at < NOW() - $3 * INTERVAL '1 second'
		RETURNING id
	`, emailKindPortalLink, strconv.FormatInt(customerID, 10), int64(portalLinkCooldown.Seconds())).Scan(&claimed)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("customer portal: claim: %v", err)
		}
		respond()
		return
	}

	release := func() {
		if _, err := pool.Exec(mailCtx, `DELETE FROM email_log WHERE id = $1`, claimed); err != nil {
			log.Printf("customer portal: release: %v", err)
		}
	}
	token, err := jwt.Sign(os.Getenv("JWT_SECRET"), stripeCustomerID, address, false, portalAudience, portalLinkTTL)
	if err != nil {
		log.Printf("customer portal: sign: %v", err)
		release()
		respond()
		return
	}
	if err := svc.SendCustomerPortalLink(mailCtx, mail.CustomerPortalLink{
		To: address, Name: strOrEmpty(name), URL: shopPortalLink(token),
		ExpiresInMinutes: int(portalLinkTTL.Minutes()),
	}); err != nil {
		log.Printf("customer portal: send mail: %v", err)
		release()
	}
	respond()
}

func hasPortalCustomer(ctx context.Context, q AppUserDB, stripeCustomerID string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM customers c WHERE c.stripe_customer_id = $1 AND `+portalSubscriptionSQL+`)
	`, stripeCustomerID).Scan(&ok)
	return ok, err
}

func CustomerPortalSession(w http.ResponseWriter, req *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Token == "" {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}
	claims, err := jwt.Verify(os.Getenv("JWT_SECRET"), body.Token, portalAudience)
	if err != nil || claims.Subject == "" {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}

	client, ok := stripeClientOrError(w)
	if !ok {
		return
	}
	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("customer portal: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("customer portal: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}
	defer tx.Rollback(ctx)

	sum := sha256.Sum256([]byte(body.Token))
	tag, err := tx.Exec(ctx,
		`INSERT INTO email_log (kind, ref) VALUES ($1, $2) ON CONFLICT (kind, ref) DO NOTHING`,
		emailKindPortalUsed, hex.EncodeToString(sum[:]))
	if err != nil {
		log.Printf("customer portal: consume: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}
	if tag.RowsAffected() != 1 {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}
	active, err := hasPortalCustomer(ctx, tx, claims.Subject)
	if err != nil {
		log.Printf("customer portal: customer check: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}
	if !active {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}

	session, err := client.CreatePortalSession(ctx, claims.Subject, shopPortalReturnURL())
	if err != nil {
		log.Printf("customer portal: stripe session: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("customer portal: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]string{"url": session.URL})
}

func AppCustomerPortalSession(w http.ResponseWriter, req *http.Request) {
	principal, ok := auth.AppPrincipalFrom(req.Context())
	if !ok {
		httpjson.Error(w, http.StatusUnauthorized, "No principal")
		return
	}
	appUserID, err := strconv.ParseInt(principal.UserID, 10, 64)
	if err != nil {
		httpjson.Error(w, http.StatusUnauthorized, "Invalid principal")
		return
	}
	client, ok := stripeClientOrError(w)
	if !ok {
		return
	}
	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("customer portal: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}

	var stripeCustomerID string
	err = pool.QueryRow(ctx, `
		SELECT c.stripe_customer_id FROM app_users u
		JOIN customers c ON c.id = u.customer_id
		WHERE u.id = $1 AND u.status = 'active' AND `+portalSubscriptionSQL,
		appUserID).Scan(&stripeCustomerID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "No subscription")
		return
	}
	if err != nil {
		log.Printf("customer portal: app lookup: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}

	session, err := client.CreatePortalSession(ctx, stripeCustomerID, appPortalReturnURL())
	if err != nil {
		log.Printf("customer portal: stripe session: %v", err)
		httpjson.Error(w, http.StatusBadGateway, msgPortalUnavailable)
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]string{"url": session.URL})
}
