package routes

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func (f *moderationFixture) actionCount(t *testing.T, targetType string, id int) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM moderation_actions WHERE target_type = $1 AND target_id = $2`, targetType, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestModeration_RestoreRefusedForAuthorDeletedContent(t *testing.T) {
	f := newModerationFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "T", "body": "b"})
	topicID := int(topic["id"].(float64))
	_, comment := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenB, map[string]any{"body": "oups"})
	commentID := int(comment["id"].(float64))

	if status, _ := f.call(t, http.MethodDelete, fmt.Sprintf("/comments/%d", commentID), f.tokenB, nil); status != http.StatusNoContent {
		t.Fatalf("author delete: %d", status)
	}
	restore := map[string]any{"action": "restore", "targetType": "comment", "targetId": commentID, "reason": "Retour"}
	if status, out := f.mod(t, http.MethodPost, "/actions", restore); status != http.StatusConflict {
		t.Fatalf("restore of author delete: %d %v", status, out)
	}
	if n := f.actionCount(t, "comment", commentID); n != 0 {
		t.Fatalf("rejected restore wrote %d rows", n)
	}

	_, comment2 := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenB, map[string]any{"body": "méchant"})
	id2 := int(comment2["id"].(float64))
	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "comment", "targetId": id2, "reason": "x"}); status != http.StatusOK {
		t.Fatalf("hide: %d", status)
	}
	restore["targetId"] = id2
	if status, out := f.mod(t, http.MethodPost, "/actions", restore); status != http.StatusOK {
		t.Fatalf("restore after hide: %d %v", status, out)
	}
	if status, _ := f.mod(t, http.MethodPost, "/actions", restore); status != http.StatusConflict {
		t.Fatalf("second restore: %d", status)
	}
}

func TestModeration_RestorableFlagInThread(t *testing.T) {
	f := newModerationFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "T", "body": "b"})
	topicID := int(topic["id"].(float64))
	f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": topicID, "reason": "x"})
	_, thread := f.mod(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), nil)
	if thread["topic"].(map[string]any)["restorable"] != true {
		t.Fatalf("hidden topic not restorable: %v", thread["topic"])
	}
	f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "restore", "targetType": "topic", "targetId": topicID, "reason": "x"})
	_, thread = f.mod(t, http.MethodGet, fmt.Sprintf("/topics/%d", topicID), nil)
	if thread["topic"].(map[string]any)["restorable"] != false {
		t.Fatalf("visible topic restorable: %v", thread["topic"])
	}
}

func TestModeration_UnsuspendRequiresActiveSuspension(t *testing.T) {
	f := newModerationFixture(t)
	unsuspend := map[string]any{"action": "unsuspend", "targetType": "user", "targetId": f.userA, "reason": "x"}
	if status, _ := f.mod(t, http.MethodPost, "/actions", unsuspend); status != http.StatusConflict {
		t.Fatalf("unsuspend of free member: %d", status)
	}
	if n := f.actionCount(t, "user", f.userA); n != 0 {
		t.Fatalf("rejected unsuspend wrote %d rows", n)
	}
	unsuspend["targetId"] = 2147483000
	if status, _ := f.mod(t, http.MethodPost, "/actions", unsuspend); status != http.StatusNotFound {
		t.Fatalf("unsuspend unknown member: %d", status)
	}
}

func TestModeration_SuspendOverwritesExistingSuspension(t *testing.T) {
	f := newModerationFixture(t)
	suspend := func(days int) {
		if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "suspend", "targetType": "user", "targetId": f.userA, "reason": "x", "days": days}); status != http.StatusOK {
			t.Fatalf("suspend %d: %d", days, status)
		}
	}
	suspend(30)
	suspend(2)
	var days float64
	_ = f.pool.QueryRow(context.Background(), `SELECT EXTRACT(EPOCH FROM (suspended_until - NOW())) / 86400 FROM app_users WHERE id = $1`, f.userA).Scan(&days)
	if days > 2.01 {
		t.Fatalf("suspension not overwritten: %.2f days left", days)
	}
}

func TestModeration_HideTopicActionsReportsOnItsComments(t *testing.T) {
	f := newModerationFixture(t)
	topicID := f.seedTopicReport(t, "spam")
	_, comment := f.call(t, http.MethodPost, fmt.Sprintf("/topics/%d/comments", topicID), f.tokenB, map[string]any{"body": "c"})
	commentID := int(comment["id"].(float64))
	f.report(t, f.userA, "comment", commentID, "other")

	if status, _ := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": topicID, "reason": "x"}); status != http.StatusOK {
		t.Fatalf("hide: %d", status)
	}
	if got := reportStatuses(t, f.pool, "comment", commentID); len(got) != 1 || got[0] != "actioned" {
		t.Fatalf("comment report after topic hide: %v", got)
	}
}

func TestModeration_OpenCountMatchesQueue(t *testing.T) {
	f := newModerationFixture(t)
	f.seedTopicReport(t, "spam")
	f.report(t, f.userA, "topic", 2147483000, "spam")
	t.Cleanup(func() {
		_, _ = f.pool.Exec(context.Background(), `DELETE FROM forum_reports WHERE target_id = 2147483000`)
	})

	_, out := f.mod(t, http.MethodGet, "/reports?status=open", nil)
	if int(out["openCount"].(float64)) != len(out["items"].([]any)) {
		t.Fatalf("openCount %v != %d items", out["openCount"], len(out["items"].([]any)))
	}
}

func TestModeration_HideDeletedContentMessage(t *testing.T) {
	f := newModerationFixture(t)
	_, topic := f.call(t, http.MethodPost, "/topics", f.tokenA, map[string]any{"title": "T", "body": "b"})
	id := int(topic["id"].(float64))
	f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "delete", "targetType": "topic", "targetId": id, "reason": "x"})
	status, out := f.mod(t, http.MethodPost, "/actions", map[string]any{"action": "hide", "targetType": "topic", "targetId": id, "reason": "x"})
	if status != http.StatusConflict || out["error"] != "Seul un contenu visible peut être masqué" {
		t.Fatalf("hide deleted: %d %v", status, out)
	}
}
