package routes

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/jwt"
)

func TestValidateUsername(t *testing.T) {
	cases := map[string]bool{
		"abc":                   true,
		"ab":                    false,
		"bee.keeper_01":         true,
		"with space":            false,
		"accént":                false,
		"dash-es":               false,
		strings.Repeat("a", 30): true,
		strings.Repeat("a", 31): false,
		"":                      false,
	}
	for in, want := range cases {
		if got := validateUsername(in); got != want {
			t.Errorf("validateUsername(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestValidateAvatarUpload(t *testing.T) {
	if ext, msg := validateAvatarUpload("image/webp", 1024); ext != "webp" || msg != "" {
		t.Fatalf("webp: got %q %q", ext, msg)
	}
	if _, msg := validateAvatarUpload("application/pdf", 1024); msg != msgAvatarFormatRule {
		t.Fatalf("pdf: got %q", msg)
	}
	if _, msg := validateAvatarUpload("image/jpeg", 20*1024*1024); msg != msgAvatarSizeRule {
		t.Fatalf("20MB: got %q", msg)
	}
	if _, msg := validateAvatarUpload("image/png", avatarMaxBytes); msg != "" {
		t.Fatalf("exactly 5MB must pass: got %q", msg)
	}
	if _, msg := validateAvatarUpload("image/png", 0); msg != msgAvatarSizeRule {
		t.Fatalf("empty: got %q", msg)
	}
}

func TestOwnedAvatarKey(t *testing.T) {
	if !ownedAvatarKey("avatars/7/abc.png", 7) {
		t.Fatal("own key must pass")
	}
	for _, key := range []string{"avatars/8/abc.png", "forum/7/abc.png", "avatars/7/", "avatars/7/../8/x.png"} {
		if ownedAvatarKey(key, 7) {
			t.Fatalf("%q must be rejected", key)
		}
	}
}

func profileTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	secret := "test-secret-at-least-32-characters-long"
	t.Setenv("JWT_SECRET", secret)
	token, err := jwt.Sign(secret, "7", "user@myhobbees.fr", false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return httptest.NewServer(auth.AppMiddleware(App())), token
}

func doProfileRequest(t *testing.T, method, url, token, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, url, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestUpdateMyProfile_RejectsInvalidInputBeforeDatabase(t *testing.T) {
	srv, token := profileTestServer(t)
	defer srv.Close()

	for name, body := range map[string]string{
		"bad username": `{"displayName":"Camille","username":"a b"}`,
		"no name":      `{"displayName":" ","username":"camille"}`,
		"bad json":     `{`,
	} {
		res := doProfileRequest(t, http.MethodPatch, srv.URL+"/me", token, body)
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", name, res.StatusCode)
		}
	}
}

func TestPresignMyAvatar_RefusesPDFAndOversizedFiles(t *testing.T) {
	srv, token := profileTestServer(t)
	defer srv.Close()

	for name, body := range map[string]string{
		"pdf":   `{"contentType":"application/pdf","size":1000}`,
		"20 MB": `{"contentType":"image/jpeg","size":20971520}`,
	} {
		res := doProfileRequest(t, http.MethodPost, srv.URL+"/me/avatar", token, body)
		if res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", name, res.StatusCode)
		}
	}
}

func TestCompleteMyAvatar_RejectsForeignKey(t *testing.T) {
	srv, token := profileTestServer(t)
	defer srv.Close()

	res := doProfileRequest(t, http.MethodPut, srv.URL+"/me/avatar/complete", token, `{"key":"avatars/8/x.png"}`)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", res.StatusCode)
	}
}

func TestPresignMyAvatar_NotConfigured(t *testing.T) {
	srv, token := profileTestServer(t)
	defer srv.Close()
	for _, k := range []string{"MEDIA_VIDEO_BUCKET", "MEDIA_IMAGE_BUCKET", "MEDIA_VIDEO_CDN_DOMAIN", "MEDIA_IMAGE_CDN_DOMAIN", "CLOUDFRONT_VIDEO_KEY_ID", "CLOUDFRONT_VIDEO_PRIVATE_KEY"} {
		t.Setenv(k, "")
	}
	res := doProfileRequest(t, http.MethodPost, srv.URL+"/me/avatar", token, `{"contentType":"image/png","size":1000}`)
	if res.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected 502, got %d", res.StatusCode)
	}
}
