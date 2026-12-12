package gamification

import (
	"testing"
	"time"
)

func parisTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02 15:04", s, paris)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func days(t *testing.T, ss ...string) []time.Time {
	t.Helper()
	out := make([]time.Time, len(ss))
	for i, s := range ss {
		tm, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = tm
	}
	return out
}

func TestLevelFor(t *testing.T) {
	cases := []struct {
		points int
		want   LevelInfo
	}{
		{0, LevelInfo{1, 0, 500, 500}},
		{499, LevelInfo{1, 499, 500, 1}},
		{500, LevelInfo{2, 0, 1000, 500}},
		{1250, LevelInfo{3, 250, 1500, 250}},
		{-5, LevelInfo{1, 0, 500, 500}},
	}
	for _, c := range cases {
		if got := LevelFor(c.points); got != c.want {
			t.Errorf("LevelFor(%d) = %+v, want %+v", c.points, got, c.want)
		}
	}
}

func TestDayOfAroundParisMidnight(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2026-06-10 23:59", "2026-06-10"},
		{"2026-06-11 00:01", "2026-06-11"},
		{"2026-01-10 23:59", "2026-01-10"},
		{"2026-01-11 00:01", "2026-01-11"},
	}
	for _, c := range cases {
		if got := DayOf(parisTime(t, c.in)).Format("2006-01-02"); got != c.want {
			t.Errorf("DayOf(%s) = %s, want %s", c.in, got, c.want)
		}
	}
	utcLate := time.Date(2026, 6, 10, 22, 30, 0, 0, time.UTC)
	if got := DayOf(utcLate).Format("2006-01-02"); got != "2026-06-11" {
		t.Errorf("22:30 UTC in summer is already the 11th in Paris, got %s", got)
	}
}

func TestStreak(t *testing.T) {
	today := parisTime(t, "2026-06-10 00:05")
	cases := []struct {
		name string
		days []time.Time
		want int
	}{
		{"none", nil, 0},
		{"today only", days(t, "2026-06-10"), 1},
		{"three in a row", days(t, "2026-06-08", "2026-06-09", "2026-06-10"), 3},
		{"alive until end of today", days(t, "2026-06-08", "2026-06-09"), 2},
		{"full day missed", days(t, "2026-06-07", "2026-06-08"), 0},
		{"gap breaks the run", days(t, "2026-06-05", "2026-06-06", "2026-06-09", "2026-06-10"), 2},
	}
	for _, c := range cases {
		if got := Streak(c.days, today); got != c.want {
			t.Errorf("%s: Streak = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestStreakAroundMidnight(t *testing.T) {
	d := days(t, "2026-06-09")
	if got := Streak(d, parisTime(t, "2026-06-10 23:59")); got != 1 {
		t.Errorf("late on the 10th, yesterday still counts: got %d", got)
	}
	if got := Streak(d, parisTime(t, "2026-06-11 00:01")); got != 0 {
		t.Errorf("just after midnight on the 11th, the 10th was missed: got %d", got)
	}
}

func TestWeek(t *testing.T) {
	w := Week(days(t, "2026-06-04", "2026-06-10"), parisTime(t, "2026-06-10 12:00"))
	if len(w) != 7 || w[0].Date != "2026-06-04" || w[6].Date != "2026-06-10" {
		t.Fatalf("unexpected window: %+v", w)
	}
	if !w[0].Active || !w[6].Active || w[3].Active {
		t.Errorf("unexpected activity flags: %+v", w)
	}
}

func TestEarned(t *testing.T) {
	cases := []struct {
		name     string
		stats    Stats
		unlocked map[string]bool
		want     []string
	}{
		{"nothing", Stats{}, nil, nil},
		{"first tutorial", Stats{CompletedTutorials: 1}, nil, []string{"premiere-creation"}},
		{"three tutorials", Stats{CompletedTutorials: 3}, nil, []string{"premiere-creation", "trois-tutos"}},
		{"already unlocked is skipped", Stats{CompletedTutorials: 3}, map[string]bool{"premiere-creation": true}, []string{"trois-tutos"}},
		{"forum", Stats{ForumPosts: 1}, nil, []string{"membre-actif"}},
		{"streak 6", Stats{Streak: 6}, nil, nil},
		{"streak 7", Stats{Streak: 7}, nil, []string{"serie-7"}},
		{"themes", Stats{DistinctThemes: 3}, nil, []string{"exploratrice"}},
		{"rating", Stats{FiveStarRatings: 1}, nil, []string{"perfectionniste"}},
	}
	for _, c := range cases {
		var got []string
		for _, b := range Earned(c.stats, c.unlocked) {
			got = append(got, b.ID)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %v, want %v", c.name, got, c.want)
			}
		}
	}
}

func TestCatalogAndByID(t *testing.T) {
	if len(Catalog()) != 6 {
		t.Fatalf("expected 6 badges, got %d", len(Catalog()))
	}
	if _, ok := ByID("serie-7"); !ok {
		t.Error("serie-7 missing")
	}
	if _, ok := ByID("nope"); ok {
		t.Error("unexpected badge")
	}
}
