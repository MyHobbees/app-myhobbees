package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myhobbees/api/internal/jwt"
)

func appStatusRequest(t *testing.T) *http.Request {
	t.Helper()
	token, err := jwt.Sign("test-secret-at-least-32-characters-long", "7", "a@b.fr", false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	return req
}

func TestAppMiddleware_LiveStatusCachedFor60s(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	var calls atomic.Int32
	status := "active"
	SetAppStatusLookup(func(context.Context, string) (string, error) {
		calls.Add(1)
		return status, nil
	})
	now := time.Now()
	appStatusNow = func() time.Time { return now }
	t.Cleanup(func() {
		SetAppStatusLookup(nil)
		appStatusNow = time.Now
	})

	handler := AppMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	do := func() int {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, appStatusRequest(t))
		return rec.Code
	}

	if got := do(); got != http.StatusOK {
		t.Fatalf("expected 200, got %d", got)
	}
	status = "disabled"
	now = now.Add(59 * time.Second)
	if got := do(); got != http.StatusOK {
		t.Fatalf("expected cached 200 inside 60s, got %d", got)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 lookup, got %d", calls.Load())
	}
	now = now.Add(2 * time.Second)
	if got := do(); got != http.StatusUnauthorized {
		t.Fatalf("expected 401 after cache expiry, got %d", got)
	}
}

func TestAppMiddleware_InvalidateAppStatusRefusesImmediately(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	status := "active"
	SetAppStatusLookup(func(context.Context, string) (string, error) { return status, nil })
	t.Cleanup(func() { SetAppStatusLookup(nil) })

	handler := AppMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, appStatusRequest(t))
	status = "disabled"
	InvalidateAppStatus("7")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, appStatusRequest(t))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestAppMiddleware_UnknownUserAndLookupErrors(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	t.Cleanup(func() { SetAppStatusLookup(nil) })
	handler := AppMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	SetAppStatusLookup(func(context.Context, string) (string, error) { return "", ErrAppUserUnknown })
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, appStatusRequest(t))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown user: expected 401, got %d", rec.Code)
	}

	SetAppStatusLookup(func(context.Context, string) (string, error) { return "", context.DeadlineExceeded })
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, appStatusRequest(t))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("lookup error: expected 503, got %d", rec.Code)
	}
}
