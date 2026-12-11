package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

const settingsTestSecret = "test-secret-at-least-32-characters-long"

func settingsTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "5433"
	}
	t.Setenv("JWT_SECRET", settingsTestSecret)
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", port)
	t.Setenv("DB_NAME", "myhobbees_loc")
	t.Setenv("DB_USERNAME", "myhobbees")
	t.Setenv("DB_PASSWORD", "myhobbees")
	t.Setenv("DB_SSLMODE", "disable")

	ctx := context.Background()
	pool, err := db.Pool(ctx)
	if err != nil {
		t.Skipf("local dev postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("local dev postgres unreachable: %v", err)
	}
	reset := func() error {
		_, err := pool.Exec(ctx, `
			INSERT INTO app_settings (key, value) VALUES ('checkout_enabled', 'false')
			ON CONFLICT (key) DO UPDATE SET value = 'false'`)
		return err
	}
	if err := reset(); err != nil {
		t.Skipf("app_settings unavailable, run migration 015: %v", err)
	}
	t.Cleanup(func() { _ = reset() })
	return pool
}

func settingsToken(t *testing.T, isSuperAdmin bool) string {
	t.Helper()
	token, err := jwt.Sign(settingsTestSecret, "1", "admin@myhobbees.fr", isSuperAdmin, jwt.AudienceBackoffice, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return token
}

func TestPublicSettingsDefaultOffAndNoAuthRequired(t *testing.T) {
	settingsTestPool(t)
	srv := httptest.NewServer(New())
	defer srv.Close()

	res, err := http.Get(srv.URL + "/v1/settings/public")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", res.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["checkout_enabled"] != false || len(body) != 1 {
		t.Fatalf("unexpected body: %v", body)
	}
}

func TestUpdateCheckoutSettingSuperAdminToggles(t *testing.T) {
	settingsTestPool(t)
	srv := httptest.NewServer(New())
	defer srv.Close()

	put := func(token, payload string) int {
		req, _ := http.NewRequest(http.MethodPut, srv.URL+"/v1/settings/checkout", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("put: %v", err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	enabled := func() bool {
		res, err := http.Get(srv.URL + "/v1/settings/public")
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		defer res.Body.Close()
		var body struct {
			CheckoutEnabled bool `json:"checkout_enabled"`
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return body.CheckoutEnabled
	}

	if got := put("", `{"checkout_enabled":true}`); got != http.StatusUnauthorized {
		t.Fatalf("no token: expected 401, got %d", got)
	}
	if got := put(settingsToken(t, false), `{"checkout_enabled":true}`); got != http.StatusForbidden {
		t.Fatalf("non super-admin: expected 403, got %d", got)
	}
	if enabled() {
		t.Fatal("a rejected PUT must not change the flag")
	}

	super := settingsToken(t, true)
	if got := put(super, `{}`); got != http.StatusBadRequest {
		t.Fatalf("missing field: expected 400, got %d", got)
	}
	if got := put(super, `{"checkout_enabled":true}`); got != http.StatusOK {
		t.Fatalf("enable: expected 200, got %d", got)
	}
	if !enabled() {
		t.Fatal("flag should be ON after super-admin PUT")
	}
	if got := put(super, `{"checkout_enabled":false}`); got != http.StatusOK {
		t.Fatalf("disable: expected 200, got %d", got)
	}
	if enabled() {
		t.Fatal("flag should be OFF after second PUT")
	}
}
