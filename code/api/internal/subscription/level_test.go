package subscription

import (
	"testing"
	"time"
)

func intp(i int) *int { return &i }

func TestRenewalBoxLevel(t *testing.T) {
	box, advance := RenewalBoxLevel(2, intp(1))
	if box != 1 || advance {
		t.Fatalf("with override: got %d %v", box, advance)
	}
	box, advance = RenewalBoxLevel(2, nil)
	if box != 2 || !advance {
		t.Fatalf("without override: got %d %v", box, advance)
	}
}

func TestOverrideThenChainResumes(t *testing.T) {
	level := 2
	box, advance := RenewalBoxLevel(level, intp(1))
	if box != 1 || advance {
		t.Fatalf("overridden cycle should ship level 1 and hold the chain")
	}
	box, _ = RenewalBoxLevel(level, nil)
	if box != 2 {
		t.Fatalf("following cycle should ship level 2, got %d", box)
	}
}

func TestValidateChange(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	theme := "crochet"
	cases := []struct {
		name   string
		theme  *string
		level  *int
		end    time.Time
		expect error
	}{
		{"ok", &theme, intp(1), now.Add(8 * 24 * time.Hour), nil},
		{"clear ok", &theme, nil, now.Add(8 * 24 * time.Hour), nil},
		{"no theme", nil, intp(1), now.Add(30 * 24 * time.Hour), ErrNoTheme},
		{"bad level", &theme, intp(4), now.Add(30 * 24 * time.Hour), ErrInvalidLevel},
		{"too late", &theme, intp(1), now.Add(6 * 24 * time.Hour), ErrDeadlinePassed},
		{"exactly 7 days", &theme, intp(1), now.Add(7 * 24 * time.Hour), ErrDeadlinePassed},
	}
	for _, c := range cases {
		if err := ValidateChange(c.theme, c.level, c.end, now); err != c.expect {
			t.Errorf("%s: got %v want %v", c.name, err, c.expect)
		}
	}
}
