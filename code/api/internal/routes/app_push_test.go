package routes

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/auth"
)

func pushTestKeys(t *testing.T) map[string]string {
	t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, 16)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"p256dh": base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes()),
		"auth":   base64.RawURLEncoding.EncodeToString(secret),
	}
}

func enablePush(t *testing.T) {
	t.Helper()
	t.Setenv("WEBPUSH_VAPID_PUBLIC_KEY", "test-public")
	t.Setenv("WEBPUSH_VAPID_PRIVATE_KEY", "test-private")
	t.Setenv("WEBPUSH_SUBJECT", "https://app.example.test")
}

func disablePush(t *testing.T) {
	t.Helper()
	t.Setenv("WEBPUSH_VAPID_PUBLIC_KEY", "")
	t.Setenv("WEBPUSH_VAPID_PRIVATE_KEY", "")
}

func TestPushRoutes_RequireAppToken(t *testing.T) {
	t.Setenv("JWT_SECRET", forumTestSecret)
	r := chi.NewRouter()
	r.Use(auth.AppMiddleware)
	r.Mount("/", App())
	srv := httptest.NewServer(r)
	defer srv.Close()

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/push-config"},
		{http.MethodPost, "/push-subscriptions"},
		{http.MethodDelete, "/push-subscriptions"},
	} {
		res := doJSON(t, c.method, srv.URL+c.path, "", map[string]any{})
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: %d", c.method, c.path, res.StatusCode)
		}
	}
}

func TestPushConfig(t *testing.T) {
	f := newNotificationsFixture(t)

	disablePush(t)
	status, out := f.app(t, http.MethodGet, "/push-config", f.tokenA, nil)
	if status != http.StatusOK || out["enabled"] != false || out["publicKey"] != nil {
		t.Fatalf("disabled config: %d %v", status, out)
	}

	enablePush(t)
	status, out = f.app(t, http.MethodGet, "/push-config", f.tokenA, nil)
	if status != http.StatusOK || out["enabled"] != true || out["publicKey"] != "test-public" {
		t.Fatalf("enabled config: %d %v", status, out)
	}
	if _, leaked := out["privateKey"]; leaked {
		t.Fatal("the private key must never be exposed")
	}
}

func TestPushSubscriptions_Lifecycle(t *testing.T) {
	f := newNotificationsFixture(t)
	if _, err := f.pool.Exec(context.Background(), `SELECT 1 FROM push_subscriptions LIMIT 0`); err != nil {
		t.Skipf("push_subscriptions table missing, apply migration 028: %v", err)
	}
	enablePush(t)
	endpoint := "https://fcm.googleapis.com/fcm/send/route-" + f.unique()
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM push_subscriptions WHERE endpoint LIKE $1`, endpoint+"%")
	})
	body := map[string]any{"endpoint": endpoint, "keys": pushTestKeys(t)}

	if status, out := f.app(t, http.MethodPost, "/push-subscriptions", f.tokenA, body); status != http.StatusCreated || out["subscribed"] != true {
		t.Fatalf("subscribe: %d %v", status, out)
	}
	if status, _ := f.app(t, http.MethodPost, "/push-subscriptions", f.tokenA, body); status != http.StatusCreated {
		t.Fatalf("resubscribe: %d", status)
	}
	if n := f.pushCount(t, endpoint); n != 1 {
		t.Fatalf("resubscribing must upsert, got %d rows", n)
	}

	if status, _ := f.app(t, http.MethodDelete, "/push-subscriptions", f.tokenB, map[string]any{"endpoint": endpoint}); status != http.StatusNoContent {
		t.Fatalf("foreign delete: %d", status)
	}
	if n := f.pushCount(t, endpoint); n != 1 {
		t.Fatal("another user must not delete the subscription")
	}

	if status, _ := f.app(t, http.MethodDelete, "/push-subscriptions", f.tokenA, map[string]any{"endpoint": endpoint}); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if n := f.pushCount(t, endpoint); n != 0 {
		t.Fatal("the owner deletes the subscription")
	}
	if status, _ := f.app(t, http.MethodDelete, "/push-subscriptions", f.tokenA, map[string]any{}); status != http.StatusBadRequest {
		t.Fatalf("delete without endpoint: %d", status)
	}
}

func TestPushSubscriptions_Rejections(t *testing.T) {
	f := newNotificationsFixture(t)
	if _, err := f.pool.Exec(context.Background(), `SELECT 1 FROM push_subscriptions LIMIT 0`); err != nil {
		t.Skipf("push_subscriptions table missing, apply migration 028: %v", err)
	}
	keys := pushTestKeys(t)
	good := "https://fcm.googleapis.com/fcm/send/reject-" + f.unique()
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM push_subscriptions WHERE endpoint LIKE $1`, good+"%")
	})

	enablePush(t)
	for name, body := range map[string]map[string]any{
		"http endpoint":   {"endpoint": "http://fcm.googleapis.com/x", "keys": keys},
		"foreign host":    {"endpoint": "https://evil.example.com/x", "keys": keys},
		"missing keys":    {"endpoint": good},
		"native platform": {"endpoint": good, "keys": keys, "platform": "ios"},
	} {
		if status, _ := f.app(t, http.MethodPost, "/push-subscriptions", f.tokenA, body); status != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, status)
		}
	}

	disablePush(t)
	if status, _ := f.app(t, http.MethodPost, "/push-subscriptions", f.tokenA, map[string]any{"endpoint": good, "keys": keys}); status != http.StatusServiceUnavailable {
		t.Errorf("push disabled: got %d, want 503", status)
	}
	if n := f.pushCount(t, good); n != 0 {
		t.Error("nothing must be stored while push is disabled")
	}
}

func (f *notificationsFixture) unique() string {
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}

func (f *notificationsFixture) pushCount(t *testing.T, endpoint string) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM push_subscriptions WHERE endpoint = $1`, endpoint).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
