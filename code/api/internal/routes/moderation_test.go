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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/jwt"
)

type moderationFixture struct {
	*forumFixture
	modSrv     *httptest.Server
	adminID    int
	adminToken string
}

func newModerationFixture(t *testing.T) *moderationFixture {
	t.Helper()
	f := &moderationFixture{forumFixture: newForumFixture(t)}
	ctx := context.Background()
	email := fmt.Sprintf("mod-%d@test.invalid", time.Now().UnixNano())
	if err := f.pool.QueryRow(ctx, `INSERT INTO admins (email, password_hash) VALUES ($1, 'x') RETURNING id`, email).Scan(&f.adminID); err != nil {
		t.Fatalf("admin: %v", err)
	}
	token, err := jwt.Sign(forumTestSecret, strconv.Itoa(f.adminID), email, false, jwt.AudienceBackoffice, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	f.adminToken = token

	r := chi.NewRouter()
	r.Use(auth.Middleware)
	r.Mount("/moderation", Moderation())
	f.modSrv = httptest.NewServer(r)
	t.Cleanup(func() {
		f.modSrv.Close()
		_, _ = f.pool.Exec(ctx, `DELETE FROM forum_reports WHERE reporter_id IN ($1, $2)`, f.userA, f.userB)
		_, _ = f.pool.Exec(ctx, `DELETE FROM moderation_actions WHERE admin_id = $1 OR target_id IN ($2, $3)`, f.adminID, f.userA, f.userB)
		_, _ = f.pool.Exec(ctx, `DELETE FROM admins WHERE id = $1`, f.adminID)
	})
	return f
}

func (f *moderationFixture) mod(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	res := doJSON(t, method, f.modSrv.URL+"/moderation"+path, f.adminToken, body)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (f *moderationFixture) report(t *testing.T, reporter int, targetType string, id int, reason string) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(),
		`INSERT INTO forum_reports (reporter_id, target_type, target_id, reason) VALUES ($1, $2, $3, $4)`, reporter, targetType, id, reason); err != nil {
		t.Fatalf("seed report: %v", err)
	}
}

func (f *moderationFixture) seedTopicReport(t *testing.T, reason string) int {
	t.Helper()
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "Sujet", "body": "Contenu"})
	id := int(topic["id"].(float64))
	f.report(t, f.userB, "topic", id, reason)
	return id
}

func reportStatuses(t *testing.T, pool *pgxpool.Pool, targetType string, id int) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT status FROM forum_reports WHERE target_type = $1 AND target_id = $2`, targetType, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func TestModeration_RequiresAdminToken(t *testing.T) {
	f := newModerationFixture(t)
	res := doJSON(t, http.MethodGet, f.modSrv.URL+"/moderation/reports", f.tokenA, nil)
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("app token on admin route: %d", res.StatusCode)
	}
}

func TestModeration_ReportQueueGroupsByContent(t *testing.T) {
	f := newModerationFixture(t)
	id := f.seedTopicReport(t, "spam")
	f.report(t, f.userA, "topic", id, "harassment")

	status, out := f.mod(t, http.MethodGet, "/reports?status=open", nil)
	if status != http.StatusOK {
		t.Fatalf("reports: %d %v", status, out)
	}
	var found map[string]any
	for _, it := range out["items"].([]any) {
		m := it.(map[string]any)
		if int(m["targetId"].(float64)) == id && m["targetType"] == "topic" {
			found = m
		}
	}
	if found == nil {
		t.Fatalf("reported topic missing: %v", out)
	}
	if found["reportCount"].(float64) != 2 || len(found["reasons"].([]any)) != 2 {
		t.Fatalf("expected 2 reports and 2 reasons, got %v", found)
	}
	if found["author"].(map[string]any)["id"].(float64) != float64(f.userA) {
		t.Fatalf("author: %v", found["author"])
	}
	if out["openCount"].(float64) < 1 {
		t.Fatalf("openCount: %v", out["openCount"])
	}

	if status, _ := f.mod(t, http.MethodGet, "/reports?status=bogus", nil); status != http.StatusBadRequest {
		t.Fatalf("bogus status: %d", status)
	}
}

func TestModeration_HideTopicActionsReportsAndRestores(t *testing.T) {
	f := newModerationFixture(t)
	id := f.seedTopicReport(t, "spam")

	status, out := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": id, "reason": "Spam avéré"})
	if status != http.StatusOK || out["action"] != "hide" || int(out["adminId"].(float64)) != f.adminID {
		t.Fatalf("hide: %d %v", status, out)
	}
	if got := reportStatuses(t, f.pool, "topic", id); len(got) != 1 || got[0] != "actioned" {
		t.Fatalf("report statuses after hide: %v", got)
	}

	status, list := f.call(t, http.MethodGet, "/topics", f.tokenB, nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d", status)
	}
	for _, it := range list["items"].([]any) {
		if int(it.(map[string]any)["id"].(float64)) == id {
			t.Fatalf("hidden topic still listed for another member")
		}
	}
	if status, _ := f.call(t, http.MethodGet, "/topics/"+strconv.Itoa(id), f.tokenB, nil); status != http.StatusNotFound {
		t.Fatalf("hidden topic detail for other member: %d", status)
	}

	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": id, "reason": "again"}); status != http.StatusConflict {
		t.Fatalf("double hide: %d", status)
	}
	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "restore", "targetType": "topic", "targetId": id, "reason": "Erreur"}); status != http.StatusOK {
		t.Fatalf("restore: %d", status)
	}
	if status, _ := f.call(t, http.MethodGet, "/topics/"+strconv.Itoa(id), f.tokenB, nil); status != http.StatusOK {
		t.Fatalf("restored topic detail: %d", status)
	}

	_, hist := f.mod(t, http.MethodGet, fmt.Sprintf("/actions?targetType=topic&targetId=%d", id), nil)
	items := hist["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("history: %v", hist)
	}
	first := items[0].(map[string]any)
	if first["action"] != "restore" || first["reason"] != "Erreur" || first["adminEmail"] == nil {
		t.Fatalf("history entry: %v", first)
	}
}

func TestModeration_DeleteCommentAdjustsCount(t *testing.T) {
	f := newModerationFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "T", "body": "b"})
	topicID := int(topic["id"].(float64))
	_, comment := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenB, map[string]any{"body": "méchant"})
	commentID := int(comment["id"].(float64))
	f.report(t, f.userA, "comment", commentID, "inappropriate")

	count := func() int {
		var n int
		_ = f.pool.QueryRow(context.Background(), `SELECT comments_count FROM forum_topics WHERE id = $1`, topicID).Scan(&n)
		return n
	}
	if count() != 1 {
		t.Fatalf("count before: %d", count())
	}
	if status, out := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "delete", "targetType": "comment", "targetId": commentID, "reason": "Insulte"}); status != http.StatusOK {
		t.Fatalf("delete: %d %v", status, out)
	}
	if count() != 0 {
		t.Fatalf("count after delete: %d", count())
	}
	if got := reportStatuses(t, f.pool, "comment", commentID); got[0] != "actioned" {
		t.Fatalf("report: %v", got)
	}
	f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "restore", "targetType": "comment", "targetId": commentID, "reason": "Ok"})
	if count() != 1 {
		t.Fatalf("count after restore: %d", count())
	}

	status, thread := f.mod(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), nil)
	if status != http.StatusOK || len(thread["comments"].([]any)) != 1 {
		t.Fatalf("thread: %d %v", status, thread)
	}
}

func TestModeration_DismissReports(t *testing.T) {
	f := newModerationFixture(t)
	id := f.seedTopicReport(t, "other")
	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "dismiss_reports", "targetType": "topic", "targetId": id, "reason": "RAS"}); status != http.StatusOK {
		t.Fatalf("dismiss: %d", status)
	}
	if got := reportStatuses(t, f.pool, "topic", id); got[0] != "dismissed" {
		t.Fatalf("report: %v", got)
	}
	var topicStatus string
	_ = f.pool.QueryRow(context.Background(), `SELECT status FROM forum_topics WHERE id = $1`, id).Scan(&topicStatus)
	if topicStatus != "visible" {
		t.Fatalf("topic status: %s", topicStatus)
	}
	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "dismiss_reports", "targetType": "topic", "targetId": id, "reason": "RAS"}); status != http.StatusNotFound {
		t.Fatalf("second dismiss: %d", status)
	}
}

func TestModeration_SuspendBlocksPostingUntilUnsuspended(t *testing.T) {
	f := newModerationFixture(t)
	status, out := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "suspend", "targetType": "user", "targetId": f.userA, "reason": "Harcèlement", "days": 7})
	if status != http.StatusOK {
		t.Fatalf("suspend: %d %v", status, out)
	}
	var until time.Time
	_ = f.pool.QueryRow(context.Background(), `SELECT suspended_until FROM app_users WHERE id = $1`, f.userA).Scan(&until)
	if d := time.Until(until); d < 6*24*time.Hour || d > 7*24*time.Hour+time.Minute {
		t.Fatalf("suspended_until off: %v", until)
	}
	if status, _ := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "Nope", "body": "x"}); status != http.StatusForbidden {
		t.Fatalf("suspended post: %d", status)
	}

	status, user := f.mod(t, http.MethodGet, fmt.Sprintf("/users/%d", f.userA), nil)
	if status != http.StatusOK || len(user["sanctions"].([]any)) != 1 {
		t.Fatalf("user history: %d %v", status, user)
	}

	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "unsuspend", "targetType": "user", "targetId": f.userA, "reason": "Clémence"}); status != http.StatusOK {
		t.Fatalf("unsuspend: %d", status)
	}
	if status, _ := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "Back", "body": "x"}); status != http.StatusCreated {
		t.Fatalf("post after unsuspend: %d", status)
	}
}

func TestModeration_ActionValidation(t *testing.T) {
	f := newModerationFixture(t)
	cases := []map[string]any{
		{"action": "nuke", "targetType": "topic", "targetId": 1, "reason": "x"},
		{"action": "hide", "targetType": "user", "targetId": 1, "reason": "x"},
		{"action": "suspend", "targetType": "topic", "targetId": 1, "reason": "x", "days": 3},
		{"action": "suspend", "targetType": "user", "targetId": f.userA, "reason": "x"},
		{"action": "suspend", "targetType": "user", "targetId": f.userA, "reason": "x", "days": 9999},
		{"action": "hide", "targetType": "topic", "targetId": 1, "reason": "  "},
	}
	for _, c := range cases {
		if status, out := f.mod(t, http.MethodPost, "/actions", c); status != http.StatusBadRequest {
			t.Errorf("%v: %d %v", c, status, out)
		}
	}
	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": 2147483000, "reason": "x"}); status != http.StatusNotFound {
		t.Errorf("unknown target: %d", status)
	}
}

func TestModeration_FeedListsLatestContent(t *testing.T) {
	f := newModerationFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "Feed", "body": "x"})
	f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", int(topic["id"].(float64))), f.tokenB, map[string]any{"body": "re"})
	status, out := f.mod(t, http.MethodGet, "/feed?limit=2", nil)
	items, _ := out["items"].([]any)
	if status != http.StatusOK || len(items) != 2 {
		t.Fatalf("feed: %d %v", status, out)
	}
	if items[0].(map[string]any)["targetType"] != "comment" {
		t.Fatalf("latest first: %v", items[0])
	}
}
