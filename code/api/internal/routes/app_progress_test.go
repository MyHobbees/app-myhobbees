package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

const progressTestSecret = "test-secret-at-least-32-characters-long"

type progressFixture struct {
	pool      *pgxpool.Pool
	srv       *httptest.Server
	token     string
	userID    int
	tutorials []int
	steps     map[int][]int
}

func newProgressFixture(t *testing.T) *progressFixture {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT must point to a disposable postgres (never 5433)")
	}
	t.Setenv("JWT_SECRET", progressTestSecret)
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

	f := &progressFixture{pool: pool, steps: map[int][]int{}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}

	cleanup := func() {
		_, _ = pool.Exec(ctx, `DELETE FROM forum_topics WHERE author_id IN (SELECT id FROM app_users WHERE username = 'progress-test')`)
		_, _ = pool.Exec(ctx, `DELETE FROM tutorials WHERE slug LIKE 'progress-test-%'`)
		_, _ = pool.Exec(ctx, `DELETE FROM box_plans WHERE name = 'Progress test'`)
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE username = 'progress-test'`)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE email = 'progress-test@example.com'`)
	}
	cleanup()
	t.Cleanup(cleanup)

	var customerID, boxA, boxB, boxC int
	must(pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ('progress-test@example.com', 'cus_progress_test') RETURNING id`).Scan(&customerID))
	must(pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, 'progress-test@example.com', 'Test', 'progress-test', 'active') RETURNING id`, customerID).Scan(&f.userID))
	for i, theme := range []string{"crochet", "tricot", "broderie"} {
		var id int
		must(pool.QueryRow(ctx, `
			INSERT INTO box_plans (theme, level, slug, name, price_cents, stripe_product_id, stripe_price_id) VALUES ($1, 1, $1 || '-progress-test', 'Progress test', 1000, 'prod_pt', 'price_pt') RETURNING id`, theme).Scan(&id))
		switch i {
		case 0:
			boxA = id
		case 1:
			boxB = id
		default:
			boxC = id
		}
	}
	type spec struct {
		box, position, steps, xp int
	}
	for i, s := range []spec{{boxA, 1, 2, 100}, {boxA, 2, 1, 50}, {boxB, 1, 1, 30}, {boxC, 1, 1, 20}} {
		var tid int
		must(pool.QueryRow(ctx, `
			INSERT INTO tutorials (box_plan_id, position, title, slug, xp, status)
			VALUES ($1, $2, 'T', $3, $4, 'published') RETURNING id`,
			s.box, s.position, fmt.Sprintf("progress-test-%d", i), s.xp).Scan(&tid))
		f.tutorials = append(f.tutorials, tid)
		for p := 1; p <= s.steps; p++ {
			var sid int
			must(pool.QueryRow(ctx, `INSERT INTO tutorial_steps (tutorial_id, position, title) VALUES ($1, $2, 'S') RETURNING id`, tid, p).Scan(&sid))
			f.steps[tid] = append(f.steps[tid], sid)
		}
	}

	f.token, err = jwt.Sign(progressTestSecret, fmt.Sprint(f.userID), "progress-test@example.com", false, jwt.AudienceApp, time.Hour)
	must(err)
	r := chi.NewRouter()
	r.Use(auth.AppMiddleware)
	r.Mount("/", App())
	f.srv = httptest.NewServer(r)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *progressFixture) do(t *testing.T, method, path string, out any) int {
	t.Helper()
	req, _ := http.NewRequest(method, f.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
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

func (f *progressFixture) complete(t *testing.T, tutorial, step int) completeStepResponse {
	t.Helper()
	var out completeStepResponse
	path := fmt.Sprintf("/tutorials/%d/steps/%d/complete", tutorial, step)
	if code := f.do(t, http.MethodPost, path, &out); code != http.StatusOK {
		t.Fatalf("complete %s: status %d", path, code)
	}
	return out
}

func badgeIDs(r completeStepResponse) []string {
	ids := []string{}
	for _, b := range r.NewBadges {
		ids = append(ids, b.ID)
	}
	return ids
}

func TestCompleteStep_FlowAndIdempotence(t *testing.T) {
	f := newProgressFixture(t)
	t1, t2, t3, t4 := f.tutorials[0], f.tutorials[1], f.tutorials[2], f.tutorials[3]

	r := f.complete(t, t1, f.steps[t1][0])
	if r.TutorialCompleted || r.XPGained != 0 || len(r.NewBadges) != 0 {
		t.Fatalf("first step must not complete the tutorial: %+v", r)
	}

	r = f.complete(t, t1, f.steps[t1][0])
	if r.TutorialCompleted || r.XPGained != 0 {
		t.Fatalf("replayed step must be a no-op: %+v", r)
	}

	r = f.complete(t, t1, f.steps[t1][1])
	if !r.JustCompleted || !r.TutorialCompleted || r.BoxCompleted || r.XPGained != 100 {
		t.Fatalf("last step must complete tutorial with 100 xp, box still open: %+v", r)
	}
	if ids := badgeIDs(r); len(ids) != 1 || ids[0] != "premiere-creation" {
		t.Fatalf("expected premiere-creation, got %v", ids)
	}

	r = f.complete(t, t1, f.steps[t1][1])
	if r.JustCompleted || !r.TutorialCompleted || r.XPGained != 0 || len(r.NewBadges) != 0 {
		t.Fatalf("replay after completion must not re-award: %+v", r)
	}

	r = f.complete(t, t2, f.steps[t2][0])
	if !r.TutorialCompleted || !r.BoxCompleted || r.XPGained != 50 {
		t.Fatalf("second tutorial completes the box: %+v", r)
	}

	f.complete(t, t3, f.steps[t3][0])
	r = f.complete(t, t4, f.steps[t4][0])
	if ids := badgeIDs(r); len(ids) != 1 || ids[0] != "exploratrice" {
		t.Fatalf("expected exploratrice on the third theme, got %v", ids)
	}

	var progress progressResponse
	if code := f.do(t, http.MethodGet, "/me/progress", &progress); code != http.StatusOK {
		t.Fatalf("progress status %d", code)
	}
	if progress.Points != 200 || progress.Level != 1 || progress.NextLevelAt != 500 || progress.XPToNextLevel != 300 {
		t.Fatalf("unexpected points/level: %+v", progress)
	}
	if progress.Streak != 1 || len(progress.WeeklyActivity) != 7 || !progress.WeeklyActivity[6].Active {
		t.Fatalf("unexpected streak/week: %+v", progress)
	}
	unlocked := map[string]bool{}
	for _, b := range progress.Badges {
		unlocked[b.ID] = b.Unlocked
	}
	if len(progress.Badges) != 6 || !unlocked["premiere-creation"] || !unlocked["trois-tutos"] || !unlocked["exploratrice"] || unlocked["serie-7"] {
		t.Fatalf("unexpected badges: %+v", progress.Badges)
	}
}

func TestCompleteStep_StreakAcrossDays(t *testing.T) {
	f := newProgressFixture(t)
	ctx := context.Background()
	for _, offset := range []int{-1, -2} {
		if _, err := f.pool.Exec(ctx, `INSERT INTO activity_days (app_user_id, day) VALUES ($1, (NOW() AT TIME ZONE 'Europe/Paris')::date + $2::int)`, f.userID, offset); err != nil {
			t.Fatal(err)
		}
	}
	tid := f.tutorials[0]
	f.complete(t, tid, f.steps[tid][0])

	var progress progressResponse
	f.do(t, http.MethodGet, "/me/progress", &progress)
	if progress.Streak != 3 {
		t.Fatalf("expected streak 3, got %d", progress.Streak)
	}
}

func TestCompleteStep_MembreActifFromForum(t *testing.T) {
	f := newProgressFixture(t)
	if _, err := f.pool.Exec(context.Background(), `INSERT INTO forum_topics (author_id, title, body) VALUES ($1, 't', 'b')`, f.userID); err != nil {
		t.Fatal(err)
	}
	tid := f.tutorials[0]
	r := f.complete(t, tid, f.steps[tid][0])
	if ids := badgeIDs(r); len(ids) != 1 || ids[0] != "membre-actif" {
		t.Fatalf("expected membre-actif, got %v", ids)
	}
}

func TestCompleteStep_Rejections(t *testing.T) {
	f := newProgressFixture(t)
	t1, t2 := f.tutorials[0], f.tutorials[1]

	if code := f.do(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/steps/%d/complete", t1, f.steps[t2][0]), nil); code != http.StatusNotFound {
		t.Fatalf("step of another tutorial: want 404, got %d", code)
	}
	if code := f.do(t, http.MethodPost, "/tutorials/abc/steps/1/complete", nil); code != http.StatusNotFound {
		t.Fatalf("bad id: want 404, got %d", code)
	}
	if _, err := f.pool.Exec(context.Background(), `UPDATE tutorials SET status = 'draft' WHERE id = $1`, t1); err != nil {
		t.Fatal(err)
	}
	if code := f.do(t, http.MethodPost, fmt.Sprintf("/tutorials/%d/steps/%d/complete", t1, f.steps[t1][0]), nil); code != http.StatusNotFound {
		t.Fatalf("draft tutorial: want 404, got %d", code)
	}
}

func TestProgress_RejectsAdminToken(t *testing.T) {
	f := newProgressFixture(t)
	admin, err := jwt.Sign(progressTestSecret, "1", "a@b.c", false, jwt.AudienceBackoffice, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, f.srv.URL+"/me/progress", nil)
	req.Header.Set("Authorization", "Bearer "+admin)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("admin token must be refused, got %d", res.StatusCode)
	}
}
