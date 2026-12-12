package routes

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

const catalogueTestSecret = "test-secret-at-least-32-characters-long"

type catalogueFixture struct {
	pool        *pgxpool.Pool
	srv         *httptest.Server
	paidToken   string
	unpaidToken string
	paidUserID  int
	published   int
	noVideo     int
	draft       int
	draftOnly   int
	boxB        int
	planID      int
	stepIDs     []int
}

func newCatalogueFixture(t *testing.T) *catalogueFixture {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT must point to a disposable postgres (never 5433)")
	}
	t.Setenv("JWT_SECRET", catalogueTestSecret)
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", port)
	t.Setenv("DB_NAME", "myhobbees_loc")
	t.Setenv("DB_USERNAME", "myhobbees")
	t.Setenv("DB_PASSWORD", "myhobbees")
	t.Setenv("DB_SSLMODE", "disable")

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MEDIA_VIDEO_CDN_DOMAIN", "videos.example.test")
	t.Setenv("CLOUDFRONT_VIDEO_KEY_ID", "KTEST")
	t.Setenv("CLOUDFRONT_VIDEO_PRIVATE_KEY", string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})))

	ctx := context.Background()
	pool, err := db.Pool(ctx)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}

	f := &catalogueFixture{pool: pool}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tutorials WHERE slug LIKE 'catalogue-test-%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM video_assets WHERE s3_key_source LIKE 'catalogue-test/%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM orders WHERE stripe_payment_intent_id = 'pi_catalogue_test'`)
		_, _ = pool.Exec(ctx, `DELETE FROM subscriptions WHERE stripe_subscription_id LIKE 'sub_catalogue_test_%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM subscription_plans WHERE name = 'Catalogue test plan'`)
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE username LIKE 'catalogue-test-%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE email LIKE 'catalogue-test-%@example.com'`)
		_, _ = pool.Exec(ctx, `DELETE FROM box_plans WHERE name = 'Catalogue test'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	rows, err := pool.Query(ctx, `
		SELECT t.theme, l.level
		FROM unnest(ARRAY['crochet','tricot','broderie','macrame','couture','peinture']) AS t(theme),
		     generate_series(1, 3) AS l(level)
		WHERE NOT EXISTS (SELECT 1 FROM box_plans b WHERE b.theme = t.theme AND b.level = l.level)
		ORDER BY t.theme, l.level LIMIT 2`)
	must(err)
	type slot struct {
		theme string
		level int
	}
	var slots []slot
	for rows.Next() {
		var sl slot
		must(rows.Scan(&sl.theme, &sl.level))
		slots = append(slots, sl)
	}
	rows.Close()
	if len(slots) < 2 {
		t.Skip("no free (theme, level) slots in box_plans")
	}
	var boxA, boxB int
	for i, dst := range []*int{&boxA, &boxB} {
		must(pool.QueryRow(ctx, `
			INSERT INTO box_plans (theme, level, slug, name, price_cents, stripe_product_id, stripe_price_id)
			VALUES ($1, $2, $3, 'Catalogue test', 1000, 'prod_ct', 'price_ct') RETURNING id`,
			slots[i].theme, slots[i].level, fmt.Sprintf("catalogue-test-box-%d", i)).Scan(dst))
	}
	f.boxB = boxB
	must(pool.QueryRow(ctx, `
		INSERT INTO subscription_plans (name, frequency, price_cents, stripe_product_id, stripe_price_id, kind)
		VALUES ('Catalogue test plan', 'monthly', 1990, 'prod_ctp', 'price_ctp', 'app_only') RETURNING id`).Scan(&f.planID))

	var readyAsset, pendingAsset int
	must(pool.QueryRow(ctx, `
		INSERT INTO video_assets (s3_key_source, s3_key_mp4, status)
		VALUES ('catalogue-test/a.mov', 'catalogue-test/a.mp4', 'ready') RETURNING id`).Scan(&readyAsset))
	must(pool.QueryRow(ctx, `
		INSERT INTO video_assets (s3_key_source, status)
		VALUES ('catalogue-test/b.mov', 'uploading') RETURNING id`).Scan(&pendingAsset))

	insertTutorial := func(box, position int, slug, status string, asset *int) int {
		var id int
		must(pool.QueryRow(ctx, `
			INSERT INTO tutorials (box_plan_id, position, title, slug, xp, status, video_asset_id)
			VALUES ($1, $2, 'T', $3, 10, $4, $5) RETURNING id`, box, position, slug, status, asset).Scan(&id))
		return id
	}
	f.published = insertTutorial(boxA, 1, "catalogue-test-published", "published", &readyAsset)
	f.noVideo = insertTutorial(boxA, 2, "catalogue-test-no-video", "published", &pendingAsset)
	f.draft = insertTutorial(boxA, 3, "catalogue-test-draft", "draft", &readyAsset)
	f.draftOnly = insertTutorial(boxB, 1, "catalogue-test-draft-only", "draft", nil)

	for p := 1; p <= 2; p++ {
		var sid int
		must(pool.QueryRow(ctx, `INSERT INTO tutorial_steps (tutorial_id, position, title) VALUES ($1, $2, 'S') RETURNING id`, f.published, p).Scan(&sid))
		f.stepIDs = append(f.stepIDs, sid)
	}
	must(func() error {
		_, err := pool.Exec(ctx, `INSERT INTO tutorial_materials (tutorial_id, position, label) VALUES ($1, 1, 'Crochet hook')`, f.published)
		return err
	}())

	newUser := func(name string, paid bool) (int, string) {
		var customerID, userID int
		email := fmt.Sprintf("catalogue-test-%s@example.com", name)
		must(pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`, email, "cus_ct_"+name).Scan(&customerID))
		must(pool.QueryRow(ctx, `
			INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
			VALUES ($1, $2, 'Test', $3, 'active', NOW()) RETURNING id`, customerID, email, "catalogue-test-"+name).Scan(&userID))
		if paid {
			_, err := pool.Exec(ctx, `
				INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_payment_intent_id)
				VALUES ($1, $2, 'one_off', 'pi_catalogue_test')`, boxA, customerID)
			must(err)
		}
		token, err := jwt.Sign(catalogueTestSecret, strconv.Itoa(userID), email, false, jwt.AudienceApp, time.Hour)
		must(err)
		return userID, token
	}
	f.paidUserID, f.paidToken = newUser("paid", true)
	_, f.unpaidToken = newUser("unpaid", false)

	r := chi.NewRouter()
	r.Use(auth.AppMiddleware)
	r.Mount("/", App())
	f.srv = httptest.NewServer(r)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *catalogueFixture) subscriber(t *testing.T, name, status string, periodEnd time.Time) string {
	t.Helper()
	ctx := context.Background()
	var customerID, userID int
	email := fmt.Sprintf("catalogue-test-%s@example.com", name)
	if err := f.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`, email, "cus_ct_"+name).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'Test', $3, 'active', NOW()) RETURNING id`, customerID, email, "catalogue-test-"+name).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, current_period_end)
		VALUES ($1, $2, $3, $4, $5)`, customerID, f.planID, "sub_catalogue_test_"+name, status, periodEnd); err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Sign(catalogueTestSecret, strconv.Itoa(userID), email, false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (f *catalogueFixture) get(t *testing.T, token, path string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, f.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return res.StatusCode
}

func tutorialIDs(c catalogueResponse) map[int]catalogueTutorial {
	out := map[int]catalogueTutorial{}
	for _, tut := range c.Tutorials {
		out[tut.ID] = tut
	}
	return out
}

func TestCatalogue_HidesDraftsAndReportsStatus(t *testing.T) {
	f := newCatalogueFixture(t)

	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO tutorial_progress (app_user_id, tutorial_id, completed_step_ids) VALUES ($1, $2, $3)`,
		f.paidUserID, f.published, []int64{int64(f.stepIDs[0])}); err != nil {
		t.Fatal(err)
	}

	var c catalogueResponse
	if code := f.get(t, f.paidToken, "/catalogue", &c); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if c.Locked {
		t.Fatal("paid user must not be locked")
	}
	byID := tutorialIDs(c)
	if _, ok := byID[f.draft]; ok {
		t.Fatal("draft tutorial must not appear")
	}
	if _, ok := byID[f.draftOnly]; ok {
		t.Fatal("draft-only tutorial must not appear")
	}
	if byID[f.published].Status != statusInProgress || byID[f.published].StepsCount != 2 {
		t.Fatalf("unexpected published entry: %+v", byID[f.published])
	}
	if byID[f.noVideo].Status != statusNotStarted {
		t.Fatalf("unexpected status: %+v", byID[f.noVideo])
	}
	for _, b := range c.BoxPlans {
		if b.ID == f.boxB {
			t.Fatal("box plan with only drafts must not appear")
		}
	}

	if _, err := f.pool.Exec(context.Background(),
		`UPDATE tutorial_progress SET completed_at = NOW() WHERE app_user_id = $1 AND tutorial_id = $2`,
		f.paidUserID, f.published); err != nil {
		t.Fatal(err)
	}
	f.get(t, f.paidToken, "/catalogue", &c)
	if tutorialIDs(c)[f.published].Status != statusCompleted {
		t.Fatalf("expected completed, got %+v", tutorialIDs(c)[f.published])
	}
}

func TestCatalogue_LockedWithoutAccess(t *testing.T) {
	f := newCatalogueFixture(t)

	var raw map[string]any
	if code := f.get(t, f.unpaidToken, "/catalogue", &raw); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if raw["locked"] != true {
		t.Fatalf("expected locked true, got %v", raw["locked"])
	}
	body, _ := json.Marshal(raw)
	if strings.Contains(string(body), "videos.example.test") || strings.Contains(string(body), "Signature") {
		t.Fatalf("no video URL may be returned: %s", body)
	}
}

func TestTutorialDetail_AccessRule(t *testing.T) {
	f := newCatalogueFixture(t)
	path := fmt.Sprintf("/tutorials/%d", f.published)

	var denied map[string]any
	if code := f.get(t, f.unpaidToken, path, &denied); code != http.StatusForbidden {
		t.Fatalf("no access must be 403, got %d", code)
	}
	if _, ok := denied["video"]; ok {
		t.Fatalf("no video in a 403: %v", denied)
	}

	var d tutorialDetail
	if code := f.get(t, f.paidToken, path, &d); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	if d.Video == nil {
		t.Fatal("paid user must get a signed video URL")
	}
	u, err := url.Parse(d.Video.URL)
	if err != nil || u.Host != "videos.example.test" || u.Path != "/catalogue-test/a.mp4" {
		t.Fatalf("unexpected URL %q", d.Video.URL)
	}
	if u.Query().Get("Signature") == "" || u.Query().Get("Key-Pair-Id") != "KTEST" {
		t.Fatalf("URL is not signed: %q", d.Video.URL)
	}
	assertExpiresIn(t, u, tutorialVideoTTL)
	if len(d.Steps) != 2 || len(d.Materials) != 1 || d.Materials[0].Label != "Crochet hook" {
		t.Fatalf("unexpected steps/materials: %+v", d)
	}
	if d.Progress.Status != statusNotStarted || d.Steps[0].Completed {
		t.Fatalf("unexpected progress: %+v", d.Progress)
	}

	var noVideo tutorialDetail
	if code := f.get(t, f.paidToken, fmt.Sprintf("/tutorials/%d", f.noVideo), &noVideo); code != http.StatusOK || noVideo.Video != nil {
		t.Fatalf("a video not ready must yield no URL, status %d video %+v", code, noVideo.Video)
	}
}

func TestTutorialDetail_DraftIsNotFound(t *testing.T) {
	f := newCatalogueFixture(t)
	for _, id := range []int{f.draft, f.draftOnly} {
		for name, token := range map[string]string{"paid": f.paidToken, "unpaid": f.unpaidToken} {
			code := f.get(t, token, fmt.Sprintf("/tutorials/%d", id), nil)
			want := http.StatusNotFound
			if name == "unpaid" {
				want = http.StatusForbidden
			}
			if code != want {
				t.Fatalf("draft %d as %s: want %d, got %d", id, name, want, code)
			}
		}
		if code := f.get(t, f.paidToken, fmt.Sprintf("/tutorials/%d/download", id), nil); code != http.StatusNotFound {
			t.Fatalf("draft download must be 404, got %d", code)
		}
	}
}

func TestTutorialDownload_AccessAndTTL(t *testing.T) {
	f := newCatalogueFixture(t)
	path := fmt.Sprintf("/tutorials/%d/download", f.published)

	if code := f.get(t, f.unpaidToken, path, nil); code != http.StatusForbidden {
		t.Fatalf("no access must be 403, got %d", code)
	}

	var v signedVideo
	if code := f.get(t, f.paidToken, path, &v); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	u, err := url.Parse(v.URL)
	if err != nil {
		t.Fatal(err)
	}
	assertExpiresIn(t, u, tutorialDownloadTTL)

	if code := f.get(t, f.paidToken, fmt.Sprintf("/tutorials/%d/download", f.noVideo), nil); code != http.StatusNotFound {
		t.Fatalf("no ready video must be 404, got %d", code)
	}
}

func TestTutorialRoutes_RequireAppToken(t *testing.T) {
	srv := httptest.NewServer(auth.AppMiddleware(App()))
	defer srv.Close()
	for _, path := range []string{"/catalogue", "/tutorials/1", "/tutorials/1/download"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s without token: want 401, got %d", path, res.StatusCode)
		}
	}
}

func TestProgressStatus(t *testing.T) {
	now := time.Now()
	cases := []struct {
		hasRow bool
		done   *time.Time
		want   string
	}{
		{false, nil, statusNotStarted},
		{true, nil, statusInProgress},
		{true, &now, statusCompleted},
	}
	for _, c := range cases {
		if got := progressStatus(c.hasRow, c.done); got != c.want {
			t.Fatalf("progressStatus(%v, %v) = %s, want %s", c.hasRow, c.done, got, c.want)
		}
	}
}

func assertExpiresIn(t *testing.T, u *url.URL, ttl time.Duration) {
	t.Helper()
	exp, err := strconv.ParseInt(u.Query().Get("Expires"), 10, 64)
	if err != nil {
		t.Fatalf("no Expires: %v", err)
	}
	got := time.Until(time.Unix(exp, 0))
	if got > ttl || got < ttl-time.Minute {
		t.Fatalf("expires in %s, want about %s", got, ttl)
	}
}

func TestTutorialRoutes_SubscriptionAccess(t *testing.T) {
	f := newCatalogueFixture(t)
	cases := []struct {
		name      string
		status    string
		periodEnd time.Time
		want      int
	}{
		{"active", "active", time.Now().AddDate(0, 1, 0), http.StatusOK},
		{"canceled-expired", "canceled", time.Now().Add(-time.Hour), http.StatusForbidden},
		{"past-due", "past_due", time.Now().AddDate(0, 1, 0), http.StatusForbidden},
	}
	for _, c := range cases {
		token := f.subscriber(t, c.name, c.status, c.periodEnd)
		for _, path := range []string{
			fmt.Sprintf("/tutorials/%d", f.published),
			fmt.Sprintf("/tutorials/%d/download", f.published),
		} {
			if code := f.get(t, token, path, nil); code != c.want {
				t.Fatalf("%s %s: want %d, got %d", c.name, path, c.want, code)
			}
		}
		var cat catalogueResponse
		f.get(t, token, "/catalogue", &cat)
		if cat.Locked != (c.want == http.StatusForbidden) {
			t.Fatalf("%s: locked = %v", c.name, cat.Locked)
		}
	}
}

func TestTutorialRoutes_OutOfRangeID(t *testing.T) {
	f := newCatalogueFixture(t)
	for _, path := range []string{"/tutorials/9999999999", "/tutorials/9999999999/download", "/tutorials/abc"} {
		if code := f.get(t, f.paidToken, path, nil); code != http.StatusNotFound {
			t.Fatalf("%s: want 404, got %d", path, code)
		}
	}
}
