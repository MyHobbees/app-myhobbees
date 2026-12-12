package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func newAdminRatingsServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	return httptest.NewServer(h)
}

func getJSON(t *testing.T, url string, out any) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", url, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		t.Fatal(err)
	}
}

func TestBoxRatingBodyValidate(t *testing.T) {
	blank := "   "
	long := strings.Repeat("é", maxRatingCommentChars+1)
	ok := strings.Repeat("é", maxRatingCommentChars)
	cases := []struct {
		name    string
		body    boxRatingBody
		wantErr bool
		nilCmt  bool
	}{
		{"zero stars", boxRatingBody{Stars: 0}, true, false},
		{"six stars", boxRatingBody{Stars: 6}, true, false},
		{"no comment", boxRatingBody{Stars: 4}, false, true},
		{"blank comment becomes null", boxRatingBody{Stars: 4, Comment: &blank}, false, true},
		{"too long", boxRatingBody{Stars: 4, Comment: &long}, true, false},
		{"max length", boxRatingBody{Stars: 5, Comment: &ok}, false, false},
	}
	for _, c := range cases {
		msg := c.body.validate()
		if (msg != "") != c.wantErr {
			t.Errorf("%s: validate() = %q", c.name, msg)
		}
		if !c.wantErr && (c.body.Comment == nil) != c.nilCmt {
			t.Errorf("%s: comment nil = %v", c.name, c.body.Comment == nil)
		}
	}
}

func (f *progressFixture) putRating(t *testing.T, box int, body any, out any) int {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPut, fmt.Sprintf("%s/box-plans/%d/rating", f.srv.URL, box), bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		_ = json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func TestPutMyBoxRating(t *testing.T) {
	f := newProgressFixture(t)
	ctx := context.Background()
	t1, t3 := f.tutorials[0], f.tutorials[2]
	var boxA, boxB int
	if err := f.pool.QueryRow(ctx, `SELECT box_plan_id FROM tutorials WHERE id = $1`, t1).Scan(&boxA); err != nil {
		t.Fatal(err)
	}
	if err := f.pool.QueryRow(ctx, `SELECT box_plan_id FROM tutorials WHERE id = $1`, t3).Scan(&boxB); err != nil {
		t.Fatal(err)
	}

	if code := f.putRating(t, boxA, map[string]any{"stars": 4}, nil); code != http.StatusForbidden {
		t.Fatalf("no tutorial completed: want 403, got %d", code)
	}

	f.complete(t, t1, f.steps[t1][0])
	if code := f.putRating(t, boxA, map[string]any{"stars": 4}, nil); code != http.StatusForbidden {
		t.Fatalf("tutorial only started: want 403, got %d", code)
	}
	f.complete(t, t1, f.steps[t1][1])

	if code := f.putRating(t, boxA, map[string]any{"stars": 9}, nil); code != http.StatusBadRequest {
		t.Fatalf("invalid stars: want 400, got %d", code)
	}
	if code := f.putRating(t, 999999999, map[string]any{"stars": 4}, nil); code != http.StatusNotFound {
		t.Fatalf("unknown box: want 404, got %d", code)
	}
	if code := f.putRating(t, boxB, map[string]any{"stars": 4}, nil); code != http.StatusForbidden {
		t.Fatalf("other box not completed: want 403, got %d", code)
	}

	var out boxRatingResponse
	if code := f.putRating(t, boxA, map[string]any{"stars": 4, "comment": " Top "}, &out); code != http.StatusOK {
		t.Fatalf("rate: want 200, got %d", code)
	}
	if out.Stars != 4 || out.Comment == nil || *out.Comment != "Top" || len(out.NewBadges) != 0 {
		t.Fatalf("unexpected response: %+v", out)
	}

	var cat catalogueResponse
	if code := f.do(t, http.MethodGet, "/catalogue", &cat); code != http.StatusOK {
		t.Fatalf("catalogue: %d", code)
	}
	var mine *myBoxRating
	for _, b := range cat.BoxPlans {
		if b.ID == boxA {
			mine = b.MyRating
		}
	}
	if mine == nil || mine.Stars != 4 {
		t.Fatalf("catalogue myRating: %+v", mine)
	}

	out = boxRatingResponse{}
	if code := f.putRating(t, boxA, map[string]any{"stars": 5}, &out); code != http.StatusOK {
		t.Fatalf("re-rate: want 200, got %d", code)
	}
	if len(out.NewBadges) != 1 || out.NewBadges[0].ID != "perfectionniste" {
		t.Fatalf("expected perfectionniste, got %+v", out.NewBadges)
	}

	var rows int
	var stars int
	if err := f.pool.QueryRow(ctx, `SELECT COUNT(*), MAX(stars) FROM box_ratings WHERE app_user_id = $1 AND box_plan_id = $2`, f.userID, boxA).Scan(&rows, &stars); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || stars != 5 {
		t.Fatalf("second rating must replace the first: rows=%d stars=%d", rows, stars)
	}

	var progress progressResponse
	f.do(t, http.MethodGet, "/me/progress", &progress)
	for _, b := range progress.Badges {
		if b.ID == "perfectionniste" && !b.Unlocked {
			t.Fatalf("perfectionniste must be unlocked: %+v", b)
		}
	}

	r := chi.NewRouter()
	r.Mount("/box-plans", BoxPlans())
	adminSrv := newAdminRatingsServer(t, r)
	defer adminSrv.Close()
	var summary boxRatingsSummary
	getJSON(t, fmt.Sprintf("%s/box-plans/%d/ratings", adminSrv.URL, boxA), &summary)
	if summary.Count != 1 || summary.Average == nil || *summary.Average != 5 || summary.Distribution["5"] != 1 || len(summary.Comments) != 0 {
		t.Fatalf("admin summary: %+v", summary)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE box_ratings SET comment = 'Super' WHERE app_user_id = $1`, f.userID); err != nil {
		t.Fatal(err)
	}
	getJSON(t, fmt.Sprintf("%s/box-plans/%d/ratings", adminSrv.URL, boxA), &summary)
	if len(summary.Comments) != 1 || summary.Comments[0].Comment != "Super" {
		t.Fatalf("admin comments: %+v", summary)
	}
}
