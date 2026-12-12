package notifications

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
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
	if err := pool.QueryRow(ctx, `SELECT to_regclass('notifications') IS NOT NULL`).Scan(&present); err != nil || !present {
		t.Skip("notifications table missing, apply migration 027")
	}
	return pool
}

func newUser(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	ctx := context.Background()
	suffix := time.Now().UnixNano()
	var customerID, userID int
	email := fmt.Sprintf("notif-%d@test.invalid", suffix)
	if err := pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		email, fmt.Sprintf("cus_notif_%d", suffix)).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, $2, 'Notif', $3, 'active') RETURNING id`,
		customerID, email, fmt.Sprintf("notif_%d", suffix)).Scan(&userID); err != nil {
		t.Fatalf("insert app user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, userID)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	return userID
}

type recordingChannel struct {
	mu    sync.Mutex
	calls []Notification
}

func (c *recordingChannel) Deliver(_ context.Context, n Notification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, n)
	return nil
}

func (c *recordingChannel) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

func withChannel(t *testing.T) *recordingChannel {
	t.Helper()
	channelsMu.Lock()
	saved := channels
	rec := &recordingChannel{}
	channels = []Channel{rec}
	channelsMu.Unlock()
	t.Cleanup(func() {
		channelsMu.Lock()
		channels = saved
		channelsMu.Unlock()
	})
	return rec
}

func countRows(t *testing.T, pool *pgxpool.Pool, userID int) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM notifications WHERE app_user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCategoryOf(t *testing.T) {
	cases := []struct {
		in   Type
		want Category
		ok   bool
	}{
		{TypeShipment, CategoryShipment, true},
		{TypeForumReply, CategoryCommunity, true},
		{TypeForumLike, CategoryCommunity, true},
		{TypeBadge, CategoryCommunity, true},
		{TypeReminder, CategoryReminders, true},
		{TypeRatingReminder, CategoryReminders, true},
		{TypeModeration, "", false},
		{Type("unknown"), "", false},
	}
	for _, c := range cases {
		got, ok := CategoryOf(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("CategoryOf(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestNotify_RejectsInvalidInput(t *testing.T) {
	if _, err := Notify(context.Background(), nil, 1, Type("nope"), Payload{Title: "x"}); err == nil {
		t.Fatal("expected an error for an unknown type")
	}
	if _, err := Notify(context.Background(), nil, 1, TypeBadge, Payload{}); err == nil {
		t.Fatal("expected an error for an empty title")
	}
}

func TestNotify_StoresAndDelivers(t *testing.T) {
	pool := testPool(t)
	ch := withChannel(t)
	user := newUser(t, pool)
	ctx := context.Background()

	res, err := Notify(ctx, pool, user, TypeShipment, Payload{Title: "Ta box est en route", Body: "b", Link: "https://track.example/1"})
	if err != nil || !res.Stored || res.Merged || res.ID == 0 {
		t.Fatalf("Notify = %+v, %v", res, err)
	}
	if ch.count() != 1 || ch.calls[0].ID != res.ID || ch.calls[0].Link != "https://track.example/1" {
		t.Fatalf("channel calls = %+v", ch.calls)
	}
	items, next, err := List(ctx, pool, user, 0, 20)
	if err != nil || next != 0 || len(items) != 1 || items[0].Title != "Ta box est en route" || items[0].Count != 1 {
		t.Fatalf("List = %+v, %d, %v", items, next, err)
	}
}

func TestNotify_PreferencesSuppress(t *testing.T) {
	pool := testPool(t)
	ch := withChannel(t)
	user := newUser(t, pool)
	ctx := context.Background()

	off := false
	if _, err := SetPreferences(ctx, pool, user, PreferencesUpdate{Community: &off}); err != nil {
		t.Fatal(err)
	}

	res, err := Notify(ctx, pool, user, TypeForumReply, Payload{Title: "reply"})
	if err != nil || res.Stored {
		t.Fatalf("community off: %+v, %v", res, err)
	}
	if ch.count() != 0 || countRows(t, pool, user) != 0 {
		t.Fatalf("suppressed notification leaked: channel=%d rows=%d", ch.count(), countRows(t, pool, user))
	}

	if res, err := Notify(ctx, pool, user, TypeShipment, Payload{Title: "ship"}); err != nil || !res.Stored {
		t.Fatalf("shipment must still be stored: %+v, %v", res, err)
	}
	if ch.count() != 1 {
		t.Fatalf("channel calls = %d, want 1", ch.count())
	}

	allOff := false
	if _, err := SetPreferences(ctx, pool, user, PreferencesUpdate{Shipment: &allOff, Reminders: &allOff}); err != nil {
		t.Fatal(err)
	}
	if res, err := Notify(ctx, pool, user, TypeModeration, Payload{Title: "masqué"}); err != nil || !res.Stored {
		t.Fatalf("moderation must always be stored: %+v, %v", res, err)
	}
	if res, err := Notify(ctx, pool, user, TypeReminder, Payload{Title: "rappel"}); err != nil || res.Stored {
		t.Fatalf("reminders off: %+v, %v", res, err)
	}
}

func TestNotify_GroupingWithinWindow(t *testing.T) {
	pool := testPool(t)
	ch := withChannel(t)
	user := newUser(t, pool)
	ctx := context.Background()

	p := Payload{
		Title:    "x",
		GroupKey: "like:topic:1",
		Window:   time.Hour,
		TitleFor: func(n int) string { return fmt.Sprintf("%d likes", n) },
	}
	for i := 0; i < 10; i++ {
		res, err := Notify(ctx, pool, user, TypeForumLike, p)
		if err != nil || !res.Stored || res.Merged != (i > 0) {
			t.Fatalf("call %d: %+v, %v", i, res, err)
		}
	}
	items, _, err := List(ctx, pool, user, 0, 20)
	if err != nil || len(items) != 1 || items[0].Count != 10 || items[0].Title != "10 likes" {
		t.Fatalf("List = %+v, %v", items, err)
	}
	if ch.count() != 10 || !ch.calls[9].Merged || ch.calls[9].Count != 10 {
		t.Fatalf("channel calls = %d", ch.count())
	}

	if _, err := pool.Exec(ctx, `UPDATE notifications SET created_at = NOW() - INTERVAL '2 hours' WHERE app_user_id = $1`, user); err != nil {
		t.Fatal(err)
	}
	res, err := Notify(ctx, pool, user, TypeForumLike, p)
	if err != nil || res.Merged {
		t.Fatalf("after window: %+v, %v", res, err)
	}
	if n := countRows(t, pool, user); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
}

func TestNotify_MergeResetsReadAt(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	ctx := context.Background()

	p := Payload{Title: "like", GroupKey: "like:topic:2", Window: time.Hour}
	first, err := Notify(ctx, pool, user, TypeForumLike, p)
	if err != nil {
		t.Fatal(err)
	}
	if err := MarkRead(ctx, pool, user, []int{first.ID}, false); err != nil {
		t.Fatal(err)
	}
	if n, _ := UnreadCount(ctx, pool, user); n != 0 {
		t.Fatalf("unread = %d, want 0", n)
	}
	if _, err := Notify(ctx, pool, user, TypeForumLike, p); err != nil {
		t.Fatal(err)
	}
	if n, _ := UnreadCount(ctx, pool, user); n != 1 {
		t.Fatalf("unread after merge = %d, want 1", n)
	}
}

func TestNotify_ConcurrentGroupingProducesOneRow(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	ctx := context.Background()

	p := Payload{Title: "like", GroupKey: "like:topic:3", Window: time.Hour}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Notify(ctx, pool, user, TypeForumLike, p); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	items, _, err := List(ctx, pool, user, 0, 20)
	if err != nil || len(items) != 1 || items[0].Count != 8 {
		t.Fatalf("List = %+v, %v", items, err)
	}
}

func TestMarkRead_OwnRowsOnly(t *testing.T) {
	pool := testPool(t)
	owner, other := newUser(t, pool), newUser(t, pool)
	ctx := context.Background()

	res, err := Notify(ctx, pool, owner, TypeBadge, Payload{Title: "badge"})
	if err != nil {
		t.Fatal(err)
	}
	if err := MarkRead(ctx, pool, other, []int{res.ID}, false); err != nil {
		t.Fatal(err)
	}
	if err := MarkRead(ctx, pool, other, nil, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := UnreadCount(ctx, pool, owner); n != 1 {
		t.Fatalf("owner unread = %d, want 1", n)
	}
	if err := MarkRead(ctx, pool, owner, nil, true); err != nil {
		t.Fatal(err)
	}
	if n, _ := UnreadCount(ctx, pool, owner); n != 0 {
		t.Fatalf("owner unread = %d, want 0", n)
	}
}

func TestList_CursorPagination(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	ctx := context.Background()

	for i := 1; i <= 5; i++ {
		if _, err := Notify(ctx, pool, user, TypeBadge, Payload{Title: fmt.Sprintf("n%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	page1, next, err := List(ctx, pool, user, 0, 2)
	if err != nil || len(page1) != 2 || next == 0 || page1[0].Title != "n5" || page1[1].Title != "n4" {
		t.Fatalf("page1 = %+v, %d, %v", page1, next, err)
	}
	page2, next, err := List(ctx, pool, user, next, 2)
	if err != nil || len(page2) != 2 || next == 0 || page2[0].Title != "n3" {
		t.Fatalf("page2 = %+v, %d, %v", page2, next, err)
	}
	page3, next, err := List(ctx, pool, user, next, 2)
	if err != nil || len(page3) != 1 || next != 0 || page3[0].Title != "n1" {
		t.Fatalf("page3 = %+v, %d, %v", page3, next, err)
	}
}

func TestPreferences_DefaultsAndMerge(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	ctx := context.Background()

	prefs, err := GetPreferences(ctx, pool, user)
	if err != nil || prefs != (Preferences{Shipment: true, Community: true, Reminders: true}) {
		t.Fatalf("defaults = %+v, %v", prefs, err)
	}
	off := false
	prefs, err = SetPreferences(ctx, pool, user, PreferencesUpdate{Community: &off})
	if err != nil || prefs != (Preferences{Shipment: true, Community: false, Reminders: true}) {
		t.Fatalf("first update = %+v, %v", prefs, err)
	}
	prefs, err = SetPreferences(ctx, pool, user, PreferencesUpdate{Reminders: &off})
	if err != nil || prefs != (Preferences{Shipment: true, Community: false, Reminders: false}) {
		t.Fatalf("second update = %+v, %v", prefs, err)
	}
}

func TestShipped(t *testing.T) {
	pool := testPool(t)
	user := newUser(t, pool)
	ctx := context.Background()

	if err := Shipped(ctx, pool, user, "https://track.example/42"); err != nil {
		t.Fatal(err)
	}
	items, _, err := List(ctx, pool, user, 0, 20)
	if err != nil || len(items) != 1 || items[0].Type != TypeShipment || items[0].Title != "Ta box est en route" ||
		items[0].Link == nil || *items[0].Link != "https://track.example/42" {
		t.Fatalf("List = %+v, %v", items, err)
	}
}
