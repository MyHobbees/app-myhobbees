package gamification

import "time"

var paris = mustLoadParis()

func mustLoadParis() *time.Location {
	loc, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		panic(err)
	}
	return loc
}

// --- Days are calendar dates in Europe/Paris, carried as UTC midnight. ---

func DayOf(t time.Time) time.Time {
	y, m, d := t.In(paris).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func activeSet(days []time.Time) map[time.Time]bool {
	active := make(map[time.Time]bool, len(days))
	for _, d := range days {
		y, m, dd := d.Date()
		active[time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)] = true
	}
	return active
}

// Streak counts consecutive active days ending today, or ending yesterday
// when today has no activity yet. A full day without activity breaks it.
func Streak(days []time.Time, today time.Time) int {
	active := activeSet(days)
	cursor := DayOf(today)
	if !active[cursor] {
		cursor = cursor.AddDate(0, 0, -1)
	}
	count := 0
	for active[cursor] {
		count++
		cursor = cursor.AddDate(0, 0, -1)
	}
	return count
}

type WeekDay struct {
	Date   string `json:"date"`
	Active bool   `json:"active"`
}

// Week returns the 7 days ending today, oldest first.
func Week(days []time.Time, today time.Time) []WeekDay {
	active := activeSet(days)
	end := DayOf(today)
	out := make([]WeekDay, 0, 7)
	for i := 6; i >= 0; i-- {
		d := end.AddDate(0, 0, -i)
		out = append(out, WeekDay{Date: d.Format("2006-01-02"), Active: active[d]})
	}
	return out
}
