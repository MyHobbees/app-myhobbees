package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/media"
)

type fakeVideoStorage struct {
	objectSize   int64
	objectExists bool
	multipartIDs []string
	completed    []media.CompletedPart
	aborted      []string
}

func (f *fakeVideoStorage) PresignUpload(_ context.Context, _, key string) (string, time.Time, error) {
	return "https://fake-s3/" + key + "?sig=1", time.Now().Add(time.Minute), nil
}

func (f *fakeVideoStorage) CreateVideoMultipart(_ context.Context, _, _ string) (string, error) {
	f.multipartIDs = append(f.multipartIDs, "upload-1")
	return "upload-1", nil
}

func (f *fakeVideoStorage) PresignVideoPart(_ context.Context, key, _ string, n int32) (string, time.Time, error) {
	return "https://fake-s3/" + key + "?part=" + string(rune('0'+n)), time.Now().Add(time.Hour), nil
}

func (f *fakeVideoStorage) CompleteVideoMultipart(_ context.Context, _, _ string, parts []media.CompletedPart) error {
	f.completed = parts
	f.objectExists = true
	return nil
}

func (f *fakeVideoStorage) AbortVideoMultipart(_ context.Context, _, uploadID string) error {
	f.aborted = append(f.aborted, uploadID)
	return nil
}

func (f *fakeVideoStorage) VideoObjectSize(_ context.Context, _ string) (int64, error) {
	if !f.objectExists {
		return 0, media.ErrObjectNotFound
	}
	return f.objectSize, nil
}

func (f *fakeVideoStorage) SignVideoURL(key string, _ time.Duration) (string, time.Time, error) {
	return "https://cdn.fake/" + key + "?Signature=x", time.Now().Add(time.Minute), nil
}

func videoAssetsServer(t *testing.T, storage *fakeVideoStorage) *httptest.Server {
	t.Helper()
	t.Setenv("JWT_SECRET", adminsTestJWTSecret)
	prev := newVideoStorage
	newVideoStorage = func(context.Context) (videoStorage, error) { return storage, nil }
	t.Cleanup(func() { newVideoStorage = prev })
	r := chi.NewRouter()
	r.Use(auth.Middleware)
	r.Mount("/video-assets", VideoAssets())
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

func decodeBody(t *testing.T, res *http.Response) map[string]any {
	t.Helper()
	defer res.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func TestCreateVideoAssetBodyValidate(t *testing.T) {
	cases := []struct {
		name string
		body createVideoAssetBody
		ok   bool
	}{
		{"mp4", createVideoAssetBody{"a.mp4", "video/mp4", 1000}, true},
		{"mov upper ext", createVideoAssetBody{"a.MOV", "video/quicktime", 1000}, true},
		{"exactly 2 GB", createVideoAssetBody{"a.mp4", "video/mp4", maxVideoSizeBytes}, true},
		{"pdf", createVideoAssetBody{"a.pdf", "application/pdf", 1000}, false},
		{"type mismatch ext", createVideoAssetBody{"a.pdf", "video/mp4", 1000}, false},
		{"webm", createVideoAssetBody{"a.webm", "video/webm", 1000}, false},
		{"zero size", createVideoAssetBody{"a.mp4", "video/mp4", 0}, false},
		{"too big", createVideoAssetBody{"a.mp4", "video/mp4", maxVideoSizeBytes + 1}, false},
		{"empty name", createVideoAssetBody{" ", "video/mp4", 10}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.body.validate() == ""; got != c.ok {
				t.Fatalf("ok=%v want %v", got, c.ok)
			}
		})
	}
}

func TestCompleteVideoAssetBodyValidate(t *testing.T) {
	if (completeVideoAssetBody{}).validate() != "" {
		t.Fatal("single upload body must be valid")
	}
	if (completeVideoAssetBody{UploadID: "u"}).validate() == "" {
		t.Fatal("multipart without parts must be invalid")
	}
	bad := completeVideoAssetBody{UploadID: "u", Parts: []completePartBody{{2, "a"}, {1, "b"}}}
	if bad.validate() == "" {
		t.Fatal("unordered parts must be invalid")
	}
}

func TestSanitizeVideoFilename(t *testing.T) {
	if got := sanitizeVideoFilename("Mon tuto é/../x.mp4"); strings.ContainsAny(got, " /é") {
		t.Fatalf("unsafe: %q", got)
	}
}

func TestVideoAssetsSingleFlow(t *testing.T) {
	pool := plansTestPool(t)
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `DELETE FROM tutorials`)
	_, _ = pool.Exec(ctx, `DELETE FROM video_assets`)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM video_assets`) })

	storage := &fakeVideoStorage{}
	srv := videoAssetsServer(t, storage)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	if res := doJSON(t, http.MethodPost, srv.URL+"/video-assets", "", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", res.StatusCode)
	}

	res := doJSON(t, http.MethodPost, srv.URL+"/video-assets", token, map[string]any{"filename": "a.pdf", "contentType": "application/pdf", "sizeBytes": 10})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-video: expected 400, got %d", res.StatusCode)
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/video-assets", token, map[string]any{"filename": "tuto 1.mp4", "contentType": "video/mp4", "sizeBytes": 5000})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d", res.StatusCode)
	}
	created := decodeBody(t, res)
	asset := created["asset"].(map[string]any)
	upload := created["upload"].(map[string]any)
	id := int64(asset["id"].(float64))
	if asset["status"] != "uploading" || upload["mode"] != "single" || upload["url"] == "" {
		t.Fatalf("unexpected create payload: %v", created)
	}

	completeURL := srv.URL + "/video-assets/" + itoa(id) + "/complete"
	res = doJSON(t, http.MethodPost, completeURL, token, map[string]any{})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("missing object: expected 409, got %d", res.StatusCode)
	}
	var status string
	_ = pool.QueryRow(ctx, `SELECT status FROM video_assets WHERE id = $1`, id).Scan(&status)
	if status != "uploading" {
		t.Fatalf("asset must stay uploading when object is missing, got %s", status)
	}

	res = doJSON(t, http.MethodGet, srv.URL+"/video-assets/"+itoa(id)+"/preview-url", token, nil)
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("preview before ready: expected 409, got %d", res.StatusCode)
	}

	storage.objectExists = true
	storage.objectSize = 5000
	res = doJSON(t, http.MethodPost, completeURL, token, map[string]any{})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("complete: expected 200, got %d", res.StatusCode)
	}
	done := decodeBody(t, res)
	if done["status"] != "ready" || done["sizeBytes"].(float64) != 5000 {
		t.Fatalf("unexpected complete payload: %v", done)
	}

	if res = doJSON(t, http.MethodPost, completeURL, token, map[string]any{}); res.StatusCode != http.StatusOK {
		t.Fatalf("complete is idempotent: got %d", res.StatusCode)
	}
	if res = doJSON(t, http.MethodPost, srv.URL+"/video-assets/"+itoa(id)+"/fail", token, nil); res.StatusCode != http.StatusConflict {
		t.Fatalf("fail on ready: expected 409, got %d", res.StatusCode)
	}

	res = doJSON(t, http.MethodGet, srv.URL+"/video-assets/"+itoa(id)+"/preview-url", token, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("preview: expected 200, got %d", res.StatusCode)
	}
	if url := decodeBody(t, res)["url"].(string); !strings.Contains(url, "Signature=") {
		t.Fatalf("expected signed url, got %s", url)
	}

	if res = doJSON(t, http.MethodPost, srv.URL+"/video-assets/999999/complete", token, map[string]any{}); res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown id: expected 404, got %d", res.StatusCode)
	}
}

func TestVideoAssetsMultipartAndFail(t *testing.T) {
	pool := plansTestPool(t)
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `DELETE FROM tutorials`)
	_, _ = pool.Exec(ctx, `DELETE FROM video_assets`)
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM video_assets`) })

	storage := &fakeVideoStorage{objectSize: 250 << 20}
	srv := videoAssetsServer(t, storage)
	token := tokenFor(t, 1, "admin@myhobbees.fr", false)

	res := doJSON(t, http.MethodPost, srv.URL+"/video-assets", token, map[string]any{"filename": "big.mov", "contentType": "video/quicktime", "sizeBytes": 250 << 20})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d", res.StatusCode)
	}
	created := decodeBody(t, res)
	upload := created["upload"].(map[string]any)
	id := int64(created["asset"].(map[string]any)["id"].(float64))
	if upload["mode"] != "multipart" || upload["uploadId"] != "upload-1" || upload["partCount"].(float64) != 3 {
		t.Fatalf("expected 3-part multipart, got %v", upload)
	}

	partsURL := srv.URL + "/video-assets/" + itoa(id) + "/parts"
	if res = doJSON(t, http.MethodPost, partsURL, token, map[string]any{"uploadId": "upload-1", "partNumber": 2}); res.StatusCode != http.StatusOK {
		t.Fatalf("part url: expected 200, got %d", res.StatusCode)
	}
	if res = doJSON(t, http.MethodPost, partsURL, token, map[string]any{"uploadId": "upload-1", "partNumber": 0}); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("part 0: expected 400, got %d", res.StatusCode)
	}
	completeURL := srv.URL + "/video-assets/" + itoa(id) + "/complete"
	res = doJSON(t, http.MethodPost, completeURL, token, map[string]any{"uploadId": "upload-1"})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("multipart without parts: expected 400, got %d", res.StatusCode)
	}
	parts := []map[string]any{{"partNumber": 1, "etag": "\"a\""}, {"partNumber": 2, "etag": "\"b\""}, {"partNumber": 3, "etag": "\"c\""}}
	res = doJSON(t, http.MethodPost, completeURL, token, map[string]any{"uploadId": "upload-1", "parts": parts})
	if res.StatusCode != http.StatusOK || len(storage.completed) != 3 {
		t.Fatalf("multipart complete: got %d, parts %d", res.StatusCode, len(storage.completed))
	}

	res = doJSON(t, http.MethodPost, srv.URL+"/video-assets", token, map[string]any{"filename": "x.mp4", "contentType": "video/mp4", "sizeBytes": 10})
	id2 := int64(decodeBody(t, res)["asset"].(map[string]any)["id"].(float64))
	res = doJSON(t, http.MethodPost, srv.URL+"/video-assets/"+itoa(id2)+"/fail", token, map[string]any{"uploadId": "upload-9"})
	if res.StatusCode != http.StatusOK || decodeBody(t, res)["status"] != "failed" {
		t.Fatalf("fail: expected failed status")
	}
	if len(storage.aborted) != 1 || storage.aborted[0] != "upload-9" {
		t.Fatalf("multipart not aborted: %v", storage.aborted)
	}
	res = doJSON(t, http.MethodPost, srv.URL+"/video-assets/"+itoa(id2)+"/complete", token, map[string]any{})
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("complete on failed: expected 409, got %d", res.StatusCode)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
