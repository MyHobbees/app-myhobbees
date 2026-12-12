package routes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/entitlements"
	"github.com/myhobbees/api/internal/gamification"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/mail"
)

const (
	appUserSearchLimit    = 50
	activationTokenTTL    = 72 * time.Hour
	activationPurpose     = "activation"
	appUserStatusPending  = "pending_activation"
	appUserStatusActive   = "active"
	appUserStatusDisabled = "disabled"
	activationURLEnv      = "APP_ACTIVATION_URL"
)

type appUserSummaryJSON struct {
	ID          string  `json:"id"`
	Email       string  `json:"email"`
	Username    string  `json:"username"`
	DisplayName string  `json:"displayName"`
	Status      string  `json:"status"`
	LastLoginAt *string `json:"lastLoginAt"`
	CreatedAt   string  `json:"createdAt"`
}

type appUserSubscriptionJSON struct {
	Status           string `json:"status"`
	CurrentPeriodEnd string `json:"currentPeriodEnd"`
}

type appUserProgressJSON struct {
	Points             int                    `json:"points"`
	Level              gamification.LevelInfo `json:"levelInfo"`
	TutorialsStarted   int                    `json:"tutorialsStarted"`
	TutorialsCompleted int                    `json:"tutorialsCompleted"`
	Badges             int                    `json:"badges"`
}

type appUserSanctionJSON struct {
	Action    string  `json:"action"`
	Reason    *string `json:"reason"`
	CreatedAt string  `json:"createdAt"`
}

type appUserDetailJSON struct {
	appUserSummaryJSON
	ActivatedAt     *string                   `json:"activatedAt"`
	CatalogueAccess entitlements.Access       `json:"catalogueAccess"`
	Subscriptions   []appUserSubscriptionJSON `json:"subscriptions"`
	Progress        appUserProgressJSON       `json:"progress"`
	SuspendedUntil  *string                   `json:"suspendedUntil"`
	Sanctions       []appUserSanctionJSON     `json:"sanctions"`
}

func AppUsers() chi.Router {
	r := chi.NewRouter()
	r.Get("/", listAppUsers)
	r.Get("/{id}", getAppUser)
	r.Post("/{id}/resend-access", resendAppUserAccess)
	r.Post("/{id}/disable", disableAppUser)
	r.Post("/{id}/enable", enableAppUser)
	return r
}

func AppUserStatus(ctx context.Context, userID string) (string, error) {
	id, err := strconv.ParseInt(userID, 10, 64)
	if err != nil {
		return "", auth.ErrAppUserUnknown
	}
	pool, err := db.Pool(ctx)
	if err != nil {
		return "", err
	}
	var status string
	err = pool.QueryRow(ctx, `SELECT status FROM app_users WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", auth.ErrAppUserUnknown
	}
	return status, err
}

func optTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := formatTime(*t)
	return &s
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func listAppUsers(w http.ResponseWriter, req *http.Request) {
	pool, err := db.Pool(req.Context())
	if err != nil {
		log.Printf("app-users: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app users")
		return
	}
	q := strings.TrimSpace(req.URL.Query().Get("q"))
	pattern := "%" + escapeLike(q) + "%"
	rows, err := pool.Query(req.Context(), `
		SELECT id, email, username, display_name, status, last_login_at, created_at
		FROM app_users
		WHERE $1 = '' OR email ILIKE $2 OR username ILIKE $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3
	`, q, pattern, appUserSearchLimit)
	if err != nil {
		log.Printf("app-users: list: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app users")
		return
	}
	defer rows.Close()
	out := []appUserSummaryJSON{}
	for rows.Next() {
		var s appUserSummaryJSON
		var id int64
		var lastLogin *time.Time
		var createdAt time.Time
		if err := rows.Scan(&id, &s.Email, &s.Username, &s.DisplayName, &s.Status, &lastLogin, &createdAt); err != nil {
			log.Printf("app-users: scan: %v", err)
			httpjson.Error(w, http.StatusBadGateway, "Could not load app users")
			return
		}
		s.ID = strconv.FormatInt(id, 10)
		s.LastLoginAt = optTime(lastLogin)
		s.CreatedAt = formatTime(createdAt)
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		log.Printf("app-users: rows: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app users")
		return
	}
	httpjson.OK(w, http.StatusOK, out)
}

func getAppUser(w http.ResponseWriter, req *http.Request) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	pool, err := db.Pool(req.Context())
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}
	ctx := req.Context()

	var d appUserDetailJSON
	var customerID int64
	var lastLogin, activated, suspended *time.Time
	var createdAt time.Time
	err = pool.QueryRow(ctx, `
		SELECT customer_id, email, username, display_name, status, last_login_at, activated_at, suspended_until, created_at
		FROM app_users WHERE id = $1
	`, id).Scan(&customerID, &d.Email, &d.Username, &d.DisplayName, &d.Status, &lastLogin, &activated, &suspended, &createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "App user not found")
		return
	}
	if err != nil {
		log.Printf("app-users: get %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}
	d.ID = strconv.FormatInt(id, 10)
	d.LastLoginAt = optTime(lastLogin)
	d.ActivatedAt = optTime(activated)
	d.SuspendedUntil = optTime(suspended)
	d.CreatedAt = formatTime(createdAt)

	if d.CatalogueAccess, err = entitlements.CatalogueAccess(ctx, pool, id); err != nil {
		log.Printf("app-users: access %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}

	d.Subscriptions = []appUserSubscriptionJSON{}
	subRows, err := pool.Query(ctx, `SELECT status, current_period_end FROM subscriptions WHERE customer_id = $1 ORDER BY created_at DESC, id DESC`, customerID)
	if err != nil {
		log.Printf("app-users: subscriptions %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}
	defer subRows.Close()
	for subRows.Next() {
		var s appUserSubscriptionJSON
		var end time.Time
		if err := subRows.Scan(&s.Status, &end); err != nil {
			httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
			return
		}
		s.CurrentPeriodEnd = formatTime(end)
		d.Subscriptions = append(d.Subscriptions, s)
	}
	if err := subRows.Err(); err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}

	err = pool.QueryRow(ctx, `
		SELECT
			(SELECT COALESCE(SUM(amount), 0) FROM xp_events WHERE app_user_id = $1),
			(SELECT COUNT(*) FROM tutorial_progress WHERE app_user_id = $1),
			(SELECT COUNT(*) FROM tutorial_progress WHERE app_user_id = $1 AND completed_at IS NOT NULL),
			(SELECT COUNT(*) FROM user_badges WHERE app_user_id = $1)
	`, id).Scan(&d.Progress.Points, &d.Progress.TutorialsStarted, &d.Progress.TutorialsCompleted, &d.Progress.Badges)
	if err != nil {
		log.Printf("app-users: progress %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}
	d.Progress.Level = gamification.LevelFor(d.Progress.Points)

	d.Sanctions = []appUserSanctionJSON{}
	sanRows, err := pool.Query(ctx, `
		SELECT action, reason, created_at FROM moderation_actions
		WHERE target_type = 'user' AND target_id = $1 ORDER BY created_at DESC, id DESC
	`, id)
	if err != nil {
		log.Printf("app-users: sanctions %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}
	defer sanRows.Close()
	for sanRows.Next() {
		var s appUserSanctionJSON
		var at time.Time
		if err := sanRows.Scan(&s.Action, &s.Reason, &at); err != nil {
			httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
			return
		}
		s.CreatedAt = formatTime(at)
		d.Sanctions = append(d.Sanctions, s)
	}
	if err := sanRows.Err(); err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Could not load app user")
		return
	}

	httpjson.OK(w, http.StatusOK, d)
}

func newActivationToken() (token, hash string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(sum[:]), nil
}

func activationLink(token string) (string, bool) {
	base := strings.TrimSpace(os.Getenv(activationURLEnv))
	if base == "" {
		return "", false
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "token=" + url.QueryEscape(token), true
}

func resendAppUserAccess(w http.ResponseWriter, req *http.Request) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	ctx := req.Context()
	svc := mail.Default(ctx)
	if !svc.Enabled() {
		httpjson.Error(w, http.StatusServiceUnavailable, "Email sending is disabled")
		return
	}
	pool, err := db.Pool(ctx)
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Could not resend access")
		return
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Could not resend access")
		return
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	var email, displayName, status string
	err = tx.QueryRow(ctx, `SELECT email, display_name, status FROM app_users WHERE id = $1 FOR UPDATE`, id).Scan(&email, &displayName, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "App user not found")
		return
	}
	if err != nil {
		log.Printf("app-users: resend lock %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not resend access")
		return
	}
	if status != appUserStatusPending {
		httpjson.Error(w, http.StatusConflict, "Account is not awaiting activation")
		return
	}

	token, hash, err := newActivationToken()
	if err != nil {
		httpjson.Error(w, http.StatusInternalServerError, "Could not resend access")
		return
	}
	link, ok := activationLink(token)
	if !ok {
		log.Printf("app-users: %s is not set", activationURLEnv)
		httpjson.Error(w, http.StatusInternalServerError, "Activation URL not configured")
		return
	}

	if _, err := tx.Exec(ctx, `
		UPDATE app_user_tokens SET consumed_at = NOW()
		WHERE app_user_id = $1 AND purpose = $2 AND consumed_at IS NULL
	`, id, activationPurpose); err != nil {
		log.Printf("app-users: invalidate tokens %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not resend access")
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO app_user_tokens (app_user_id, purpose, token_hash, expires_at) VALUES ($1, $2, $3, $4)
	`, id, activationPurpose, hash, time.Now().Add(activationTokenTTL)); err != nil {
		log.Printf("app-users: insert token %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not resend access")
		return
	}

	mailCtx, cancel := mailContext(ctx)
	defer cancel()
	if err := svc.SendAccountActivation(mailCtx, mail.AccountActivation{To: email, Name: displayName, URL: link}); err != nil {
		log.Printf("app-users: activation mail %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not send the activation email")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("app-users: commit resend %d: %v", id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not resend access")
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"sent": true})
}

func disableAppUser(w http.ResponseWriter, req *http.Request) {
	setAppUserDisabled(w, req, true)
}

func enableAppUser(w http.ResponseWriter, req *http.Request) {
	setAppUserDisabled(w, req, false)
}

func setAppUserDisabled(w http.ResponseWriter, req *http.Request, disable bool) {
	id, ok := parseID(w, req)
	if !ok {
		return
	}
	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		httpjson.Error(w, http.StatusBadGateway, "Could not update app user")
		return
	}

	var status string
	if disable {
		err = pool.QueryRow(ctx, `
			UPDATE app_users SET status = $2, updated_at = NOW()
			WHERE id = $1 AND status <> $2 RETURNING status
		`, id, appUserStatusDisabled).Scan(&status)
	} else {
		err = pool.QueryRow(ctx, `
			UPDATE app_users
			SET status = CASE WHEN activated_at IS NULL THEN $3 ELSE $2 END, updated_at = NOW()
			WHERE id = $1 AND status = $4 RETURNING status
		`, id, appUserStatusActive, appUserStatusPending, appUserStatusDisabled).Scan(&status)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if qerr := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app_users WHERE id = $1)`, id).Scan(&exists); qerr != nil {
			httpjson.Error(w, http.StatusBadGateway, "Could not update app user")
			return
		}
		if !exists {
			httpjson.Error(w, http.StatusNotFound, "App user not found")
			return
		}
		httpjson.Error(w, http.StatusConflict, "App user is already in that state")
		return
	}
	if err != nil {
		log.Printf("app-users: set disabled=%v %d: %v", disable, id, err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update app user")
		return
	}
	auth.InvalidateAppStatus(strconv.FormatInt(id, 10))
	httpjson.OK(w, http.StatusOK, map[string]any{"id": strconv.FormatInt(id, 10), "status": status})
}
