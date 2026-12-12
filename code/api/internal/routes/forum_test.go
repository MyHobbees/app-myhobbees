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
	"github.com/myhobbees/api/internal/db"
	"github.com/myhobbees/api/internal/jwt"
)

const forumTestSecret = "test-secret-at-least-32-characters-long"

type forumFixture struct {
	pool   *pgxpool.Pool
	srv    *httptest.Server
	boxID  int
	userA  int
	userB  int
	tokenA string
	tokenB string
}

func forumTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", testDBPort())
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
	return pool
}

func newForumFixture(t *testing.T) *forumFixture {
	t.Helper()
	pool := forumTestPool(t)
	ctx := context.Background()
	t.Setenv("JWT_SECRET", forumTestSecret)
	suffix := time.Now().UnixNano()

	f := &forumFixture{pool: pool}
	mustScan := func(dst *int, sql string, args ...any) {
		t.Helper()
		if err := pool.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	mustScan(&f.boxID, `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id)
		VALUES ('peinture', 1, 'Aquarelle', $1, 2990, '', '') RETURNING id`, fmt.Sprintf("forum-test-%d", suffix))
	newUser := func(label string) int {
		var customerID, userID int
		mustScan(&customerID, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
			fmt.Sprintf("forum-%s-%d@test.invalid", label, suffix), fmt.Sprintf("cus_forum_%s_%d", label, suffix))
		mustScan(&userID, `
			INSERT INTO app_users (customer_id, email, display_name, username, status)
			VALUES ($1, $2, $3, $4, 'active') RETURNING id`,
			customerID, fmt.Sprintf("forum-%s-%d@test.invalid", label, suffix), "User "+label, fmt.Sprintf("forum_%s_%d", label, suffix))
		return userID
	}
	f.userA, f.userB = newUser("a"), newUser("b")

	var tutorialID int
	mustScan(&tutorialID, `
		INSERT INTO tutorials (box_plan_id, position, title, slug) VALUES ($1, 1, 'Tuto', $2) RETURNING id`,
		f.boxID, fmt.Sprintf("forum-tuto-%d", suffix))
	if _, err := pool.Exec(ctx, `INSERT INTO tutorial_progress (app_user_id, tutorial_id, completed_at) VALUES ($1, $2, NOW())`, f.userA, tutorialID); err != nil {
		t.Fatalf("fixture progress: %v", err)
	}

	sign := func(id int) string {
		token, err := jwt.Sign(forumTestSecret, strconv.Itoa(id), "x@test.invalid", false, jwt.AudienceApp, time.Hour)
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return token
	}
	f.tokenA, f.tokenB = sign(f.userA), sign(f.userB)

	r := chi.NewRouter()
	r.Use(auth.AppMiddleware)
	r.Mount("/forum", Forum())
	f.srv = httptest.NewServer(r)

	t.Cleanup(func() {
		f.srv.Close()
		for _, q := range []string{
			`DELETE FROM forum_reports WHERE reporter_id IN ($1, $2)`,
			`DELETE FROM forum_likes WHERE app_user_id IN ($1, $2)`,
			`DELETE FROM forum_comments WHERE author_id IN ($1, $2)`,
			`DELETE FROM forum_topics WHERE author_id IN ($1, $2)`,
			`DELETE FROM tutorial_progress WHERE app_user_id IN ($1, $2)`,
		} {
			_, _ = pool.Exec(ctx, q, f.userA, f.userB)
		}
		_, _ = pool.Exec(ctx, `DELETE FROM tutorials WHERE id = $1`, tutorialID)
		_, _ = pool.Exec(ctx, `DELETE FROM app_users WHERE id IN ($1, $2)`, f.userA, f.userB)
		_, _ = pool.Exec(ctx, `DELETE FROM customers WHERE email LIKE $1`, fmt.Sprintf("forum-%%-%d@test.invalid", suffix))
		_, _ = pool.Exec(ctx, `DELETE FROM box_plans WHERE id = $1`, f.boxID)
	})
	return f
}

func (f *forumFixture) call(t *testing.T, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	res := doJSON(t, method, f.srv.URL+"/forum"+path, token, body)
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestForum_AutomaticTagAndFilter(t *testing.T) {
	f := newForumFixture(t)

	status, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "Mon aquarelle", "body": "Regardez"})
	if status != http.StatusCreated {
		t.Fatalf("create: %d %v", status, topic)
	}
	tag, _ := topic["tag"].(map[string]any)
	if tag == nil || tag["name"] != "Aquarelle" {
		t.Fatalf("expected automatic Aquarelle tag, got %v", topic["tag"])
	}

	status, list := f.call(t, http.MethodGet, "/topics?tag="+strconv.Itoa(f.boxID), f.tokenB, nil)
	if status != http.StatusOK || len(list["items"].([]any)) != 1 {
		t.Fatalf("filter on tag: %d %v", status, list)
	}
	status, list = f.call(t, http.MethodGet, "/topics?tag="+strconv.Itoa(f.boxID+100000), f.tokenB, nil)
	if status != http.StatusOK || len(list["items"].([]any)) != 0 {
		t.Fatalf("filter on other tag: %d %v", status, list)
	}

	status, _ = f.call(t, http.MethodPost, "/topics", f.tokenB, map[string]any{"title": "x", "body": "y", "boxPlanId": f.boxID})
	if status != http.StatusBadRequest {
		t.Fatalf("tag on a box the user does not own: %d", status)
	}
}

func TestForum_LikeUnlikeNoDuplicate(t *testing.T) {
	f := newForumFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	id := int(topic["id"].(float64))
	like := map[string]any{"targetType": "topic", "targetId": id}

	for i := 0; i < 2; i++ {
		status, out := f.call(t, http.MethodPut, "/likes", f.tokenB, like)
		if status != http.StatusOK || out["likesCount"].(float64) != 1 {
			t.Fatalf("like #%d: %d %v", i, status, out)
		}
	}
	for i := 0; i < 2; i++ {
		status, out := f.call(t, http.MethodDelete, "/likes", f.tokenB, like)
		if status != http.StatusOK || out["likesCount"].(float64) != 0 {
			t.Fatalf("unlike #%d: %d %v", i, status, out)
		}
	}
	var rows int
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM forum_likes WHERE target_id = $1 AND target_type = 'topic'`, id).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("likes rows: %d %v", rows, err)
	}
}

func TestForum_CommentNesting(t *testing.T) {
	f := newForumFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	topicID := int(topic["id"].(float64))
	path := fmt.Sprintf("/topics/%d/comments", topicID)

	status, root := f.call(t, http.MethodPost, path, f.tokenB, map[string]any{"body": "racine"})
	if status != http.StatusCreated {
		t.Fatalf("root comment: %d %v", status, root)
	}
	rootID := int(root["id"].(float64))
	status, reply := f.call(t, http.MethodPost, path, f.tokenA, map[string]any{"body": "reponse", "parentId": rootID})
	if status != http.StatusCreated {
		t.Fatalf("reply: %d %v", status, reply)
	}
	status, _ = f.call(t, http.MethodPost, path, f.tokenB, map[string]any{"body": "trop profond", "parentId": int(reply["id"].(float64))})
	if status != http.StatusBadRequest {
		t.Fatalf("reply to a reply: expected 400, got %d", status)
	}

	status, detail := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenB, nil)
	comments := detail["comments"].([]any)
	if status != http.StatusOK || len(comments) != 1 || len(comments[0].(map[string]any)["replies"].([]any)) != 1 {
		t.Fatalf("tree: %d %v", status, detail)
	}
	if detail["topic"].(map[string]any)["commentsCount"].(float64) != 2 {
		t.Fatalf("commentsCount: %v", detail["topic"])
	}
}

func TestForum_HiddenContentOnlyForAuthor(t *testing.T) {
	f := newForumFixture(t)
	ctx := context.Background()
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	topicID := int(topic["id"].(float64))
	_, comment := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenA, map[string]any{"body": "c"})
	commentID := int(comment["id"].(float64))

	if _, err := f.pool.Exec(ctx, `UPDATE forum_comments SET status = 'hidden' WHERE id = $1`, commentID); err != nil {
		t.Fatal(err)
	}
	_, detail := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenB, nil)
	if len(detail["comments"].([]any)) != 0 {
		t.Fatalf("hidden comment visible to others: %v", detail["comments"])
	}
	_, detail = f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenA, nil)
	if len(detail["comments"].([]any)) != 1 {
		t.Fatalf("hidden comment must stay visible to its author: %v", detail["comments"])
	}

	if _, err := f.pool.Exec(ctx, `UPDATE forum_topics SET status = 'hidden' WHERE id = $1`, topicID); err != nil {
		t.Fatal(err)
	}
	status, _ := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenB, nil)
	if status != http.StatusNotFound {
		t.Fatalf("hidden topic detail for others: %d", status)
	}
	_, list := f.call(t, http.MethodGet, "/topics", f.tokenB, nil)
	if len(list["items"].([]any)) != 0 {
		t.Fatalf("hidden topic listed for others: %v", list)
	}
	_, list = f.call(t, http.MethodGet, "/topics?mine=true", f.tokenA, nil)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("hidden topic must stay listed for its author: %v", list)
	}
}

func TestForum_SuspendedCannotWrite(t *testing.T) {
	f := newForumFixture(t)
	until := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	if _, err := f.pool.Exec(context.Background(), `UPDATE app_users SET suspended_until = $2 WHERE id = $1`, f.userB, until); err != nil {
		t.Fatal(err)
	}

	status, out := f.call(t, http.MethodPost, "/topics", f.tokenB, map[string]any{"title": "t", "body": "b"})
	if status != http.StatusForbidden || out["suspendedUntil"] == nil {
		t.Fatalf("suspended post: %d %v", status, out)
	}
	if got, _ := time.Parse(time.RFC3339, out["suspendedUntil"].(string)); !got.Equal(until) {
		t.Fatalf("suspendedUntil %v, want %v", got, until)
	}
	if status, _ := f.call(t, http.MethodGet, "/topics", f.tokenB, nil); status != http.StatusOK {
		t.Fatalf("suspended read: %d", status)
	}
}

func TestForum_DeleteOwnTopic(t *testing.T) {
	f := newForumFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	path := fmt.Sprintf("/topics/%d", int(topic["id"].(float64)))

	if status, _ := f.call(t, http.MethodDelete, path, f.tokenB, nil); status != http.StatusNotFound {
		t.Fatalf("delete by non-author: %d", status)
	}
	if status, _ := f.call(t, http.MethodDelete, path, f.tokenA, nil); status != http.StatusNoContent {
		t.Fatalf("delete by author: %d", status)
	}
	if status, _ := f.call(t, http.MethodGet, path, f.tokenB, nil); status != http.StatusNotFound {
		t.Fatalf("deleted topic for others: %d", status)
	}
}

func TestForum_ListPagination(t *testing.T) {
	f := newForumFixture(t)
	ctx := context.Background()
	for i := 0; i < forumPageSize+3; i++ {
		if _, err := f.pool.Exec(ctx, `INSERT INTO forum_topics (author_id, title, body, created_at) VALUES ($1, $2, 'b', NOW() - make_interval(secs => $3))`,
			f.userA, fmt.Sprintf("t%d", i), i); err != nil {
			t.Fatal(err)
		}
	}
	_, page1 := f.call(t, http.MethodGet, "/topics?mine=true", f.tokenA, nil)
	cursor, _ := page1["nextCursor"].(string)
	if len(page1["items"].([]any)) != forumPageSize || cursor == "" {
		t.Fatalf("page 1: %d items, cursor %q", len(page1["items"].([]any)), cursor)
	}
	_, page2 := f.call(t, http.MethodGet, "/topics?mine=true&cursor="+cursor, f.tokenA, nil)
	if len(page2["items"].([]any)) != 3 || page2["nextCursor"] != nil {
		t.Fatalf("page 2: %v", page2)
	}
	if status, _ := f.call(t, http.MethodGet, "/topics?cursor=garbage", f.tokenA, nil); status != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d", status)
	}
	_, popular := f.call(t, http.MethodGet, "/topics?mine=true&sort=popular", f.tokenA, nil)
	pcursor, _ := popular["nextCursor"].(string)
	_, popular2 := f.call(t, http.MethodGet, "/topics?mine=true&sort=popular&cursor="+pcursor, f.tokenA, nil)
	if len(popular2["items"].([]any)) != 3 {
		t.Fatalf("popular page 2: %v", popular2)
	}
}

func TestForum_DeletedParentKeepsReplies(t *testing.T) {
	f := newForumFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	topicID := int(topic["id"].(float64))
	path := fmt.Sprintf("/topics/%d/comments", topicID)
	_, root := f.call(t, http.MethodPost, path, f.tokenA, map[string]any{"body": "racine"})
	rootID := int(root["id"].(float64))
	f.call(t, http.MethodPost, path, f.tokenB, map[string]any{"body": "reponse", "parentId": rootID})

	if status, _ := f.call(t, http.MethodDelete, fmt.Sprintf("/comments/%d", rootID), f.tokenA, nil); status != http.StatusNoContent {
		t.Fatalf("delete comment: %d", status)
	}
	_, detail := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenB, nil)
	comments := detail["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("placeholder missing: %v", comments)
	}
	parent := comments[0].(map[string]any)
	if parent["body"] != "" || len(parent["replies"].([]any)) != 1 {
		t.Fatalf("placeholder content: %v", parent)
	}

	status, _ := f.call(t, http.MethodPut, "/likes", f.tokenB, map[string]any{"targetType": "comment", "targetId": rootID})
	if status != http.StatusNotFound {
		t.Fatalf("like on deleted comment: %d", status)
	}
}

func TestForum_ReportRules(t *testing.T) {
	f := newForumFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	topicID := int(topic["id"].(float64))
	_, comment := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenA, map[string]any{"body": "c"})
	commentID := int(comment["id"].(float64))

	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenA, map[string]any{"targetType": "topic", "targetId": topicID, "reason": "spam"}); status != http.StatusForbidden {
		t.Fatalf("own content: %d", status)
	}
	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenB, map[string]any{"targetType": "comment", "targetId": commentID, "reason": "harassment", "details": "x"}); status != http.StatusCreated {
		t.Fatalf("report comment: %d", status)
	}
	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenB, map[string]any{"targetType": "comment", "targetId": commentID, "reason": "spam"}); status != http.StatusConflict {
		t.Fatalf("duplicate: %d", status)
	}
	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenB, map[string]any{"targetType": "topic", "targetId": topicID, "reason": "bad"}); status != http.StatusBadRequest {
		t.Fatalf("bad reason: %d", status)
	}
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM forum_reports WHERE target_type = 'comment' AND target_id = $1 AND status = 'open'`, commentID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("queue: %d %v", n, err)
	}
}

func TestForum_ThreeReportsHideTopic(t *testing.T) {
	f := newForumFixture(t)
	ctx := context.Background()
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	topicID := int(topic["id"].(float64))

	suffix := time.Now().UnixNano()
	tokens := []string{f.tokenB}
	for i := 0; i < 2; i++ {
		var customerID, userID int
		email := fmt.Sprintf("forum-r%d-%d@test.invalid", i, suffix)
		if err := f.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`, email, fmt.Sprintf("cus_forum_r%d_%d", i, suffix)).Scan(&customerID); err != nil {
			t.Fatal(err)
		}
		if err := f.pool.QueryRow(ctx, `INSERT INTO app_users (customer_id, email, display_name, username, status) VALUES ($1, $2, 'R', $3, 'active') RETURNING id`,
			customerID, email, fmt.Sprintf("forum_r%d_%d", i, suffix)).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM forum_reports WHERE reporter_id = $1`, userID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, userID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
		})
		token, err := jwt.Sign(forumTestSecret, strconv.Itoa(userID), "x@test.invalid", false, jwt.AudienceApp, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, token)
	}

	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `DELETE FROM moderation_actions WHERE target_type = 'topic' AND target_id = $1`, topicID)
	})
	for i, token := range tokens {
		if status, _ := f.call(t, http.MethodPost, "/reports", token, map[string]any{"targetType": "topic", "targetId": topicID, "reason": "spam"}); status != http.StatusCreated {
			t.Fatalf("report %d: %d", i, status)
		}
		want := http.StatusOK
		if i == len(tokens)-1 {
			want = http.StatusNotFound
		}
		if status, _ := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenB, nil); status != want {
			t.Fatalf("after report %d: others see %d, want %d", i, status, want)
		}
	}
	if status, _ := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenA, nil); status != http.StatusOK {
		t.Fatalf("author must still see hidden topic: %d", status)
	}

	if _, err := f.pool.Exec(ctx, `UPDATE forum_topics SET status = 'visible' WHERE id = $1`, topicID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE forum_reports SET created_at = NOW() - INTERVAL '1 hour' WHERE target_type = 'topic' AND target_id = $1`, topicID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO moderation_actions (admin_id, action, target_type, target_id) VALUES (NULL, 'restore', 'topic', $1)`, topicID); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenA, map[string]any{"targetType": "topic", "targetId": topicID, "reason": "spam"}); status != http.StatusForbidden {
		t.Fatalf("own content: %d", status)
	}
	var other int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM forum_reports WHERE target_type = 'topic' AND target_id = $1`, topicID).Scan(&other); err != nil || other != 3 {
		t.Fatalf("reports kept: %d %v", other, err)
	}
	if _, err := f.pool.Exec(ctx, `DELETE FROM forum_reports WHERE target_type = 'topic' AND target_id = $1 AND reporter_id = $2`, topicID, f.userB); err != nil {
		t.Fatal(err)
	}
	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenB, map[string]any{"targetType": "topic", "targetId": topicID, "reason": "spam"}); status != http.StatusCreated {
		t.Fatalf("new report after restore: %d", status)
	}
	if status, _ := f.call(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), f.tokenB, nil); status != http.StatusOK {
		t.Fatalf("one report after a restore must not re-hide: %d", status)
	}
}

func TestForum_ThreeReportsHideCommentAndCount(t *testing.T) {
	f := newForumFixture(t)
	ctx := context.Background()
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "t", "body": "b"})
	topicID := int(topic["id"].(float64))
	_, comment := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenA, map[string]any{"body": "c"})
	commentID := int(comment["id"].(float64))

	suffix := time.Now().UnixNano()
	var reporters []int
	for i := 0; i < 3; i++ {
		var customerID, userID int
		email := fmt.Sprintf("forum-c%d-%d@test.invalid", i, suffix)
		if err := f.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`, email, fmt.Sprintf("cus_forum_c%d_%d", i, suffix)).Scan(&customerID); err != nil {
			t.Fatal(err)
		}
		if err := f.pool.QueryRow(ctx, `INSERT INTO app_users (customer_id, email, display_name, username, status) VALUES ($1, $2, 'R', $3, 'active') RETURNING id`,
			customerID, email, fmt.Sprintf("forum_c%d_%d", i, suffix)).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM forum_reports WHERE reporter_id = $1`, userID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, userID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
		})
		reporters = append(reporters, userID)
	}
	t.Cleanup(func() {
		_, _ = f.pool.Exec(ctx, `DELETE FROM moderation_actions WHERE target_type = 'comment' AND target_id = $1`, commentID)
	})
	for _, userID := range reporters {
		token, err := jwt.Sign(forumTestSecret, strconv.Itoa(userID), "x@test.invalid", false, jwt.AudienceApp, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		if status, _ := f.call(t, http.MethodPost, "/reports", token, map[string]any{"targetType": "comment", "targetId": commentID, "reason": "spam"}); status != http.StatusCreated {
			t.Fatalf("report: %d", status)
		}
	}

	var status string
	var count int
	if err := f.pool.QueryRow(ctx, `SELECT c.status, t.comments_count FROM forum_comments c JOIN forum_topics t ON t.id = c.topic_id WHERE c.id = $1`, commentID).Scan(&status, &count); err != nil {
		t.Fatal(err)
	}
	if status != "hidden" || count != 0 {
		t.Fatalf("status=%s comments_count=%d, want hidden/0", status, count)
	}
	var logged int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*) FROM moderation_actions WHERE action = 'hide' AND target_type = 'comment' AND target_id = $1 AND admin_id IS NULL`, commentID).Scan(&logged); err != nil || logged != 1 {
		t.Fatalf("auto hide must be logged for restore: %d %v", logged, err)
	}
	if status, _ := f.call(t, http.MethodPost, "/reports", f.tokenB, map[string]any{"targetType": "comment", "targetId": commentID, "reason": "spam"}); status != http.StatusNotFound {
		t.Fatalf("report on hidden: %d", status)
	}
}
