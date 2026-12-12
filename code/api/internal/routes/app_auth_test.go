package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/mail"
)

const appAuthJWTSecret = "test-secret-at-least-32-characters-long"

type appAuthEnv struct {
	t    *testing.T
	pool *pgxpool.Pool
	srv  *httptest.Server
	mail *mail.Fake
}

func newAppAuthEnv(t *testing.T) *appAuthEnv {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT not set to a disposable database")
	}
	t.Setenv("JWT_SECRET", appAuthJWTSecret)
	t.Setenv("APP_BASE_URL", "https://app.test")
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", port)
	t.Setenv("DB_NAME", "myhobbees_loc")
	t.Setenv("DB_USERNAME", "myhobbees")
	t.Setenv("DB_PASSWORD", "myhobbees")
	t.Setenv("DB_SSLMODE", "disable")

	ctx := context.Background()
	pool, err := db.Pool(ctx)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	fake := &mail.Fake{}
	prevCost, prevFloor := AppBcryptCost, AppResetMinDuration
	AppBcryptCost, AppResetMinDuration = bcrypt.MinCost, 0
	t.Cleanup(func() { AppBcryptCost, AppResetMinDuration = prevCost, prevFloor })
	t.Cleanup(mail.SetDefault(mail.NewService(fake, "MyHobbees <bonjour@myhobbees.fr>", "", true)))
	router := chi.NewRouter()
	router.Mount("/v1/app/auth", AppAuth())
	router.Group(func(r chi.Router) {
		r.Use(auth.AppMiddleware)
		r.Mount("/v1/app", App())
	})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return &appAuthEnv{t: t, pool: pool, srv: srv, mail: fake}
}

var appAuthSeq atomic.Int64

func (e *appAuthEnv) seedUser(status, password string) (id int64, email string) {
	e.t.Helper()
	ctx := context.Background()
	n := appAuthSeq.Add(1)
	email = "Auth" + time.Now().Format("150405.000000") + "-" + string(rune('a'+n%26)) + "@test.fr"
	var hash *string
	if password != "" {
		h, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		s := string(h)
		hash = &s
	}
	var customerID int64
	if err := e.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`, email, "cus_auth_"+email).Scan(&customerID); err != nil {
		e.t.Fatalf("customer: %v", err)
	}
	if err := e.pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, password_hash, display_name, username, status)
		VALUES ($1, $2, $3, 'Test', $4, $5) RETURNING id
	`, customerID, email, hash, "u_"+email, status).Scan(&id); err != nil {
		e.t.Fatalf("app user: %v", err)
	}
	e.t.Cleanup(func() {
		_, _ = e.pool.Exec(ctx, `DELETE FROM app_login_attempts WHERE email = LOWER($1)`, email)
		_, _ = e.pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, id)
		_, _ = e.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	return id, email
}

func (e *appAuthEnv) post(path, bearer string, body any) (int, map[string]any) {
	e.t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("post %s: %v", path, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (e *appAuthEnv) get(path, bearer string) int {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("get %s: %v", path, err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func (e *appAuthEnv) issue(userID int64, purpose string, ttl time.Duration) string {
	e.t.Helper()
	token, err := IssueAppUserToken(context.Background(), e.pool, userID, purpose, ttl)
	if err != nil {
		e.t.Fatalf("issue token: %v", err)
	}
	return token
}

func TestAppAuth_LoginIssuesTokenAcceptedByMe(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")

	status, out := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "correct-horse-1"})
	if status != http.StatusOK {
		t.Fatalf("login status = %d, body %v", status, out)
	}
	token, _ := out["token"].(string)
	if token == "" || out["user"] == nil {
		t.Fatalf("missing token/user: %v", out)
	}
	if code := e.get("/v1/app/me", token); code != http.StatusOK {
		t.Fatalf("/v1/app/me with login token = %d", code)
	}
}

func TestAppAuth_LoginFailuresShareOneMessage(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")
	_, pendingEmail := e.seedUser("pending_activation", "correct-horse-1")
	_, disabledEmail := e.seedUser("disabled", "correct-horse-1")

	ghost := "nobody-" + time.Now().Format("150405.000000") + "@test.fr"
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM app_login_attempts WHERE email = $1`, ghost)
	})
	cases := []map[string]string{
		{"email": email, "password": "wrong-password-1"},
		{"email": ghost, "password": "wrong-password-1"},
		{"email": pendingEmail, "password": "correct-horse-1"},
		{"email": disabledEmail, "password": "correct-horse-1"},
	}
	for _, c := range cases {
		status, out := e.post("/v1/app/auth/login", "", c)
		if status != http.StatusUnauthorized || out["error"] != "Invalid credentials" {
			t.Fatalf("case %v: status %d body %v", c, status, out)
		}
	}
}

func TestAppAuth_LoginThrottledAfterFiveFailures(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM app_login_attempts WHERE email = 'throttle@test.fr'`)
	})

	for i := 0; i < 5; i++ {
		if status, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "wrong-password-1"}); status != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d", i, status)
		}
	}
	if status, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "correct-horse-1"}); status != http.StatusTooManyRequests {
		t.Fatalf("6th attempt with right password = %d, want 429", status)
	}

	if status, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": "throttle@test.fr", "password": "x"}); status != http.StatusUnauthorized {
		t.Fatalf("unknown email = %d", status)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE app_login_attempts SET attempted_at = NOW() - INTERVAL '16 minutes' WHERE email = LOWER($1)`, email); err != nil {
		t.Fatal(err)
	}
	if status, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "correct-horse-1"}); status != http.StatusOK {
		t.Fatalf("after window = %d, want 200", status)
	}
}

func TestAppAuth_LoginThrottleHoldsUnderConcurrency(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")

	var wg sync.WaitGroup
	var unauthorized, throttled atomic.Int32
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch status, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "wrong-password-1"}); status {
			case http.StatusUnauthorized:
				unauthorized.Add(1)
			case http.StatusTooManyRequests:
				throttled.Add(1)
			}
		}()
	}
	wg.Wait()
	if unauthorized.Load() != 5 || throttled.Load() != 15 {
		t.Fatalf("401=%d 429=%d, want 5 and 15", unauthorized.Load(), throttled.Load())
	}
}

func TestAppAuth_ResetRequestDoesNotRevealEmailByTiming(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")
	AppResetMinDuration = 100 * time.Millisecond

	for _, addr := range []string{email, "ghost-timing@test.fr"} {
		start := time.Now()
		e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": addr})
		if elapsed := time.Since(start); elapsed < 100*time.Millisecond {
			t.Fatalf("%s answered in %v, below the floor", addr, elapsed)
		}
	}
}

func TestAppAuth_ResetRequestWithMailDisabledCreatesNoToken(t *testing.T) {
	e := newAppAuthEnv(t)
	id, email := e.seedUser("active", "correct-horse-1")
	t.Cleanup(mail.SetDefault(mail.NewService(nil, "", "", false)))

	if status, _ := e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": email}); status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM app_user_tokens WHERE app_user_id = $1`, id).Scan(&n)
	if n != 0 {
		t.Fatalf("%d orphan tokens", n)
	}
}

func TestAppAuth_ResetConfirmRejectsExpiredAndTamperedTokens(t *testing.T) {
	e := newAppAuthEnv(t)
	id, email := e.seedUser("active", "correct-horse-1")
	expired := e.issue(id, "password_reset", -time.Minute)
	valid := e.issue(id, "password_reset", time.Hour)

	for name, token := range map[string]string{"expired": expired, "tampered": valid + "x"} {
		status, out := e.post("/v1/app/auth/password-reset/confirm", "", map[string]string{"token": token, "password": "brand-new-password"})
		if status != http.StatusNotFound || out["error"] != "Not found" {
			t.Fatalf("%s: status %d body %v", name, status, out)
		}
	}
	if code, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "correct-horse-1"}); code != http.StatusOK {
		t.Fatalf("password changed by an invalid token: %d", code)
	}
}

func TestAppAuth_ActivateConsumesTokenOnce(t *testing.T) {
	e := newAppAuthEnv(t)
	id, email := e.seedUser("pending_activation", "")
	token := e.issue(id, "activation", time.Hour)

	if status, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": token, "password": "short"}); status != http.StatusBadRequest {
		t.Fatalf("short password = %d", status)
	}
	if status, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": token, "password": "a-long-enough-pass"}); status != http.StatusOK {
		t.Fatalf("activate = %d", status)
	}
	var status string
	var activated bool
	if err := e.pool.QueryRow(context.Background(), `SELECT status, activated_at IS NOT NULL FROM app_users WHERE id = $1`, id).Scan(&status, &activated); err != nil {
		t.Fatal(err)
	}
	if status != "active" || !activated {
		t.Fatalf("user state = %s activated=%v", status, activated)
	}
	if code, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": token, "password": "another-long-pass"}); code != http.StatusNotFound {
		t.Fatalf("reuse = %d, want 404", code)
	}
	if code, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "a-long-enough-pass"}); code != http.StatusOK {
		t.Fatalf("login after activate = %d", code)
	}
}

func TestAppAuth_ActivateConcurrentSingleWinner(t *testing.T) {
	e := newAppAuthEnv(t)
	id, _ := e.seedUser("pending_activation", "")
	token := e.issue(id, "activation", time.Hour)

	var wg sync.WaitGroup
	var ok, notFound atomic.Int32
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch status, _ := e.post("/v1/app/auth/activate", "", map[string]string{"token": token, "password": "a-long-enough-pass"}); status {
			case http.StatusOK:
				ok.Add(1)
			case http.StatusNotFound:
				notFound.Add(1)
			}
		}()
	}
	wg.Wait()
	if ok.Load() != 1 || notFound.Load() != 5 {
		t.Fatalf("ok=%d notFound=%d, want 1 and 5", ok.Load(), notFound.Load())
	}
}

func TestAppAuth_TokenFailuresAreGeneric404(t *testing.T) {
	e := newAppAuthEnv(t)
	id, _ := e.seedUser("pending_activation", "")
	expired := e.issue(id, "activation", -time.Minute)
	wrongPurpose := e.issue(id, "password_reset", time.Hour)

	for name, token := range map[string]string{"expired": expired, "tampered": "not-a-real-token", "wrong purpose": wrongPurpose, "empty": ""} {
		status, out := e.post("/v1/app/auth/activate", "", map[string]string{"token": token, "password": "a-long-enough-pass"})
		if status != http.StatusNotFound || out["error"] != "Not found" {
			t.Fatalf("%s: status %d body %v", name, status, out)
		}
	}
	var stillPending bool
	_ = e.pool.QueryRow(context.Background(), `SELECT status = 'pending_activation' FROM app_users WHERE id = $1`, id).Scan(&stillPending)
	if !stillPending {
		t.Fatal("user activated by invalid token")
	}
}

func TestAppAuth_PasswordResetFlow(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")

	status, known := e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": email})
	status2, unknown := e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": "ghost@test.fr"})
	if status != http.StatusOK || status2 != http.StatusOK || known["message"] != unknown["message"] {
		t.Fatalf("not generic: %d %v / %d %v", status, known, status2, unknown)
	}
	sent := e.mail.Sent()
	if len(sent) != 1 || sent[0].To != email {
		t.Fatalf("expected exactly one mail to the known user, got %d", len(sent))
	}
	m := regexp.MustCompile(`https://app\.test/reset-password\?token=([A-Za-z0-9_-]+)`).FindStringSubmatch(sent[0].Text)
	if m == nil {
		t.Fatalf("no reset link in mail: %s", sent[0].Text)
	}

	e.post("/v1/app/auth/password-reset/request", "", map[string]string{"email": email})
	if len(e.mail.Sent()) != 1 {
		t.Fatal("cooldown did not suppress the second mail")
	}

	if code, _ := e.post("/v1/app/auth/password-reset/confirm", "", map[string]string{"token": m[1], "password": "brand-new-password"}); code != http.StatusOK {
		t.Fatalf("confirm = %d", code)
	}
	if code, _ := e.post("/v1/app/auth/password-reset/confirm", "", map[string]string{"token": m[1], "password": "yet-another-password"}); code != http.StatusNotFound {
		t.Fatalf("reuse = %d", code)
	}
	if code, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "correct-horse-1"}); code != http.StatusUnauthorized {
		t.Fatalf("old password still works: %d", code)
	}
	if code, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "brand-new-password"}); code != http.StatusOK {
		t.Fatalf("new password rejected: %d", code)
	}
}

func TestAppAuth_ChangePassword(t *testing.T) {
	e := newAppAuthEnv(t)
	_, email := e.seedUser("active", "correct-horse-1")
	_, out := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "correct-horse-1"})
	token := out["token"].(string)

	if code, _ := e.post("/v1/app/me/password", "", map[string]string{"current": "correct-horse-1", "new": "brand-new-password"}); code != http.StatusUnauthorized {
		t.Fatalf("no token = %d", code)
	}
	if code, _ := e.post("/v1/app/me/password", token, map[string]string{"current": "wrong-password-1", "new": "brand-new-password"}); code != http.StatusBadRequest {
		t.Fatalf("wrong current = %d", code)
	}
	if code, _ := e.post("/v1/app/me/password", token, map[string]string{"current": "correct-horse-1", "new": "short"}); code != http.StatusBadRequest {
		t.Fatalf("short new = %d", code)
	}
	if code, _ := e.post("/v1/app/me/password", token, map[string]string{"current": "correct-horse-1", "new": "brand-new-password"}); code != http.StatusOK {
		t.Fatalf("change = %d", code)
	}
	if code, _ := e.post("/v1/app/auth/login", "", map[string]string{"email": email, "password": "brand-new-password"}); code != http.StatusOK {
		t.Fatalf("login with new password = %d", code)
	}
}
