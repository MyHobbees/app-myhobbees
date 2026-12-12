package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

func TestPublicRoutesNeverRequireAuth(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	srv := httptest.NewServer(New())
	defer srv.Close()

	t.Run("health", func(t *testing.T) {
		res, err := http.Get(srv.URL + "/health")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		defer res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized {
			t.Fatalf("expected /health to never be unauthorized, got %d", res.StatusCode)
		}
	})

	t.Run("auth login without credentials", func(t *testing.T) {
		res, err := http.Post(srv.URL+"/v1/auth/login", "application/json", nil)
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		defer res.Body.Close()
		if res.StatusCode == http.StatusUnauthorized {
			t.Fatalf("expected /v1/auth/login to never be unauthorized for a missing body, got %d", res.StatusCode)
		}
	})
}

func TestProtectedRoutesRequireAuth(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	srv := httptest.NewServer(New())
	defer srv.Close()

	// Every GET mounted inside the protected /v1 group in app.go must 401
	// without a token. This is the single point of truth the group exists
	// to guarantee: a new r.Mount placed inside it is protected by
	// construction, even if its own router forgets auth.Middleware (see
	// aidd_docs/tasks/.../review.md, the fail-closed-by-accident finding).
	protectedPaths := []string{
		"/v1/infra/staging/status",
		"/v1/example/me",
		"/v1/analytics/posthog/overview?days=30",
		"/v1/analytics/sales?days=30",
		"/v1/orders",
		"/v1/orders/1",
		"/v1/customers",
		"/v1/customers/1",
		"/v1/leads",
		"/v1/admins",
		"/v1/media/video-url?key=x.mp4",
		"/v1/box-plans",
		"/v1/subscription-plans",
	}

	for _, path := range protectedPaths {
		t.Run(path, func(t *testing.T) {
			res, err := http.Get(srv.URL + path)
			if err != nil {
				t.Fatalf("get: %v", err)
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusUnauthorized {
				t.Fatalf("expected 401 without a token, got %d", res.StatusCode)
			}
		})
	}
}

// TestStagingMountedAtStagingSubpath exercises the real app.New() router
// with a valid token, so it actually depends on where app.go mounts
// Staging(). An unauthenticated request can't tell a correct mount from a
// reverted one: auth.Middleware wraps the whole protected group, including
// its NotFound fallback, so every path under /v1 401s regardless of whether
// it resolves to a real route (see TestProtectedRoutesRequireAuth above,
// which only proves the group requires a token — nothing about routing).
// Authenticating removes that confound: if app.go's mount path ever
// regresses to the old "/infra" bug, these requests 404 instead of
// returning the status codes asserted below.
func TestStagingMountedAtStagingSubpath(t *testing.T) {
	secret := "test-secret-at-least-32-characters-long"
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("STAGING_DB_IDENTIFIER", "")
	srv := httptest.NewServer(New())
	defer srv.Close()

	token, err := jwt.Sign(secret, "admin", "admin@myhobbees.fr", true, jwt.AudienceBackoffice, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	t.Run("status", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/infra/staging/status", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 from the real mount, got %d", res.StatusCode)
		}
	})

	t.Run("start", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/infra/staging/start", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusConflict {
			t.Fatalf("expected 409 from the real mount, got %d", res.StatusCode)
		}
	})
}

// TestAdminsRouteRequiresSuperAdmin covers the phase 2 acceptance criterion:
// a non-super-admin keeps normal access to the rest of /v1 (never 401/403
// there just for lacking the role) while /v1/admins specifically answers
// 403. Mounting RequireSuperAdmin only around /admins must not leak onto
// the sibling routes in the same protected group.
func TestAdminsRouteRequiresSuperAdmin(t *testing.T) {
	secret := "test-secret-at-least-32-characters-long"
	t.Setenv("JWT_SECRET", secret)
	srv := httptest.NewServer(New())
	defer srv.Close()

	token, err := jwt.Sign(secret, "42", "admin@myhobbees.fr", false, jwt.AudienceBackoffice, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	get := func(path string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		return res
	}

	t.Run("admins is forbidden for a non-super-admin", func(t *testing.T) {
		res := get("/v1/admins")
		defer res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", res.StatusCode)
		}
	})

	// Neither of these routes requires super-admin: a plain admin's token
	// must still clear auth.Middleware for them (401 would mean the
	// RequireSuperAdmin group leaked onto sibling routes; any other status,
	// including a 502 from a dependency this test doesn't configure, proves
	// authorization itself was never the blocker).
	for _, path := range []string{"/v1/leads", "/v1/analytics/posthog/overview?days=30"} {
		t.Run("stays reachable: "+path, func(t *testing.T) {
			res := get(path)
			defer res.Body.Close()
			if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
				t.Fatalf("expected a non-super-admin to keep access to %s, got %d", path, res.StatusCode)
			}
		})
	}
}

// TestAppRouteAcceptsAppToken and its siblings below cover the audience
// separation this ticket requires: /v1/app/* and the admin group inside /v1
// are mounted as sibling groups in app.go, each demanding its own aud.
func TestAppRouteAcceptsAppToken(t *testing.T) {
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		t.Skip("TEST_DB_PORT not set")
	}
	secret := "test-secret-at-least-32-characters-long"
	t.Setenv("JWT_SECRET", secret)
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
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	var customerID, appUserID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		"app-token-"+suffix+"@example.com", "cus_app_token_"+suffix,
	).Scan(&customerID); err != nil {
		t.Skipf("customers table unavailable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	if err := pool.QueryRow(ctx,
		`INSERT INTO app_users (customer_id, email, display_name, username) VALUES ($1, $2, 'Test', $3) RETURNING id`,
		customerID, "app-token-"+suffix+"@example.com", "app_token_"+suffix,
	).Scan(&appUserID); err != nil {
		t.Fatalf("insert app user: %v", err)
	}

	srv := httptest.NewServer(New())
	defer srv.Close()

	token, err := jwt.Sign(secret, strconv.FormatInt(appUserID, 10), "user@myhobbees.fr", false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/app/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for an app-audience token, got %d", res.StatusCode)
	}
}

func TestAppRouteRejectsBackofficeToken(t *testing.T) {
	secret := "test-secret-at-least-32-characters-long"
	t.Setenv("JWT_SECRET", secret)
	srv := httptest.NewServer(New())
	defer srv.Close()

	token, err := jwt.Sign(secret, "admin", "admin@myhobbees.fr", false, jwt.AudienceBackoffice, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/app/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for a backoffice-audience token on /v1/app/me, got %d", res.StatusCode)
	}
}

func TestAdminRouteRejectsAppToken(t *testing.T) {
	secret := "test-secret-at-least-32-characters-long"
	t.Setenv("JWT_SECRET", secret)
	srv := httptest.NewServer(New())
	defer srv.Close()

	token, err := jwt.Sign(secret, "user-1", "user@myhobbees.fr", false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/leads", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for an app-audience token on an admin route, got %d", res.StatusCode)
	}
}

func TestPublicLeadCaptureNeverRequiresAuth(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	srv := httptest.NewServer(New())
	defer srv.Close()

	res, err := http.Post(srv.URL+"/v1/leads", "application/json", nil)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		t.Fatalf("expected POST /v1/leads to never be unauthorized for a missing body, got %d", res.StatusCode)
	}
}
