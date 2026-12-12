package routes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/httpjson"
	"github.com/myhobbees/api/internal/jwt"
	"github.com/myhobbees/api/internal/mail"
)

const (
	appTokenPurposeActivation    = "activation"
	appTokenPurposePasswordReset = "password_reset"

	appSessionTTL         = 30 * 24 * time.Hour
	AppActivationTTL      = 7 * 24 * time.Hour
	appPasswordResetTTL   = time.Hour
	appResetCooldown      = time.Minute
	appLoginMaxFailures   = 5
	appLoginFailureWindow = 15 * time.Minute

	appResetMinDuration = 750 * time.Millisecond

	appPasswordMinLength = 10
	appPasswordMaxBytes  = 72
)

const (
	msgInvalidCredentials = "Invalid credentials"
	msgTooManyAttempts    = "Too many attempts, try again later"
	msgResetRequested     = "If an account exists for this email, a reset link has been sent"
	msgPasswordRule       = "Password must be between 10 and 72 characters"
)

var AppBcryptCost = bcrypt.DefaultCost

var AppResetMinDuration = appResetMinDuration

type AppUserDB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var (
	dummyHashOnce sync.Once
	dummyHash     []byte
)

func unknownUserHash() []byte {
	dummyHashOnce.Do(func() {
		dummyHash, _ = bcrypt.GenerateFromPassword([]byte("unknown-user-placeholder"), AppBcryptCost)
	})
	return dummyHash
}

func validAppPassword(p string) bool {
	return utf8.RuneCountInString(p) >= appPasswordMinLength && len(p) <= appPasswordMaxBytes
}

func normalizeAppEmail(e string) string {
	return strings.ToLower(strings.TrimSpace(e))
}

func hashAppToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newAppToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func IssueAppUserToken(ctx context.Context, q AppUserDB, appUserID int64, purpose string, ttl time.Duration) (string, error) {
	token, err := newAppToken()
	if err != nil {
		return "", err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO app_user_tokens (app_user_id, purpose, token_hash, expires_at)
		VALUES ($1, $2, $3, NOW() + $4 * INTERVAL '1 second')
	`, appUserID, purpose, hashAppToken(token), int64(ttl.Seconds()))
	if err != nil {
		return "", err
	}
	return token, nil
}

func SendAppActivationEmail(ctx context.Context, pool AppUserDB, appUserID int64) error {
	svc := mail.Default(ctx)
	if !svc.Enabled() {
		return mail.ErrDisabled
	}
	var email, name string
	if err := pool.QueryRow(ctx, `SELECT email, display_name FROM app_users WHERE id = $1`, appUserID).Scan(&email, &name); err != nil {
		return err
	}
	token, err := IssueAppUserToken(ctx, pool, appUserID, appTokenPurposeActivation, AppActivationTTL)
	if err != nil {
		return err
	}
	return svc.SendAccountActivation(ctx, mail.AccountActivation{To: email, Name: name, URL: appLink("/activer", token), Welcome: true})
}

func appLink(path, token string) string {
	return strings.TrimRight(os.Getenv("APP_BASE_URL"), "/") + path + "?token=" + token
}

type appUserProfile struct {
	ID          string  `json:"id"`
	Email       string  `json:"email"`
	DisplayName string  `json:"displayName"`
	Username    string  `json:"username"`
	AvatarKey   *string `json:"avatarKey"`
}

type appCredentialBody struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type appTokenPasswordBody struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func AppAuth() chi.Router {
	r := chi.NewRouter()
	r.Post("/login", appLogin)
	r.Post("/activate", appActivate)
	r.Post("/password-reset/request", appPasswordResetRequest)
	r.Post("/password-reset/confirm", appPasswordResetConfirm)
	return r
}

func reserveAppLoginAttempt(ctx context.Context, pool *pgxpool.Pool, email string) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, email); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM app_login_attempts WHERE attempted_at < NOW() - $1 * INTERVAL '1 second'`, int64(appLoginFailureWindow.Seconds())); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO app_login_attempts (email) VALUES ($1)`, email); err != nil {
		return false, err
	}
	var attempts int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM app_login_attempts WHERE email = $1`, email).Scan(&attempts); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return attempts <= appLoginMaxFailures, nil
}

func clearAppLoginAttempts(ctx context.Context, pool *pgxpool.Pool, email string) {
	if _, err := pool.Exec(ctx, `DELETE FROM app_login_attempts WHERE email = $1`, email); err != nil {
		log.Printf("app auth: clear attempts: %v", err)
	}
}

func appLogin(w http.ResponseWriter, req *http.Request) {
	var body appCredentialBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	email := normalizeAppEmail(body.Email)

	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("app auth: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not verify credentials")
		return
	}

	allowed, err := reserveAppLoginAttempt(ctx, pool, email)
	if err != nil {
		log.Printf("app auth: throttle: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not verify credentials")
		return
	}
	if !allowed {
		httpjson.Error(w, http.StatusTooManyRequests, msgTooManyAttempts)
		return
	}

	var (
		profile appUserProfile
		id      int64
		hash    *string
		status  string
	)
	err = pool.QueryRow(ctx, `
		SELECT id, email, display_name, username, avatar_key, password_hash, status
		FROM app_users WHERE LOWER(email) = $1
	`, email).Scan(&id, &profile.Email, &profile.DisplayName, &profile.Username, &profile.AvatarKey, &hash, &status)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		log.Printf("app auth: find user: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not verify credentials")
		return
	}

	compareAgainst := unknownUserHash()
	if found && hash != nil {
		compareAgainst = []byte(*hash)
	}
	passwordOK := bcrypt.CompareHashAndPassword(compareAgainst, []byte(body.Password)) == nil
	if !found || hash == nil || status != "active" || !passwordOK {
		httpjson.Error(w, http.StatusUnauthorized, msgInvalidCredentials)
		return
	}

	clearAppLoginAttempts(ctx, pool, email)
	if _, err := pool.Exec(ctx, `UPDATE app_users SET last_login_at = NOW() WHERE id = $1`, id); err != nil {
		log.Printf("app auth: last login: %v", err)
	}

	profile.ID = strconv.FormatInt(id, 10)
	token, err := jwt.Sign(os.Getenv("JWT_SECRET"), profile.ID, profile.Email, false, jwt.AudienceApp, appSessionTTL)
	if err != nil {
		httpjson.Error(w, http.StatusInternalServerError, "Could not sign token")
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]any{"token": token, "user": profile})
}

func consumeAppUserToken(ctx context.Context, tx pgx.Tx, token, purpose string) (int64, bool, error) {
	var userID int64
	err := tx.QueryRow(ctx, `
		UPDATE app_user_tokens
		SET consumed_at = NOW()
		WHERE token_hash = $1 AND purpose = $2 AND consumed_at IS NULL AND expires_at > NOW()
		RETURNING app_user_id
	`, hashAppToken(token), purpose).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return userID, err == nil, err
}

func consumeTokenAndSetPassword(w http.ResponseWriter, req *http.Request, purpose, userUpdate string) {
	var body appTokenPasswordBody
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Token == "" {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}
	if !validAppPassword(body.Password) {
		httpjson.Error(w, http.StatusBadRequest, msgPasswordRule)
		return
	}

	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("app auth: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), AppBcryptCost)
	if err != nil {
		httpjson.Error(w, http.StatusInternalServerError, "Could not update password")
		return
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("app auth: begin: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	defer tx.Rollback(ctx)

	userID, ok, err := consumeAppUserToken(ctx, tx, body.Token, purpose)
	if err != nil {
		log.Printf("app auth: consume: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	if !ok {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}

	tag, err := tx.Exec(ctx, userUpdate, userID, string(hash))
	if err != nil {
		log.Printf("app auth: update user: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	if tag.RowsAffected() == 0 {
		httpjson.Error(w, http.StatusNotFound, "Not found")
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE app_user_tokens SET consumed_at = NOW()
		WHERE app_user_id = $1 AND purpose = 'password_reset' AND consumed_at IS NULL
	`, userID); err != nil {
		log.Printf("app auth: revoke reset tokens: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("app auth: commit: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}

func appActivate(w http.ResponseWriter, req *http.Request) {
	consumeTokenAndSetPassword(w, req, appTokenPurposeActivation, `
		UPDATE app_users
		SET password_hash = $2, status = 'active', activated_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'pending_activation'
	`)
}

func appPasswordResetConfirm(w http.ResponseWriter, req *http.Request) {
	consumeTokenAndSetPassword(w, req, appTokenPurposePasswordReset, `
		UPDATE app_users
		SET password_hash = $2, updated_at = NOW()
		WHERE id = $1 AND status = 'active'
	`)
}

func appPasswordResetRequest(w http.ResponseWriter, req *http.Request) {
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
		time.Sleep(time.Until(started.Add(AppResetMinDuration)))
		httpjson.OK(w, http.StatusOK, map[string]string{"message": msgResetRequested})
	}

	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("app auth: db pool: %v", err)
		respond()
		return
	}

	var (
		id          int64
		displayName string
		address     string
		status      string
	)
	err = pool.QueryRow(ctx, `
		SELECT id, display_name, email, status FROM app_users
		WHERE LOWER(email) = $1 AND status IN ('active', 'pending_activation')
	`, email).Scan(&id, &displayName, &address, &status)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("app auth: reset lookup: %v", err)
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

	purpose := appTokenPurposePasswordReset
	if status == appUserStatusPending {
		purpose = appTokenPurposeActivation
	}
	var recent bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM app_user_tokens
			WHERE app_user_id = $1 AND purpose = $3
			AND created_at > NOW() - $2 * INTERVAL '1 second'
		)
	`, id, int64(appResetCooldown.Seconds()), purpose).Scan(&recent); err != nil {
		log.Printf("app auth: reset cooldown: %v", err)
		respond()
		return
	}
	if recent {
		respond()
		return
	}

	if status == appUserStatusPending {
		reissueAppActivation(ctx, mailCtx, pool, svc, id, displayName, address)
		respond()
		return
	}

	token, err := IssueAppUserToken(ctx, pool, id, appTokenPurposePasswordReset, appPasswordResetTTL)
	if err != nil {
		log.Printf("app auth: reset token: %v", err)
		respond()
		return
	}
	if err := svc.SendPasswordReset(mailCtx, mail.PasswordReset{
		To: address, Name: displayName, URL: appLink("/reset-password", token),
		ExpiresInMinutes: int(appPasswordResetTTL.Minutes()),
	}); err != nil {
		log.Printf("app auth: send reset mail: %v", err)
	}
	respond()
}

func ChangeMyPassword(w http.ResponseWriter, req *http.Request) {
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
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "Invalid body")
		return
	}
	if !validAppPassword(body.New) {
		httpjson.Error(w, http.StatusBadRequest, msgPasswordRule)
		return
	}

	ctx := req.Context()
	pool, err := db.Pool(ctx)
	if err != nil {
		log.Printf("app auth: db pool: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	var email string
	var hash *string
	err = pool.QueryRow(ctx, `SELECT email, password_hash FROM app_users WHERE id = $1 AND status = 'active'`, appUserID).Scan(&email, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusUnauthorized, "Unknown user")
		return
	}
	if err != nil {
		log.Printf("app auth: change password lookup: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	email = normalizeAppEmail(email)

	allowed, err := reserveAppLoginAttempt(ctx, pool, email)
	if err != nil {
		log.Printf("app auth: change password throttle: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	if !allowed {
		httpjson.Error(w, http.StatusTooManyRequests, msgTooManyAttempts)
		return
	}
	if hash == nil || bcrypt.CompareHashAndPassword([]byte(*hash), []byte(body.Current)) != nil {
		httpjson.Error(w, http.StatusBadRequest, "Current password is incorrect")
		return
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(body.New), AppBcryptCost)
	if err != nil {
		httpjson.Error(w, http.StatusInternalServerError, "Could not update password")
		return
	}
	if _, err := pool.Exec(ctx, `UPDATE app_users SET password_hash = $2, updated_at = NOW() WHERE id = $1`, appUserID, string(newHash)); err != nil {
		log.Printf("app auth: change password update: %v", err)
		httpjson.Error(w, http.StatusBadGateway, "Could not update password")
		return
	}
	clearAppLoginAttempts(ctx, pool, email)
	httpjson.OK(w, http.StatusOK, map[string]bool{"ok": true})
}
