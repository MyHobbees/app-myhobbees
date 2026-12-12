package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/jwt"
	"github.com/myhobbees/api/internal/mail"
)

type appUsersFixture struct {
	pool      *pgxpool.Pool
	srv       *httptest.Server
	userID    int
	email     string
	username  string
	appServer *httptest.Server
	authSrv   *httptest.Server
}

func newAppUsersFixture(t *testing.T, status string) *appUsersFixture {
	t.Helper()
	pool := forumTestPool(t)
	t.Setenv("JWT_SECRET", forumTestSecret)
	t.Setenv("APP_BASE_URL", "https://app.test")
	prevCost := AppBcryptCost
	AppBcryptCost = bcrypt.MinCost
	t.Cleanup(func() { AppBcryptCost = prevCost })
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	f := &appUsersFixture{pool: pool}
	f.email = fmt.Sprintf("support%d@test.fr", suffix)
	f.username = fmt.Sprintf("support_%d", suffix)
	var customerID int
	if err := pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`, f.email, fmt.Sprintf("cus_au_%d", suffix)).Scan(&customerID); err != nil {
		t.Fatalf("customer: %v", err)
	}
	var activated any
	if status == "active" {
		activated = time.Now()
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'Support', $3, $4, $5) RETURNING id
	`, customerID, f.email, f.username, status, activated).Scan(&f.userID); err != nil {
		t.Fatalf("app user: %v", err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM moderation_actions WHERE target_type = 'user' AND target_id = $1`, f.userID)
		pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, f.userID)
		pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})

	f.srv = httptest.NewServer(AppUsers())
	t.Cleanup(f.srv.Close)

	auth.SetAppStatusLookup(AppUserStatus)
	t.Cleanup(func() { auth.SetAppStatusLookup(nil) })
	appRouter := chi.NewRouter()
	appRouter.Use(auth.AppMiddleware)
	appRouter.Mount("/", App())
	f.appServer = httptest.NewServer(appRouter)
	f.authSrv = httptest.NewServer(AppAuth())
	t.Cleanup(f.authSrv.Close)
	t.Cleanup(f.appServer.Close)
	return f
}

func (f *appUsersFixture) call(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	res := doJSON(t, method, f.srv.URL+path, "", body)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (f *appUsersFixture) userPath(suffix string) string {
	return fmt.Sprintf("/%d%s", f.userID, suffix)
}

func (f *appUsersFixture) appMeStatus(t *testing.T) int {
	t.Helper()
	token, err := jwt.Sign(forumTestSecret, fmt.Sprint(f.userID), f.email, false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	res := doJSON(t, http.MethodGet, f.appServer.URL+"/me", token, nil)
	defer res.Body.Close()
	return res.StatusCode
}

func TestAppUsers_SearchByEmailAndUsername(t *testing.T) {
	f := newAppUsersFixture(t, "active")

	for _, q := range []string{f.email[:12], strings.ToUpper(f.username)} {
		res := doJSON(t, http.MethodGet, f.srv.URL+"/?q="+url.QueryEscape(q), "", nil)
		var list []map[string]any
		_ = json.NewDecoder(res.Body).Decode(&list)
		res.Body.Close()
		found := false
		for _, u := range list {
			if u["username"] == f.username {
				found = true
			}
		}
		if res.StatusCode != http.StatusOK || !found {
			t.Fatalf("q=%q: %d %v", q, res.StatusCode, list)
		}
	}

	res := doJSON(t, http.MethodGet, f.srv.URL+"/?q="+url.QueryEscape("%no_such%"), "", nil)
	var list []map[string]any
	_ = json.NewDecoder(res.Body).Decode(&list)
	res.Body.Close()
	if len(list) != 0 {
		t.Fatalf("wildcards must be escaped, got %v", list)
	}
}

func TestAppUsers_Detail(t *testing.T) {
	f := newAppUsersFixture(t, "active")
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO moderation_actions (action, target_type, target_id, reason) VALUES ('suspend', 'user', $1, 'spam')`, f.userID); err != nil {
		t.Fatal(err)
	}

	status, out := f.call(t, http.MethodGet, f.userPath(""), nil)
	if status != http.StatusOK {
		t.Fatalf("detail: %d %v", status, out)
	}
	if out["status"] != "active" || out["email"] != f.email {
		t.Fatalf("unexpected detail: %v", out)
	}
	for _, k := range []string{"catalogueAccess", "subscriptions", "progress", "sanctions", "lastLoginAt", "suspendedUntil"} {
		if _, ok := out[k]; !ok {
			t.Fatalf("missing %s in %v", k, out)
		}
	}
	if len(out["sanctions"].([]any)) != 1 {
		t.Fatalf("expected 1 sanction, got %v", out["sanctions"])
	}

	status, _ = f.call(t, http.MethodGet, "/999999999", nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown id: %d", status)
	}
}

func TestAppUsers_ResendAccessInvalidatesPreviousToken(t *testing.T) {
	f := newAppUsersFixture(t, "pending_activation")
	fake := useFakeMailer(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `INSERT INTO app_user_tokens (app_user_id, purpose, token_hash, expires_at) VALUES ($1, 'activation', $2, NOW() + interval '1 day')`, f.userID, fmt.Sprintf("old_%d", f.userID)); err != nil {
		t.Fatal(err)
	}

	status, out := f.call(t, http.MethodPost, f.userPath("/resend-access"), nil)
	if status != http.StatusOK || out["sent"] != true {
		t.Fatalf("resend: %d %v", status, out)
	}

	msgs := fake.Sent()
	if len(msgs) != 1 || msgs[0].To != f.email || !strings.Contains(msgs[0].Text, "https://app.test/activate?token=") {
		t.Fatalf("unexpected mail: %+v", msgs)
	}

	var oldConsumed bool
	if err := f.pool.QueryRow(ctx, `SELECT consumed_at IS NOT NULL FROM app_user_tokens WHERE token_hash = $1`, fmt.Sprintf("old_%d", f.userID)).Scan(&oldConsumed); err != nil || !oldConsumed {
		t.Fatalf("old token must be invalidated: %v %v", oldConsumed, err)
	}
	var live int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM app_user_tokens WHERE app_user_id = $1 AND purpose = 'activation' AND consumed_at IS NULL AND expires_at > NOW()`, f.userID).Scan(&live); err != nil || live != 1 {
		t.Fatalf("expected exactly 1 live token, got %d %v", live, err)
	}
}

func TestAppUsers_ResendAccessMailFailureLeavesOneValidToken(t *testing.T) {
	f := newAppUsersFixture(t, "pending_activation")
	fake := useFakeMailer(t)
	fake.SetErr(fmt.Errorf("ses down"))
	status, _ := f.call(t, http.MethodPost, f.userPath("/resend-access"), nil)
	if status != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", status)
	}
	var live int
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM app_user_tokens WHERE app_user_id = $1 AND purpose = 'activation' AND consumed_at IS NULL`, f.userID).Scan(&live); err != nil || live != 1 {
		t.Fatalf("expected 1 live token after a failed mail, got %d %v", live, err)
	}
}

func (f *appUsersFixture) activate(t *testing.T, token string) int {
	t.Helper()
	res := doJSON(t, http.MethodPost, f.authSrv.URL+"/activate", "", map[string]string{"token": token, "password": "a-long-enough-pass"})
	defer res.Body.Close()
	return res.StatusCode
}

func mailedToken(t *testing.T, fake *mail.Fake) string {
	t.Helper()
	msgs := fake.Sent()
	if len(msgs) == 0 {
		t.Fatal("no mail sent")
	}
	text := msgs[len(msgs)-1].Text
	i := strings.Index(text, "token=")
	if i < 0 {
		t.Fatalf("no token in mail: %s", text)
	}
	rest := text[i+len("token="):]
	return strings.Fields(rest)[0]
}

func TestAppUsers_ResendAccessMailedTokenActivatesAndOldOneIsDead(t *testing.T) {
	f := newAppUsersFixture(t, "pending_activation")
	fake := useFakeMailer(t)
	ctx := context.Background()

	oldToken, err := IssueAppUserToken(ctx, f.pool, int64(f.userID), appTokenPurposeActivation, AppActivationTTL)
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := f.call(t, http.MethodPost, f.userPath("/resend-access"), nil); status != http.StatusOK {
		t.Fatalf("resend: %d", status)
	}
	newToken := mailedToken(t, fake)

	if got := f.activate(t, oldToken); got != http.StatusNotFound {
		t.Fatalf("old token: expected 404, got %d", got)
	}
	if got := f.activate(t, newToken); got != http.StatusOK {
		t.Fatalf("mailed token: expected 200, got %d", got)
	}
	var status string
	if err := f.pool.QueryRow(ctx, `SELECT status FROM app_users WHERE id = $1`, f.userID).Scan(&status); err != nil || status != "active" {
		t.Fatalf("expected active, got %q %v", status, err)
	}
}

func TestAppUsers_DisabledPendingUserCannotActivate(t *testing.T) {
	f := newAppUsersFixture(t, "pending_activation")
	fake := useFakeMailer(t)
	if status, _ := f.call(t, http.MethodPost, f.userPath("/resend-access"), nil); status != http.StatusOK {
		t.Fatalf("resend: %d", status)
	}
	token := mailedToken(t, fake)
	if status, _ := f.call(t, http.MethodPost, f.userPath("/disable"), nil); status != http.StatusOK {
		t.Fatalf("disable: %d", status)
	}
	if got := f.activate(t, token); got != http.StatusNotFound {
		t.Fatalf("disabled user: expected 404, got %d", got)
	}
	var consumed bool
	if err := f.pool.QueryRow(context.Background(), `SELECT consumed_at IS NOT NULL FROM app_user_tokens WHERE token_hash = $1`, hashAppToken(token)).Scan(&consumed); err != nil || consumed {
		t.Fatalf("token must stay untouched: %v %v", consumed, err)
	}
}

func TestAppUsers_ResendAccessRefusedWhenNotPending(t *testing.T) {
	f := newAppUsersFixture(t, "active")
	useFakeMailer(t)
	status, _ := f.call(t, http.MethodPost, f.userPath("/resend-access"), nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409, got %d", status)
	}
}

func TestAppUsers_DisableLogsUserOutAndEnableRestores(t *testing.T) {
	f := newAppUsersFixture(t, "active")

	if got := f.appMeStatus(t); got != http.StatusOK {
		t.Fatalf("active user: expected 200, got %d", got)
	}

	status, out := f.call(t, http.MethodPost, f.userPath("/disable"), nil)
	if status != http.StatusOK || out["status"] != "disabled" {
		t.Fatalf("disable: %d %v", status, out)
	}
	if got := f.appMeStatus(t); got != http.StatusUnauthorized {
		t.Fatalf("disabled user must be refused, got %d", got)
	}
	status, _ = f.call(t, http.MethodPost, f.userPath("/disable"), nil)
	if status != http.StatusConflict {
		t.Fatalf("double disable: expected 409, got %d", status)
	}

	status, out = f.call(t, http.MethodPost, f.userPath("/enable"), nil)
	if status != http.StatusOK || out["status"] != "active" {
		t.Fatalf("enable: %d %v", status, out)
	}
	if got := f.appMeStatus(t); got != http.StatusOK {
		t.Fatalf("re-enabled user: expected 200, got %d", got)
	}
	status, _ = f.call(t, http.MethodPost, "/999999999/disable", nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown id: %d", status)
	}
}

func TestAppUsers_EnableNeverActivatedGoesBackToPending(t *testing.T) {
	f := newAppUsersFixture(t, "pending_activation")
	f.call(t, http.MethodPost, f.userPath("/disable"), nil)
	status, out := f.call(t, http.MethodPost, f.userPath("/enable"), nil)
	if status != http.StatusOK || out["status"] != "pending_activation" {
		t.Fatalf("enable: %d %v", status, out)
	}
}
