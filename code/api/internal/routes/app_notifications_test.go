package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/jwt"
)

// --- Pure logic ---

func TestReplyRecipients(t *testing.T) {
	ptr := func(i int) *int { return &i }
	cases := []struct {
		name         string
		actor, topic int
		parent       *int
		want         []replyRecipient
	}{
		{"top-level comment on someone's topic", 1, 2, nil, []replyRecipient{{UserID: 2}}},
		{"top-level comment on own topic", 1, 1, nil, []replyRecipient{}},
		{"reply notifies parent then topic author", 1, 2, ptr(3), []replyRecipient{{UserID: 3, ToComment: true}, {UserID: 2}}},
		{"reply where parent is topic author is deduplicated", 1, 2, ptr(2), []replyRecipient{{UserID: 2, ToComment: true}}},
		{"reply to own comment notifies topic author only", 1, 2, ptr(1), []replyRecipient{{UserID: 2}}},
		{"reply to own comment on own topic notifies nobody", 1, 1, ptr(1), []replyRecipient{}},
		{"reply to someone on own topic", 1, 1, ptr(3), []replyRecipient{{UserID: 3, ToComment: true}}},
	}
	for _, c := range cases {
		got := replyRecipients(c.actor, c.topic, c.parent)
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLikeRecipient(t *testing.T) {
	if id, ok := likeRecipient(1, 2); !ok || id != 2 {
		t.Fatalf("got %d, %v", id, ok)
	}
	if _, ok := likeRecipient(1, 1); ok {
		t.Fatal("own content must not notify")
	}
}

func TestNotificationCursor(t *testing.T) {
	if id, err := decodeNotificationCursor(""); err != nil || id != 0 {
		t.Fatalf("empty: %d, %v", id, err)
	}
	if id, err := decodeNotificationCursor(encodeNotificationCursor(42)); err != nil || id != 42 {
		t.Fatalf("roundtrip: %d, %v", id, err)
	}
	for _, bad := range []string{"%%%", "bm90LWpzb24", encodeNotificationCursor(0)} {
		if _, err := decodeNotificationCursor(bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestNotificationsRoutes_RequireAppToken(t *testing.T) {
	t.Setenv("JWT_SECRET", forumTestSecret)
	r := chi.NewRouter()
	r.Use(auth.AppMiddleware)
	r.Mount("/", App())
	srv := httptest.NewServer(r)
	defer srv.Close()

	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/notifications"},
		{http.MethodPost, "/notifications/read"},
		{http.MethodGet, "/me/notification-preferences"},
		{http.MethodPut, "/me/notification-preferences"},
	} {
		res := doJSON(t, c.method, srv.URL+c.path, "", map[string]any{})
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without token: %d", c.method, c.path, res.StatusCode)
		}
	}
}

// --- Database-backed ---

type notificationsFixture struct {
	*moderationFixture
	appSrv *httptest.Server
}

func newNotificationsFixture(t *testing.T) *notificationsFixture {
	t.Helper()
	f := &notificationsFixture{moderationFixture: newModerationFixture(t)}
	if _, err := f.pool.Exec(context.Background(), `SELECT 1 FROM notifications LIMIT 0`); err != nil {
		t.Skipf("notifications table missing, apply migration 027: %v", err)
	}
	r := chi.NewRouter()
	r.Use(auth.AppMiddleware)
	r.Mount("/", App())
	f.appSrv = httptest.NewServer(r)
	t.Cleanup(f.appSrv.Close)
	return f
}

func (f *notificationsFixture) app(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	res := doJSON(t, method, f.appSrv.URL+path, token, body)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (f *notificationsFixture) items(t *testing.T, token string) []map[string]any {
	t.Helper()
	status, out := f.app(t, http.MethodGet, "/notifications", token, nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d %v", status, out)
	}
	raw := out["items"].([]any)
	items := make([]map[string]any, len(raw))
	for i, it := range raw {
		items[i] = it.(map[string]any)
	}
	return items
}

func (f *notificationsFixture) createTopic(t *testing.T, token string) int {
	t.Helper()
	status, topic := f.call(t, http.MethodPost, "/topics", token, map[string]any{"title": "Sujet", "body": "Contenu"})
	if status != http.StatusCreated {
		t.Fatalf("create topic: %d %v", status, topic)
	}
	return int(topic["id"].(float64))
}

func (f *notificationsFixture) comment(t *testing.T, token string, topicID int, parentID *int, body string) int {
	t.Helper()
	payload := map[string]any{"body": body}
	if parentID != nil {
		payload["parentId"] = *parentID
	}
	status, out := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), token, payload)
	if status != http.StatusCreated {
		t.Fatalf("comment: %d %v", status, out)
	}
	return int(out["id"].(float64))
}

func TestNotificationsAPI_ListReadAndPreferences(t *testing.T) {
	f := newNotificationsFixture(t)
	topicID := f.createTopic(t, f.tokenA)
	f.comment(t, f.tokenB, topicID, nil, "Premier")
	f.comment(t, f.tokenB, topicID, nil, "Second")

	status, out := f.app(t, http.MethodGet, "/notifications", f.tokenA, nil)
	if status != http.StatusOK || out["unreadCount"].(float64) != 2 || out["nextCursor"] != nil {
		t.Fatalf("list: %d %v", status, out)
	}
	items := out["items"].([]any)
	first := items[0].(map[string]any)
	if first["type"] != "forum_reply" || first["link"] != fmt.Sprintf("/community/topic/%d", topicID) || first["readAt"] != nil {
		t.Fatalf("item: %v", first)
	}

	if status, _ := f.app(t, http.MethodGet, "/notifications?cursor=%25%25", f.tokenA, nil); status != http.StatusBadRequest {
		t.Fatalf("malformed cursor: %d", status)
	}

	for _, body := range []any{map[string]any{}, map[string]any{"ids": []int{}}, map[string]any{"all": false}} {
		if status, _ := f.app(t, http.MethodPost, "/notifications/read", f.tokenA, body); status != http.StatusBadRequest {
			t.Fatalf("empty read body %v: %d", body, status)
		}
	}

	if status, out := f.app(t, http.MethodPost, "/notifications/read", f.tokenB, map[string]any{"ids": []int{int(first["id"].(float64))}}); status != http.StatusOK || out["unreadCount"].(float64) != 0 {
		t.Fatalf("foreign read: %d %v", status, out)
	}
	if got := f.items(t, f.tokenA)[0]["readAt"]; got != nil {
		t.Fatalf("another user must not mark my notification read: %v", got)
	}

	status, out = f.app(t, http.MethodPost, "/notifications/read", f.tokenA, map[string]any{"ids": []int{int(first["id"].(float64))}})
	if status != http.StatusOK || out["unreadCount"].(float64) != 1 {
		t.Fatalf("read one: %d %v", status, out)
	}
	status, out = f.app(t, http.MethodPost, "/notifications/read", f.tokenA, map[string]any{"all": true})
	if status != http.StatusOK || out["unreadCount"].(float64) != 0 {
		t.Fatalf("read all: %d %v", status, out)
	}

	status, out = f.app(t, http.MethodGet, "/me/notification-preferences", f.tokenA, nil)
	if status != http.StatusOK || out["shipment"] != true || out["community"] != true || out["reminders"] != true {
		t.Fatalf("default prefs: %d %v", status, out)
	}
	if status, _ := f.app(t, http.MethodPut, "/me/notification-preferences", f.tokenA, map[string]any{}); status != http.StatusBadRequest {
		t.Fatalf("empty prefs body: %d", status)
	}
	if status, _ := f.app(t, http.MethodPut, "/me/notification-preferences", f.tokenA, map[string]any{"community": "yes"}); status != http.StatusBadRequest {
		t.Fatalf("non-boolean pref: %d", status)
	}
	status, out = f.app(t, http.MethodPut, "/me/notification-preferences", f.tokenA, map[string]any{"community": false})
	if status != http.StatusOK || out["community"] != false || out["shipment"] != true {
		t.Fatalf("put prefs: %d %v", status, out)
	}

	f.comment(t, f.tokenB, topicID, nil, "Ignoré")
	if got := len(f.items(t, f.tokenA)); got != 2 {
		t.Fatalf("community off must suppress replies, items = %d", got)
	}
}

func TestNotificationsAPI_Pagination(t *testing.T) {
	f := newNotificationsFixture(t)
	topicID := f.createTopic(t, f.tokenA)
	for i := 0; i < notificationsPageSize+3; i++ {
		f.comment(t, f.tokenB, topicID, nil, fmt.Sprintf("c%d", i))
	}
	status, out := f.app(t, http.MethodGet, "/notifications", f.tokenA, nil)
	cursor, _ := out["nextCursor"].(string)
	if status != http.StatusOK || len(out["items"].([]any)) != notificationsPageSize || cursor == "" {
		t.Fatalf("page 1: %d %v", status, out)
	}
	status, out = f.app(t, http.MethodGet, "/notifications?cursor="+cursor, f.tokenA, nil)
	if status != http.StatusOK || len(out["items"].([]any)) != 3 || out["nextCursor"] != nil {
		t.Fatalf("page 2: %d %v", status, out)
	}
}

func TestNotificationsProducers_ReplyRecipients(t *testing.T) {
	f := newNotificationsFixture(t)
	topicID := f.createTopic(t, f.tokenA)

	f.comment(t, f.tokenA, topicID, nil, "Mon propre commentaire")
	if got := len(f.items(t, f.tokenA)); got != 0 {
		t.Fatalf("author must not be notified of own comment, got %d", got)
	}

	parentID := f.comment(t, f.tokenB, topicID, nil, "Bonjour")
	if got := f.items(t, f.tokenA); len(got) != 1 {
		t.Fatalf("topic author notifications = %d, want 1", len(got))
	}

	f.comment(t, f.tokenA, topicID, &parentID, "Merci pour ta réponse")
	items := f.items(t, f.tokenB)
	if len(items) != 1 || items[0]["type"] != "forum_reply" || items[0]["body"] != "Merci pour ta réponse" {
		t.Fatalf("parent author notifications: %v", items)
	}
	if got := len(f.items(t, f.tokenA)); got != 1 {
		t.Fatalf("replier must not be notified, got %d", got)
	}
}

func TestNotificationsProducers_LikesGroupedAndSelfIgnored(t *testing.T) {
	f := newNotificationsFixture(t)
	topicID := f.createTopic(t, f.tokenA)

	if status, _ := f.call(t, http.MethodPut, "/likes", f.tokenA, map[string]any{"targetType": "topic", "targetId": topicID}); status != http.StatusOK {
		t.Fatalf("self like: %d", status)
	}
	if got := len(f.items(t, f.tokenA)); got != 0 {
		t.Fatalf("self like must not notify, got %d", got)
	}

	if status, _ := f.call(t, http.MethodPut, "/likes", f.tokenB, map[string]any{"targetType": "topic", "targetId": topicID}); status != http.StatusOK {
		t.Fatalf("like: %d", status)
	}
	if status, _ := f.call(t, http.MethodPut, "/likes", f.tokenB, map[string]any{"targetType": "topic", "targetId": topicID}); status != http.StatusOK {
		t.Fatalf("repeat like: %d", status)
	}
	items := f.items(t, f.tokenA)
	if len(items) != 1 || items[0]["type"] != "forum_like" || items[0]["count"].(float64) != 1 {
		t.Fatalf("like notifications: %v", items)
	}

	f.addLikers(t, topicID, 9)
	items = f.items(t, f.tokenA)
	if len(items) != 1 || items[0]["count"].(float64) != 10 || items[0]["title"] != "10 personnes ont aimé ton sujet" {
		t.Fatalf("grouped like notification: %v", items)
	}
}

func (f *notificationsFixture) extraUser(t *testing.T, label string) (int, string) {
	t.Helper()
	ctx := context.Background()
	suffix := fmt.Sprintf("%s-%d", label, time.Now().UnixNano())
	email := "forum-extra-" + suffix + "@test.invalid"
	var customerID, userID int
	if err := f.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		email, "cus_forum_extra_"+suffix).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, $2, 'Extra', $3, 'active') RETURNING id`,
		customerID, email, "forum_extra_"+suffix).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `DELETE FROM forum_likes WHERE app_user_id = $1`, userID)
		_, _ = f.pool.Exec(ctx, `DELETE FROM forum_reports WHERE reporter_id = $1`, userID)
		_, _ = f.pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, userID)
		_, _ = f.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	token, err := jwt.Sign(forumTestSecret, strconv.Itoa(userID), email, false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return userID, token
}

func (f *notificationsFixture) addLikers(t *testing.T, topicID, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		_, token := f.extraUser(t, "liker")
		if status, _ := f.call(t, http.MethodPut, "/likes", token, map[string]any{"targetType": "topic", "targetId": topicID}); status != http.StatusOK {
			t.Fatalf("like %d: %d", i, status)
		}
	}
}

func TestNotificationsProducers_Moderation(t *testing.T) {
	f := newNotificationsFixture(t)
	topicID := f.createTopic(t, f.tokenA)

	if status, out := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": topicID, "reason": "Spam"}); status != http.StatusOK {
		t.Fatalf("hide: %d %v", status, out)
	}
	items := f.items(t, f.tokenA)
	if len(items) != 1 || items[0]["type"] != "moderation" || items[0]["title"] != "Ton contenu a été masqué" {
		t.Fatalf("hide notification: %v", items)
	}

	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "suspend", "targetType": "user", "targetId": f.userA, "reason": "Harcèlement", "days": 7}); status != http.StatusOK {
		t.Fatalf("suspend: %d", status)
	}
	if status, _ := f.app(t, http.MethodPut, "/me/notification-preferences", f.tokenA, map[string]any{"community": false, "shipment": false, "reminders": false}); status != http.StatusOK {
		t.Fatalf("prefs: %d", status)
	}
	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "unsuspend", "targetType": "user", "targetId": f.userA, "reason": "Clémence"}); status != http.StatusOK {
		t.Fatalf("unsuspend: %d", status)
	}
	items = f.items(t, f.tokenA)
	if len(items) != 3 || items[0]["title"] != "Ta suspension est levée" || items[1]["title"] != "Ton compte est suspendu pour 7 jours" {
		t.Fatalf("moderation notifications must ignore preferences: %v", items)
	}
}

func TestNotificationsProducers_AutoHideNotifiesAuthor(t *testing.T) {
	f := newNotificationsFixture(t)
	topicID := f.createTopic(t, f.tokenA)
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM moderation_actions WHERE target_type = 'topic' AND target_id = $1`, topicID)
	})

	tokens := []string{f.tokenB}
	for i := 0; i < forumReportHideThreshold-1; i++ {
		_, token := f.extraUser(t, "reporter")
		tokens = append(tokens, token)
	}
	for i, token := range tokens {
		if status, _ := f.call(t, http.MethodPost, "/reports", token, map[string]any{"targetType": "topic", "targetId": topicID, "reason": "spam"}); status != http.StatusCreated {
			t.Fatalf("report %d: %d", i, status)
		}
		want := 0
		if i == len(tokens)-1 {
			want = 1
		}
		if got := len(f.items(t, f.tokenA)); got != want {
			t.Fatalf("after report %d: %d notifications, want %d", i, got, want)
		}
	}
	items := f.items(t, f.tokenA)
	if items[0]["type"] != "moderation" || items[0]["title"] != "Ton contenu a été masqué" {
		t.Fatalf("auto-hide notification: %v", items[0])
	}
}

func TestNotificationsProducers_BadgeAfterTutorialCompletion(t *testing.T) {
	f := newProgressFixture(t)
	t1 := f.tutorials[0]
	f.complete(t, t1, f.steps[t1][0])
	r := f.complete(t, t1, f.steps[t1][1])
	if len(r.NewBadges) != 1 {
		t.Fatalf("expected one new badge, got %v", badgeIDs(r))
	}

	var out struct {
		Items []struct {
			Type  string `json:"type"`
			Title string `json:"title"`
			Link  string `json:"link"`
		} `json:"items"`
		UnreadCount int `json:"unreadCount"`
	}
	if code := f.do(t, http.MethodGet, "/notifications", &out); code != http.StatusOK {
		t.Fatalf("list: %d", code)
	}
	if len(out.Items) != 1 || out.Items[0].Type != "badge" || out.Items[0].Link != "/profil" || out.UnreadCount != 1 {
		t.Fatalf("badge notification: %+v", out)
	}
}
