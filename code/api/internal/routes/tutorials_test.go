package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

const tutorialsTestSecret = "test-secret-at-least-32-characters-long"

type tutorialsFixture struct {
	pool       *pgxpool.Pool
	srv        *httptest.Server
	token      string
	boxID      int
	otherBoxID int
	readyID    int
	pendingID  int
}

func newTutorialsFixture(t *testing.T) *tutorialsFixture {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT must point to a disposable postgres (never 5433)")
	}
	t.Setenv("JWT_SECRET", tutorialsTestSecret)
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

	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tutorials WHERE box_plan_id IN (SELECT id FROM box_plans WHERE name = 'BO tutorials test')`)
		_, _ = pool.Exec(ctx, `DELETE FROM video_assets WHERE s3_key_source LIKE 'bo-tutorials-test/%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM box_plans WHERE name = 'BO tutorials test'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	f := &tutorialsFixture{pool: pool}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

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
	for i, dst := range []*int{&f.boxID, &f.otherBoxID} {
		must(pool.QueryRow(ctx, `
			INSERT INTO box_plans (theme, level, slug, name, price_cents, stripe_product_id, stripe_price_id)
			VALUES ($1, $2, $3, 'BO tutorials test', 1000, 'prod_bt', 'price_bt') RETURNING id`,
			slots[i].theme, slots[i].level, fmt.Sprintf("bo-tutorials-test-box-%d", i)).Scan(dst))
	}
	must(pool.QueryRow(ctx, `
		INSERT INTO video_assets (s3_key_source, s3_key_mp4, status)
		VALUES ('bo-tutorials-test/a.mov', 'bo-tutorials-test/a.mp4', 'ready') RETURNING id`).Scan(&f.readyID))
	must(pool.QueryRow(ctx, `
		INSERT INTO video_assets (s3_key_source, status)
		VALUES ('bo-tutorials-test/b.mov', 'uploading') RETURNING id`).Scan(&f.pendingID))

	f.token, err = jwt.Sign(tutorialsTestSecret, "1", "admin@example.com", false, jwt.AudienceBackoffice, time.Hour)
	must(err)

	r := chi.NewRouter()
	r.Use(auth.Middleware)
	r.Mount("/tutorials", Tutorials())
	r.Mount("/box-plans", BoxPlans())
	r.Mount("/video-assets", VideoAssets())
	f.srv = httptest.NewServer(r)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *tutorialsFixture) call(t *testing.T, method, path string, body any, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, _ := http.NewRequest(method, f.srv.URL+path, &buf)
	req.Header.Set("Authorization", "Bearer "+f.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return res.StatusCode
}

func (f *tutorialsFixture) create(t *testing.T, box int, title string, asset *int, steps int) adminTutorialJSON {
	t.Helper()
	body := map[string]any{"boxPlanId": box, "title": title, "xp": 10, "videoAssetId": asset}
	var list []map[string]any
	for i := 1; i <= steps; i++ {
		list = append(list, map[string]any{"title": fmt.Sprintf("Step %d", i)})
	}
	body["steps"] = list
	body["materials"] = []map[string]any{{"label": "Hook"}, {"label": "Yarn"}}
	var out adminTutorialJSON
	if code := f.call(t, http.MethodPost, "/tutorials", body, &out); code != http.StatusCreated {
		t.Fatalf("create: %d", code)
	}
	return out
}

func (f *tutorialsFixture) publishedIDs(t *testing.T) map[int]int {
	t.Helper()
	c, err := loadCatalogue(context.Background(), f.pool, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]int{}
	for _, tut := range c.Tutorials {
		if tut.BoxPlanID == f.boxID {
			out[tut.ID] = tut.Position
		}
	}
	return out
}

func TestTutorialsAdmin_RequireAdminToken(t *testing.T) {
	f := newTutorialsFixture(t)
	for _, path := range []string{"/tutorials", fmt.Sprintf("/box-plans/%d/tutorials", f.boxID)} {
		method := http.MethodPost
		if strings.HasPrefix(path, "/box-plans") {
			method = http.MethodGet
		}
		req, _ := http.NewRequest(method, f.srv.URL+path, nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: %d", path, res.StatusCode)
		}
	}
}

func TestTutorials_CreatePublishAppearsInCatalogue(t *testing.T) {
	f := newTutorialsFixture(t)
	tut := f.create(t, f.boxID, "Mon premier Ami é", &f.readyID, 3)
	if tut.Status != "draft" || tut.Position != 1 || len(tut.Steps) != 3 || len(tut.Materials) != 2 {
		t.Fatalf("unexpected: %+v", tut)
	}
	if tut.Slug != "mon-premier-ami-e" {
		t.Fatalf("slug: %q", tut.Slug)
	}
	if _, ok := f.publishedIDs(t)[tut.ID]; ok {
		t.Fatal("draft visible in the app catalogue")
	}

	var published adminTutorialJSON
	if code := f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/publish", tut.ID), nil, &published); code != http.StatusOK {
		t.Fatalf("publish: %d", code)
	}
	if published.Status != "published" || published.PublishedAt == nil {
		t.Fatalf("unexpected: %+v", published)
	}
	if _, ok := f.publishedIDs(t)[tut.ID]; !ok {
		t.Fatal("published tutorial missing from the app catalogue")
	}

	var drafted adminTutorialJSON
	if code := f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/unpublish", tut.ID), nil, &drafted); code != http.StatusOK || drafted.Status != "draft" {
		t.Fatalf("unpublish: %d %+v", code, drafted)
	}
	if _, ok := f.publishedIDs(t)[tut.ID]; ok {
		t.Fatal("unpublished tutorial still visible")
	}
}

func TestTutorials_PublishRequiresReadyVideoAndStep(t *testing.T) {
	f := newTutorialsFixture(t)
	cases := map[string]adminTutorialJSON{
		"no video": f.create(t, f.boxID, "No video", nil, 2),
		"no step":  f.create(t, f.boxID, "No step", &f.readyID, 0),
	}
	var errBody map[string]string
	code := f.call(t, http.MethodPost, "/tutorials", map[string]any{"boxPlanId": f.boxID, "title": "Pending", "videoAssetId": f.pendingID}, &errBody)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("pending video accepted: %d", code)
	}
	for name, tut := range cases {
		var out map[string]string
		code := f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/publish", tut.ID), nil, &out)
		if code != http.StatusUnprocessableEntity || !strings.Contains(out["error"], "Impossible de publier") {
			t.Fatalf("%s: %d %v", name, code, out)
		}
		var status string
		_ = f.pool.QueryRow(context.Background(), `SELECT status FROM tutorials WHERE id = $1`, tut.ID).Scan(&status)
		if status != "draft" {
			t.Fatalf("%s: status %s", name, status)
		}
	}
	if code := f.call(t, http.MethodPost, "/tutorials/999999999/publish", nil, nil); code != http.StatusNotFound {
		t.Fatalf("unknown: %d", code)
	}
}

func TestTutorials_UpdateKeepsStepIDsAndReorders(t *testing.T) {
	f := newTutorialsFixture(t)
	tut := f.create(t, f.boxID, "Edit me", &f.readyID, 3)
	s := tut.Steps
	body := map[string]any{
		"title": "Edited", "xp": 20, "videoAssetId": f.readyID,
		"steps": []map[string]any{
			{"id": s[2].ID, "title": "C moved first"},
			{"title": "Brand new", "videoStartSec": 12},
			{"id": s[0].ID, "title": "A renamed"},
		},
		"materials": []map[string]any{{"label": "Only one"}},
	}
	var out adminTutorialJSON
	if code := f.call(t, http.MethodPut, fmt.Sprintf("/tutorials/%d", tut.ID), body, &out); code != http.StatusOK {
		t.Fatalf("update: %d", code)
	}
	if out.Title != "Edited" || out.XP != 20 || out.Slug != tut.Slug || len(out.Materials) != 1 || len(out.Steps) != 3 {
		t.Fatalf("unexpected: %+v", out)
	}
	if out.Steps[0].ID != s[2].ID || out.Steps[2].ID != s[0].ID || out.Steps[1].Position != 2 || *out.Steps[1].VideoStartSec != 12 {
		t.Fatalf("steps: %+v", out.Steps)
	}
	var gone bool
	_ = f.pool.QueryRow(context.Background(), `SELECT NOT EXISTS (SELECT 1 FROM tutorial_steps WHERE id = $1)`, s[1].ID).Scan(&gone)
	if !gone {
		t.Fatal("removed step still present")
	}

	body["steps"] = []map[string]any{{"id": 999999999, "title": "foreign"}}
	if code := f.call(t, http.MethodPut, fmt.Sprintf("/tutorials/%d", tut.ID), body, nil); code != http.StatusBadRequest {
		t.Fatalf("foreign step id: %d", code)
	}
	body["title"] = " "
	if code := f.call(t, http.MethodPut, fmt.Sprintf("/tutorials/%d", tut.ID), body, nil); code != http.StatusBadRequest {
		t.Fatalf("blank title: %d", code)
	}
	if code := f.call(t, http.MethodPut, "/tutorials/999999999", map[string]any{"title": "x"}, nil); code != http.StatusNotFound {
		t.Fatalf("unknown: %d", code)
	}
}

func TestTutorials_PublishedCannotLoseVideoOrSteps(t *testing.T) {
	f := newTutorialsFixture(t)
	tut := f.create(t, f.boxID, "Live", &f.readyID, 1)
	if code := f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/publish", tut.ID), nil, nil); code != http.StatusOK {
		t.Fatalf("publish: %d", code)
	}
	path := fmt.Sprintf("/tutorials/%d", tut.ID)
	if code := f.call(t, http.MethodPut, path, map[string]any{"title": "Live", "steps": []map[string]any{}, "videoAssetId": f.readyID}, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("no steps: %d", code)
	}
	if code := f.call(t, http.MethodPut, path, map[string]any{"title": "Live", "steps": []map[string]any{{"id": tut.Steps[0].ID, "title": "S"}}}, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("no video: %d", code)
	}
}

func TestTutorials_DeleteOnlyDraft(t *testing.T) {
	f := newTutorialsFixture(t)
	draft := f.create(t, f.boxID, "Draft", nil, 0)
	live := f.create(t, f.boxID, "Live", &f.readyID, 1)
	f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/publish", live.ID), nil, nil)

	if code := f.call(t, http.MethodDelete, fmt.Sprintf("/tutorials/%d", live.ID), nil, nil); code != http.StatusConflict {
		t.Fatalf("published delete: %d", code)
	}
	f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/unpublish", live.ID), nil, nil)
	if code := f.call(t, http.MethodDelete, fmt.Sprintf("/tutorials/%d", live.ID), nil, nil); code != http.StatusConflict {
		t.Fatalf("unpublished-after-publish delete: %d", code)
	}
	if code := f.call(t, http.MethodDelete, fmt.Sprintf("/tutorials/%d", draft.ID), nil, nil); code != http.StatusNoContent {
		t.Fatalf("draft delete: %d", code)
	}
	if code := f.call(t, http.MethodDelete, fmt.Sprintf("/tutorials/%d", draft.ID), nil, nil); code != http.StatusNotFound {
		t.Fatalf("repeat delete: %d", code)
	}
}

func TestTutorials_ReorderChangesAppOrder(t *testing.T) {
	f := newTutorialsFixture(t)
	a := f.create(t, f.boxID, "A", &f.readyID, 1)
	b := f.create(t, f.boxID, "B", &f.readyID, 1)
	c := f.create(t, f.boxID, "C", &f.readyID, 1)
	other := f.create(t, f.otherBoxID, "Other", nil, 0)
	for _, id := range []int{a.ID, b.ID, c.ID} {
		f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/publish", id), nil, nil)
	}

	path := fmt.Sprintf("/box-plans/%d/tutorials/order", f.boxID)
	var list []adminTutorialJSON
	if code := f.call(t, http.MethodPut, path, map[string]any{"ids": []int{c.ID, a.ID, b.ID}}, &list); code != http.StatusOK {
		t.Fatalf("reorder: %d", code)
	}
	if len(list) != 3 || list[0].ID != c.ID || list[1].ID != a.ID || list[2].ID != b.ID || list[0].Position != 1 {
		t.Fatalf("order: %+v", list)
	}
	positions := f.publishedIDs(t)
	if positions[c.ID] != 1 || positions[a.ID] != 2 || positions[b.ID] != 3 {
		t.Fatalf("app order: %v", positions)
	}

	for name, ids := range map[string][]int{
		"missing":   {c.ID, a.ID},
		"duplicate": {c.ID, c.ID, a.ID},
		"foreign":   {c.ID, a.ID, other.ID},
	} {
		if code := f.call(t, http.MethodPut, path, map[string]any{"ids": ids}, nil); code != http.StatusBadRequest {
			t.Fatalf("%s: %d", name, code)
		}
	}

	var fetched []adminTutorialJSON
	if code := f.call(t, http.MethodGet, fmt.Sprintf("/box-plans/%d/tutorials", f.boxID), nil, &fetched); code != http.StatusOK || len(fetched) != 3 || fetched[0].ID != c.ID || len(fetched[0].Steps) != 1 {
		t.Fatalf("list: %d %+v", code, fetched)
	}
	if code := f.call(t, http.MethodGet, "/box-plans/999999999/tutorials", nil, nil); code != http.StatusNotFound {
		t.Fatalf("unknown box: %d", code)
	}
}

func TestTutorials_UnpublishKeepsProgress(t *testing.T) {
	f := newTutorialsFixture(t)
	ctx := context.Background()
	tut := f.create(t, f.boxID, "Progress", &f.readyID, 1)
	f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/publish", tut.ID), nil, nil)

	var customerID, userID int
	email := "bo-tutorials-test@example.com"
	_, _ = f.pool.Exec(ctx, `DELETE FROM customers WHERE email = $1`, email)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `DELETE FROM app_users WHERE email = $1`, email)
		_, _ = f.pool.Exec(ctx, `DELETE FROM customers WHERE email = $1`, email)
	})
	if err := f.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, 'cus_bo_tut') RETURNING id`, email).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'T', 'bo-tutorials-test', 'active', NOW()) RETURNING id`, customerID, email).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO tutorial_progress (app_user_id, tutorial_id, completed_step_ids) VALUES ($1, $2, ARRAY[$3::bigint])`, userID, tut.ID, tut.Steps[0].ID); err != nil {
		t.Fatal(err)
	}

	f.call(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/unpublish", tut.ID), nil, nil)
	var n int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM tutorial_progress WHERE tutorial_id = $1`, tut.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("progress lost: %d %v", n, err)
	}
}

func TestVideoAssets_ListFiltersByStatus(t *testing.T) {
	f := newTutorialsFixture(t)
	var items []videoAssetListItem
	if code := f.call(t, http.MethodGet, "/video-assets?status=ready", nil, &items); code != http.StatusOK {
		t.Fatalf("list: %d", code)
	}
	var found bool
	for _, it := range items {
		if it.Status != "ready" {
			t.Fatalf("non-ready item: %+v", it)
		}
		if it.ID == int64(f.readyID) {
			found = it.Filename == "a.mov"
		}
		if it.ID == int64(f.pendingID) {
			t.Fatal("pending asset listed")
		}
	}
	if !found {
		t.Fatal("ready asset missing")
	}
	if code := f.call(t, http.MethodGet, "/video-assets?status=bogus", nil, nil); code != http.StatusBadRequest {
		t.Fatalf("bogus status: %d", code)
	}
}

func TestSlugifyTitle(t *testing.T) {
	cases := map[string]string{
		"Mon premier Ami é":  "mon-premier-ami-e",
		"  ---  ":            "tuto",
		"Maille   serrée !!": "maille-serree",
	}
	for in, want := range cases {
		if got := slugifyTitle(in); got != want {
			t.Fatalf("%q => %q want %q", in, got, want)
		}
	}
}
