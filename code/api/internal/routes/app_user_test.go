package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

const appUserTestJWTSecret = "test-secret-at-least-32-characters-long"

func TestAppMe_ReturnsPrincipalAndCatalogueAccess(t *testing.T) {
	t.Setenv("JWT_SECRET", appUserTestJWTSecret)
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT not set to a disposable database")
	}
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
	var customerID, appUserID int64
	if err := pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ('me@test.fr', 'cus_me_test') RETURNING id`).Scan(&customerID); err != nil {
		t.Skipf("schema unavailable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE customer_id = $1`, customerID)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	if err := pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, 'me@test.fr', 'Me', 'me_test', 'active', now()) RETURNING id
	`, customerID).Scan(&appUserID); err != nil {
		t.Fatalf("app user: %v", err)
	}

	srv := httptest.NewServer(auth.AppMiddleware(App()))
	defer srv.Close()

	get := func(userID string) *http.Response {
		token, err := jwt.Sign(appUserTestJWTSecret, userID, "me@test.fr", false, jwt.AudienceApp, time.Hour)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}

	res := get(strconv.FormatInt(appUserID, 10))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	var decoded struct {
		UserID          string `json:"userId"`
		Email           string `json:"email"`
		CatalogueAccess struct {
			HasAccess   bool    `json:"hasAccess"`
			AccessUntil *string `json:"accessUntil"`
			Reason      string  `json:"reason"`
		} `json:"catalogueAccess"`
	}
	if err := json.NewDecoder(res.Body).Decode(&decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if decoded.Email != "me@test.fr" || decoded.CatalogueAccess.HasAccess || decoded.CatalogueAccess.Reason != "none" {
		t.Fatalf("unexpected body: %+v", decoded)
	}

	if res := get("999999999"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unknown user: expected 401, got %d", res.StatusCode)
	}
	if res := get("not-a-number"); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad subject: expected 401, got %d", res.StatusCode)
	}
}

// TestAppMe_NoPrincipalReturnsUnauthorized covers the handler's own defense
// in depth: App() must never be mounted without auth.AppMiddleware in front
// of it, but if it ever is, the handler alone must still refuse to answer
// without a principal in context, exactly like routes.Example()'s "/me".
func TestAppMe_NoPrincipalReturnsUnauthorized(t *testing.T) {
	srv := httptest.NewServer(App())
	defer srv.Close()

	res, err := http.Get(srv.URL + "/me")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", res.StatusCode)
	}
}
