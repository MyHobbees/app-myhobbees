package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAppAuthRoutesArePublicAndSiblingsStayProtected(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret-at-least-32-characters-long")
	srv := httptest.NewServer(New())
	defer srv.Close()

	for _, path := range []string{"/v1/app/auth/login", "/v1/app/auth/password-reset/request"} {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader("not json"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s without a token = %d, want 400 from the handler", path, resp.StatusCode)
		}
	}

	resp, err := http.Post(srv.URL+"/v1/app/me/password", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/v1/app/me/password without a token = %d, want 401", resp.StatusCode)
	}
}
