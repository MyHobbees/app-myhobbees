package entitlements

import (
	"testing"
	"time"
)

var now = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

func ptr(t time.Time) *time.Time { return &t }

func TestEvaluate(t *testing.T) {
	future := now.Add(5 * 24 * time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name      string
		facts     Facts
		access    bool
		reason    string
		until     *time.Time
		untilNone bool
	}{
		{"no purchase", Facts{}, false, ReasonNone, nil, true},
		{"active subscription has no end date", Facts{Subscriptions: []Subscription{{"active", past}}}, true, ReasonSubscription, nil, true},
		{"trialing subscription has no end date", Facts{Subscriptions: []Subscription{{"trialing", future}}}, true, ReasonSubscription, nil, true},
		{"cancelled with future period end", Facts{Subscriptions: []Subscription{{"canceled", future}}}, true, ReasonSubscription, ptr(future), false},
		{"cancelled spelled with two l", Facts{Subscriptions: []Subscription{{"cancelled", future}}}, true, ReasonSubscription, ptr(future), false},
		{"cancelled with past period end", Facts{Subscriptions: []Subscription{{"canceled", past}}}, false, ReasonNone, nil, true},
		{"cancelled exactly at period end", Facts{Subscriptions: []Subscription{{"canceled", now}}}, false, ReasonNone, nil, true},
		{"unpaid with future period end", Facts{Subscriptions: []Subscription{{"unpaid", future}}}, true, ReasonSubscription, ptr(future), false},
		{"past_due with future period end", Facts{Subscriptions: []Subscription{{"past_due", future}}}, true, ReasonSubscription, ptr(future), false},
		{"incomplete never grants", Facts{Subscriptions: []Subscription{{"incomplete", future}}}, false, ReasonNone, nil, true},
		{"incomplete_expired never grants", Facts{Subscriptions: []Subscription{{"incomplete_expired", future}}}, false, ReasonNone, nil, true},
		{"latest period end wins among ended subscriptions", Facts{Subscriptions: []Subscription{{"canceled", future}, {"unpaid", future.Add(time.Hour)}}}, true, ReasonSubscription, ptr(future.Add(time.Hour)), false},
		{"one-off activated 10 days ago", Facts{HasPaidOneOff: true, ActivatedAt: ptr(now.AddDate(0, 0, -10))}, true, ReasonOneOff, ptr(now.AddDate(0, 0, -10).AddDate(0, 1, 0)), false},
		{"one-off activated 5 weeks ago", Facts{HasPaidOneOff: true, ActivatedAt: ptr(now.AddDate(0, 0, -35))}, false, ReasonNone, nil, true},
		{"one-off not yet activated", Facts{HasPaidOneOff: true}, false, ReasonNone, nil, true},
		{"activation without any order", Facts{ActivatedAt: ptr(now)}, false, ReasonNone, nil, true},
		{"one-off and active subscription", Facts{HasPaidOneOff: true, ActivatedAt: ptr(now), Subscriptions: []Subscription{{"active", future}}}, true, ReasonSubscription, nil, true},
		{"one-off later than cancelled subscription", Facts{HasPaidOneOff: true, ActivatedAt: ptr(now.AddDate(0, 0, -1)), Subscriptions: []Subscription{{"canceled", now.Add(time.Hour)}}}, true, ReasonOneOff, ptr(now.AddDate(0, 0, -1).AddDate(0, 1, 0)), false},
		{"cancelled subscription later than one-off", Facts{HasPaidOneOff: true, ActivatedAt: ptr(now.AddDate(0, 0, -29)), Subscriptions: []Subscription{{"canceled", now.AddDate(0, 0, 20)}}}, true, ReasonSubscription, ptr(now.AddDate(0, 0, 20)), false},
		{"expired one-off with cancelled subscription still running", Facts{HasPaidOneOff: true, ActivatedAt: ptr(now.AddDate(0, 0, -60)), Subscriptions: []Subscription{{"canceled", future}}}, true, ReasonSubscription, ptr(future), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Evaluate(c.facts, now)
			if got.HasAccess != c.access || got.Reason != c.reason {
				t.Fatalf("got access=%v reason=%s, want access=%v reason=%s", got.HasAccess, got.Reason, c.access, c.reason)
			}
			if c.untilNone {
				if got.AccessUntil != nil {
					t.Fatalf("expected no end date, got %v", got.AccessUntil)
				}
				return
			}
			if got.AccessUntil == nil || !got.AccessUntil.Equal(*c.until) {
				t.Fatalf("got until=%v, want %v", got.AccessUntil, c.until)
			}
		})
	}
}

func TestEvaluate_OneMonthBoundary(t *testing.T) {
	activated := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	facts := Facts{HasPaidOneOff: true, ActivatedAt: &activated}
	end := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	if got := Evaluate(facts, end.Add(-time.Nanosecond)); !got.HasAccess {
		t.Fatal("access must still be open one nanosecond before the boundary")
	}
	if got := Evaluate(facts, end); got.HasAccess {
		t.Fatal("access must be closed at the exact boundary")
	}
	if got := Evaluate(facts, end.Add(time.Nanosecond)); got.HasAccess {
		t.Fatal("access must be closed after the boundary")
	}
}

func TestAddOneMonth(t *testing.T) {
	cases := []struct{ in, want time.Time }{
		{time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 9, 0, 0, 0, time.UTC)},
		{time.Date(2028, 1, 31, 9, 0, 0, 0, time.UTC), time.Date(2028, 2, 29, 9, 0, 0, 0, time.UTC)},
		{time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC), time.Date(2027, 1, 15, 9, 0, 0, 0, time.UTC)},
		{time.Date(2026, 3, 30, 9, 0, 0, 0, time.UTC), time.Date(2026, 4, 30, 9, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		if got := addOneMonth(c.in); !got.Equal(c.want) {
			t.Fatalf("addOneMonth(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}
