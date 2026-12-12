package reminders

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/gamification"
	"github.com/myhobbees/api/internal/notifications"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" {
		port = "5433"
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
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	var present bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('reminder_log') IS NOT NULL`).Scan(&present); err != nil || !present {
		t.Skip("reminder_log table missing, apply migration 030")
	}
	return pool
}

func newUser(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	var customerID, userID int
	email := fmt.Sprintf("remind-%d@test.invalid", suffix)
	if err := pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		email, fmt.Sprintf("cus_remind_%d", suffix)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, $2, 'Remind', $3, 'active') RETURNING id`,
		customerID, email, fmt.Sprintf("remind_%d", suffix)).Scan(&userID); err != nil {
		t.Fatalf("insert app user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	return userID
}

func addActivity(t *testing.T, pool *pgxpool.Pool, userID int, today time.Time, offsets ...int) {
	t.Helper()
	for _, off := range offsets {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO activity_days (app_user_id, day) VALUES ($1, $2)`, userID, today.AddDate(0, 0, off)); err != nil {
			t.Fatalf("insert activity day: %v", err)
		}
	}
}

var (
	boxCounter atomic.Int32
	boxThemes  = []string{"peinture", "couture", "macrame", "broderie", "tricot", "crochet"}
)

func addTutorial(t *testing.T, pool *pgxpool.Pool, userID, steps, done, idleDays int, completed bool) int {
	t.Helper()
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	n := int(boxCounter.Add(1)) - 1
	var boxID, tutorialID int
	if err := pool.QueryRow(ctx, `
		INSERT INTO box_plans (theme, level, slug, name, price_cents, stripe_product_id, stripe_price_id)
		VALUES ($1, $2, $3, 'Reminders test', 1000, 'prod_rm', 'price_rm') RETURNING id`,
		boxThemes[n%len(boxThemes)], n/len(boxThemes)%3+1, fmt.Sprintf("reminders-test-%d", suffix)).Scan(&boxID); err != nil {
		t.Fatalf("insert box: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO tutorials (box_plan_id, position, title, slug, status)
		VALUES ($1, 1, 'Mon tuto', $2, 'published') RETURNING id`,
		boxID, fmt.Sprintf("reminders-test-%d", suffix)).Scan(&tutorialID); err != nil {
		t.Fatalf("insert tutorial: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tutorials WHERE id = $1`, tutorialID)
		_, _ = pool.Exec(ctx, `DELETE FROM box_plans WHERE id = $1`, boxID)
	})
	var stepIDs []int64
	for p := 1; p <= steps; p++ {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO tutorial_steps (tutorial_id, position, title) VALUES ($1, $2, 'S') RETURNING id`,
			tutorialID, p).Scan(&id); err != nil {
			t.Fatalf("insert step: %v", err)
		}
		stepIDs = append(stepIDs, id)
	}
	var completedAt *time.Time
	if completed {
		now := time.Now()
		completedAt = &now
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO tutorial_progress (app_user_id, tutorial_id, completed_step_ids, started_at, updated_at, completed_at)
		VALUES ($1, $2, $3, NOW() - make_interval(days => $4), NOW() - make_interval(days => $4), $5)`,
		userID, tutorialID, stepIDs[:done], idleDays, completedAt); err != nil {
		t.Fatalf("insert progress: %v", err)
	}
	return tutorialID
}

func titles(t *testing.T, pool *pgxpool.Pool, userID int) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT title FROM notifications WHERE app_user_id = $1 AND type = 'reminder' ORDER BY id`, userID)
	if err != nil {
		t.Fatalf("query notifications: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, s)
	}
	return out
}

func run(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	now := time.Now()
	if _, err := Run(context.Background(), pool, now); err != nil {
		t.Fatalf("run: %v", err)
	}
	return gamification.DayOf(now)
}

func today() time.Time { return gamification.DayOf(time.Now()) }

type recordingChannel struct {
	mu    sync.Mutex
	calls map[int]int
}

func (c *recordingChannel) Deliver(_ context.Context, n notifications.Notification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls[n.UserID]++
	return nil
}

func (c *recordingChannel) count(userID int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[userID]
}

func TestStreakReminder(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	addActivity(t, pool, user, today(), -1, -2, -3, -4, -5)

	run(t, pool)

	got := titles(t, pool, user)
	if len(got) != 1 || got[0] != "Ta série de 5 jours est en jeu !" {
		t.Fatalf("expected the 5-day streak reminder, got %v", got)
	}
}

func TestNoStreakReminder(t *testing.T) {
	pool := testPool(t)
	cases := map[string][]int{
		"active today":   {0, -1, -2, -3, -4},
		"streak under 3": {-1, -2},
		"broken streak":  {-2, -3, -4, -5},
	}
	for name, offsets := range cases {
		t.Run(name, func(t *testing.T) {
			user := newUser(t, pool)
			addActivity(t, pool, user, today(), offsets...)
			run(t, pool)
			if got := titles(t, pool, user); len(got) != 0 {
				t.Fatalf("expected no reminder, got %v", got)
			}
		})
	}
}

func TestStaleTutorialReminder(t *testing.T) {
	pool := testPool(t)

	plural := newUser(t, pool)
	tutorialID := addTutorial(t, pool, plural, 4, 1, 6, false)
	single := newUser(t, pool)
	addTutorial(t, pool, single, 3, 2, 5, false)

	run(t, pool)

	if got := titles(t, pool, plural); len(got) != 1 || got[0] != "Plus que 3 étapes pour finir « Mon tuto »" {
		t.Fatalf("plural: got %v", got)
	}
	if got := titles(t, pool, single); len(got) != 1 || got[0] != "Plus qu'une étape pour finir « Mon tuto »" {
		t.Fatalf("single: got %v", got)
	}
	var link string
	if err := pool.QueryRow(context.Background(), `SELECT link FROM notifications WHERE app_user_id = $1`, plural).Scan(&link); err != nil {
		t.Fatalf("link: %v", err)
	}
	if want := fmt.Sprintf("/tutorial/%d", tutorialID); link != want {
		t.Fatalf("link = %q, want %q", link, want)
	}
}

func TestNoTutorialReminder(t *testing.T) {
	pool := testPool(t)
	cases := map[string]struct {
		steps, done, idle int
		completed         bool
	}{
		"touched recently": {3, 1, 4, false},
		"completed":        {3, 3, 9, true},
		"no step done":     {3, 0, 9, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			user := newUser(t, pool)
			addTutorial(t, pool, user, c.steps, c.done, c.idle, c.completed)
			run(t, pool)
			if got := titles(t, pool, user); len(got) != 0 {
				t.Fatalf("expected no reminder, got %v", got)
			}
		})
	}
}

func TestRemindersDisabled(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	addActivity(t, pool, user, today(), -1, -2, -3)
	addTutorial(t, pool, user, 3, 1, 8, false)
	off := false
	if _, err := notifications.SetPreferences(context.Background(), pool, user, notifications.PreferencesUpdate{Reminders: &off}); err != nil {
		t.Fatalf("set preferences: %v", err)
	}

	run(t, pool)

	if got := titles(t, pool, user); len(got) != 0 {
		t.Fatalf("expected no reminder, got %v", got)
	}
	var logged int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM reminder_log WHERE app_user_id = $1`, user).Scan(&logged); err != nil || logged != 0 {
		t.Fatalf("reminder_log rows = %d (err %v), want 0", logged, err)
	}
}

func TestDailyCapPrefersStreak(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	addActivity(t, pool, user, today(), -1, -2, -3)
	addTutorial(t, pool, user, 3, 1, 8, false)

	run(t, pool)

	got := titles(t, pool, user)
	if len(got) != 1 || got[0] != "Ta série de 3 jours est en jeu !" {
		t.Fatalf("expected a single streak reminder, got %v", got)
	}
}

func TestWeeklyCap(t *testing.T) {
	pool := testPool(t)
	logDays := func(user int, offsets ...int) {
		for _, off := range offsets {
			if _, err := pool.Exec(context.Background(),
				`INSERT INTO reminder_log (app_user_id, sent_on, kind) VALUES ($1, $2, 'streak')`,
				user, today().AddDate(0, 0, off)); err != nil {
				t.Fatalf("insert reminder_log: %v", err)
			}
		}
	}

	capped := newUser(t, pool)
	addActivity(t, pool, capped, today(), -1, -2, -3)
	logDays(capped, -2, -4, -6)
	underCap := newUser(t, pool)
	addActivity(t, pool, underCap, today(), -1, -2, -3)
	logDays(underCap, -2, -4)
	outOfWindow := newUser(t, pool)
	addActivity(t, pool, outOfWindow, today(), -1, -2, -3)
	logDays(outOfWindow, -2, -4, -7)

	run(t, pool)

	if got := titles(t, pool, capped); len(got) != 0 {
		t.Fatalf("capped user got %v", got)
	}
	if got := titles(t, pool, underCap); len(got) != 1 {
		t.Fatalf("user under the weekly cap got %v", got)
	}
	if got := titles(t, pool, outOfWindow); len(got) != 1 {
		t.Fatalf("reminder older than 7 days must not count, got %v", got)
	}
}

func TestDoubleRunSendsOnce(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	addActivity(t, pool, user, today(), -1, -2, -3)
	ch := &recordingChannel{calls: map[int]int{}}
	notifications.Register(ch)

	run(t, pool)
	run(t, pool)

	if got := titles(t, pool, user); len(got) != 1 {
		t.Fatalf("sequential reruns produced %v", got)
	}
	if n := ch.count(user); n != 1 {
		t.Fatalf("channels fired %d times, want 1", n)
	}
}

func TestConcurrentRunsSendOnce(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	addActivity(t, pool, user, today(), -1, -2, -3)
	ch := &recordingChannel{calls: map[int]int{}}
	notifications.Register(ch)

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Run(context.Background(), pool, time.Now()); err != nil {
				t.Errorf("run: %v", err)
			}
		}()
	}
	wg.Wait()

	if got := titles(t, pool, user); len(got) != 1 {
		t.Fatalf("concurrent runs produced %v", got)
	}
	if n := ch.count(user); n != 1 {
		t.Fatalf("channels fired %d times, want 1", n)
	}
}

func TestInactiveUserGetsNothing(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	addActivity(t, pool, user, today(), -1, -2, -3)
	if _, err := pool.Exec(context.Background(), `UPDATE app_users SET status = 'disabled' WHERE id = $1`, user); err != nil {
		t.Fatalf("disable: %v", err)
	}
	run(t, pool)
	if got := titles(t, pool, user); len(got) != 0 {
		t.Fatalf("disabled user got %v", got)
	}
}

func TestBatchLimitResumesOnNextRun(t *testing.T) {
	pool := testPool(t)
	var users []int
	for i := 0; i < 3; i++ {
		u := newUser(t, pool)
		addActivity(t, pool, u, today(), -1, -2, -3)
		users = append(users, u)
	}
	batchLimit = 2
	t.Cleanup(func() { batchLimit = BatchSize })

	sum, err := Run(context.Background(), pool, time.Now())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !sum.More || sum.Streak != 2 {
		t.Fatalf("first run summary = %+v, want 2 sent and more", sum)
	}
	if _, err := Run(context.Background(), pool, time.Now()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	for _, u := range users {
		if got := titles(t, pool, u); len(got) != 1 {
			t.Fatalf("user %d got %v after two runs", u, got)
		}
	}
}
