package routes

import (
	"strings"
	"testing"
	"time"
)

func intPtr(v int) *int { return &v }

func TestResolveTopicTag(t *testing.T) {
	cases := []struct {
		name               string
		completed, shipped *int
		want               *int
	}{
		{"completed wins over shipped", intPtr(1), intPtr(2), intPtr(1)},
		{"shipped when nothing completed", nil, intPtr(2), intPtr(2)},
		{"none", nil, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := resolveTopicTag(c.completed, c.shipped)
			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestSuspensionActive(t *testing.T) {
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	if suspensionActive(nil, now) {
		t.Fatal("nil must not be suspended")
	}
	if suspensionActive(&past, now) {
		t.Fatal("past end date must not be suspended")
	}
	if !suspensionActive(&future, now) {
		t.Fatal("future end date must be suspended")
	}
}

func TestCheckReplyParent(t *testing.T) {
	top := &commentRef{TopicID: 1, Status: "visible"}
	reply := &commentRef{TopicID: 1, ParentID: intPtr(5), Status: "visible"}
	hidden := &commentRef{TopicID: 1, Status: "hidden"}
	other := &commentRef{TopicID: 2, Status: "visible"}

	if err := checkReplyParent(top, 1); err != nil {
		t.Fatalf("top-level parent: %v", err)
	}
	if err := checkReplyParent(reply, 1); err != errReplyTooDeep {
		t.Fatalf("reply parent: got %v, want too deep", err)
	}
	for name, parent := range map[string]*commentRef{"missing": nil, "hidden": hidden, "other topic": other} {
		if err := checkReplyParent(parent, 1); err != errReplyParentMissing {
			t.Fatalf("%s: got %v, want missing", name, err)
		}
	}
}

func TestRateLimitReached(t *testing.T) {
	if rateLimitReached(9, 10) || !rateLimitReached(10, 10) {
		t.Fatal("limit boundary")
	}
}

func TestValidateTopicInput(t *testing.T) {
	good := []string{"forum/7/a.jpg"}
	cases := []struct {
		name        string
		title, body string
		keys        []string
		ok          bool
	}{
		{"valid", "Titre", "Texte", good, true},
		{"blank title", " ", "Texte", nil, false},
		{"blank body", "Titre", "", nil, false},
		{"title too long", strings.Repeat("a", 121), "Texte", nil, false},
		{"five images", "Titre", "Texte", []string{"forum/7/1", "forum/7/2", "forum/7/3", "forum/7/4", "forum/7/5"}, false},
		{"foreign key", "Titre", "Texte", []string{"forum/8/a.jpg"}, false},
		{"traversal", "Titre", "Texte", []string{"forum/7/../8/a.jpg"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := validateTopicInput(c.title, c.body, c.keys, 7) == ""; got != c.ok {
				t.Fatalf("ok=%v, want %v", got, c.ok)
			}
		})
	}
}

func TestValidateUploadInput(t *testing.T) {
	if ext, msg := validateUploadInput("image/webp", 1024); ext != "webp" || msg != "" {
		t.Fatalf("webp: %q %q", ext, msg)
	}
	if _, msg := validateUploadInput("image/gif", 1024); msg == "" {
		t.Fatal("gif must be refused")
	}
	if _, msg := validateUploadInput("image/png", forumMaxUploadBytes+1); msg == "" {
		t.Fatal("oversize must be refused")
	}
	if _, msg := validateUploadInput("image/png", 0); msg == "" {
		t.Fatal("empty must be refused")
	}
}

func TestCursorRoundTrip(t *testing.T) {
	in := forumCursor{Likes: 3, CreatedAt: time.Now().UTC().Truncate(time.Microsecond), ID: 42}
	out, err := decodeCursor(encodeCursor(in))
	if err != nil || out == nil || out.ID != 42 || out.Likes != 3 || !out.CreatedAt.Equal(in.CreatedAt) {
		t.Fatalf("round trip: %+v %v", out, err)
	}
	if c, err := decodeCursor(""); c != nil || err != nil {
		t.Fatal("empty cursor must be nil")
	}
	if _, err := decodeCursor("!!"); err == nil {
		t.Fatal("garbage cursor must error")
	}
}

func TestBuildCommentTree(t *testing.T) {
	flat := []*forumCommentNode{
		{ID: 1},
		{ID: 2, ParentID: intPtr(1)},
		{ID: 3, ParentID: intPtr(99)},
		{ID: 4},
	}
	roots := buildCommentTree(flat)
	if len(roots) != 2 || len(roots[0].Replies) != 1 || roots[0].Replies[0].ID != 2 {
		t.Fatalf("unexpected tree: %+v", roots)
	}
}

func TestReportReachesThreshold(t *testing.T) {
	if reportReachesThreshold(2) || !reportReachesThreshold(3) {
		t.Fatal("threshold must be 3")
	}
}

func TestValidateReportInput(t *testing.T) {
	cases := []struct {
		name, targetType string
		id               int
		reason, details  string
		ok               bool
	}{
		{"topic", "topic", 1, "spam", "", true},
		{"comment with details", "comment", 2, "other", "précision", true},
		{"bad type", "user", 1, "spam", "", false},
		{"bad id", "topic", 0, "spam", "", false},
		{"bad reason", "topic", 1, "nope", "", false},
		{"details too long", "topic", 1, "spam", strings.Repeat("a", forumMaxReportDetails+1), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := validateReportInput(c.targetType, c.id, c.reason, c.details) == ""; got != c.ok {
				t.Fatalf("ok=%v, want %v", got, c.ok)
			}
		})
	}
}
