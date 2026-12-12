package entitlements

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	ReasonSubscription = "subscription"
	ReasonOneOff       = "one_off"
	ReasonNone         = "none"
)

var ErrAppUserNotFound = errors.New("app user not found")

type Subscription struct {
	Status           string
	CurrentPeriodEnd time.Time
}

type Facts struct {
	Subscriptions []Subscription
	HasPaidOneOff bool
	ActivatedAt   *time.Time
}

type Access struct {
	HasAccess   bool       `json:"hasAccess"`
	AccessUntil *time.Time `json:"accessUntil"`
	Reason      string     `json:"reason"`
}

type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// --- Rule ---

func isRunning(status string) bool {
	return status == "active" || status == "trialing"
}

func endsAtPeriodEnd(status string) bool {
	switch status {
	case "canceled", "unpaid":
		return true
	}
	return false
}

func addOneMonth(t time.Time) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+1, 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

type window struct {
	open      bool
	unbounded bool
	until     time.Time
	reason    string
}

func subscriptionWindow(subs []Subscription, now time.Time) window {
	best := window{reason: ReasonSubscription}
	for _, s := range subs {
		switch {
		case isRunning(s.Status):
			return window{open: true, unbounded: true, reason: ReasonSubscription}
		case endsAtPeriodEnd(s.Status) && now.Before(s.CurrentPeriodEnd):
			if !best.open || s.CurrentPeriodEnd.After(best.until) {
				best = window{open: true, until: s.CurrentPeriodEnd, reason: ReasonSubscription}
			}
		}
	}
	return best
}

func oneOffWindow(f Facts, now time.Time) window {
	if !f.HasPaidOneOff || f.ActivatedAt == nil {
		return window{reason: ReasonOneOff}
	}
	until := addOneMonth(*f.ActivatedAt)
	return window{open: now.Before(until), until: until, reason: ReasonOneOff}
}

func Evaluate(f Facts, now time.Time) Access {
	sub := subscriptionWindow(f.Subscriptions, now)
	one := oneOffWindow(f, now)

	var win window
	switch {
	case !sub.open && !one.open:
		return Access{Reason: ReasonNone}
	case sub.open && !one.open:
		win = sub
	case one.open && !sub.open:
		win = one
	case sub.unbounded:
		win = sub
	case one.until.After(sub.until):
		win = one
	default:
		win = sub
	}

	if win.unbounded {
		return Access{HasAccess: true, Reason: win.reason}
	}
	until := win.until
	return Access{HasAccess: true, AccessUntil: &until, Reason: win.reason}
}

// --- Data access ---

const sameBuyerCustomers = `
	SELECT c.id FROM customers c
	WHERE c.id = $1 OR LOWER(c.email) = (SELECT LOWER(email) FROM customers WHERE id = $1)`

func LoadFacts(ctx context.Context, q Querier, appUserID int64) (Facts, error) {
	var (
		f          Facts
		customerID int64
	)
	err := q.QueryRow(ctx, `SELECT customer_id, activated_at FROM app_users WHERE id = $1`, appUserID).
		Scan(&customerID, &f.ActivatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, ErrAppUserNotFound
	}
	if err != nil {
		return f, err
	}

	rows, err := q.Query(ctx, `SELECT status, current_period_end FROM subscriptions WHERE customer_id IN (`+sameBuyerCustomers+`)`, customerID)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Subscription
		if err := rows.Scan(&s.Status, &s.CurrentPeriodEnd); err != nil {
			return f, err
		}
		f.Subscriptions = append(f.Subscriptions, s)
	}
	if err := rows.Err(); err != nil {
		return f, err
	}

	err = q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM orders WHERE customer_id IN (`+sameBuyerCustomers+`) AND order_type = 'one_off'
		)
	`, customerID).Scan(&f.HasPaidOneOff)
	return f, err
}

func CatalogueAccess(ctx context.Context, q Querier, appUserID int64) (Access, error) {
	return catalogueAccessAt(ctx, q, appUserID, time.Now())
}

func catalogueAccessAt(ctx context.Context, q Querier, appUserID int64, now time.Time) (Access, error) {
	f, err := LoadFacts(ctx, q, appUserID)
	if err != nil {
		return Access{}, err
	}
	return Evaluate(f, now), nil
}
