package routes

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type renewalState struct {
	current  int
	override *int
	levels   []int
}

func renewalInvoice(stripeSubID, invoiceID, eventID, billingReason string) map[string]any {
	return eventEnvelope(eventID, "invoice.paid", map[string]any{
		"id":             invoiceID,
		"amount_paid":    2900,
		"currency":       "eur",
		"billing_reason": billingReason,
		"parent": map[string]any{
			"subscription_details": map[string]any{"subscription": stripeSubID},
		},
	})
}

func readRenewalState(t *testing.T, pool *pgxpool.Pool, localID int64) renewalState {
	t.Helper()
	ctx := context.Background()
	var st renewalState
	if err := pool.QueryRow(ctx,
		`SELECT current_level, next_level_override FROM subscriptions WHERE id = $1`, localID,
	).Scan(&st.current, &st.override); err != nil {
		t.Fatalf("read subscription: %v", err)
	}
	rows, err := pool.Query(ctx,
		`SELECT bp.level FROM orders o JOIN box_plans bp ON bp.id = o.box_plan_id WHERE o.subscription_id = $1 ORDER BY o.id`, localID)
	if err != nil {
		t.Fatalf("read orders: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var level int
		if err := rows.Scan(&level); err != nil {
			t.Fatalf("scan order level: %v", err)
		}
		st.levels = append(st.levels, level)
	}
	return st
}

func renewalFixture(t *testing.T, current int, override *int) (*pgxpool.Pool, int64, string) {
	t.Helper()
	pool := checkoutDBPool(t)
	theme := "crochet"
	localID, stripeSubID := webhookFixture(t, pool, &theme, current)
	for level := 1; level <= 3; level++ {
		insertTestBoxPlan(t, pool, theme, level)
	}
	if override != nil {
		if _, err := pool.Exec(context.Background(),
			`UPDATE subscriptions SET next_level_override = $1 WHERE id = $2`, *override, localID); err != nil {
			t.Fatalf("set override: %v", err)
		}
	}
	return pool, localID, stripeSubID
}

func postRenewal(t *testing.T, body map[string]any) {
	t.Helper()
	if rec := postWebhook(t, body); rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestStripeWebhook_Renewal_AppliesOverrideThenClearsIt(t *testing.T) {
	pool, localID, stripeSubID := renewalFixture(t, 2, intPtr(1))
	invoiceID := uniqueID("in_renewal_override")

	postRenewal(t, renewalInvoice(stripeSubID, invoiceID, uniqueID("evt_ren_a"), "subscription_cycle"))

	st := readRenewalState(t, pool, localID)
	if len(st.levels) != 1 || st.levels[0] != 1 {
		t.Fatalf("expected one order at override level 1, got %v", st.levels)
	}
	if st.override != nil {
		t.Fatalf("expected override cleared, got %d", *st.override)
	}
	if st.current != 2 {
		t.Fatalf("override renewal must not advance current_level, got %d", st.current)
	}
}

func TestStripeWebhook_Renewal_WithoutOverrideAdvancesChain(t *testing.T) {
	pool, localID, stripeSubID := renewalFixture(t, 2, nil)

	postRenewal(t, renewalInvoice(stripeSubID, uniqueID("in_renewal_chain"), uniqueID("evt_ren_b"), "subscription_cycle"))

	st := readRenewalState(t, pool, localID)
	if len(st.levels) != 1 || st.levels[0] != 2 {
		t.Fatalf("expected one order at current level 2, got %v", st.levels)
	}
	if st.current != 3 || st.override != nil {
		t.Fatalf("expected current_level 3 and no override, got %d / %v", st.current, st.override)
	}
}

func TestStripeWebhook_Renewal_ReplayDoesNotDuplicateNorResetAgain(t *testing.T) {
	pool, localID, stripeSubID := renewalFixture(t, 2, intPtr(1))
	invoiceID := uniqueID("in_renewal_replay")

	postRenewal(t, renewalInvoice(stripeSubID, invoiceID, uniqueID("evt_ren_c1"), "subscription_cycle"))
	if _, err := pool.Exec(context.Background(),
		`UPDATE subscriptions SET next_level_override = 3 WHERE id = $1`, localID); err != nil {
		t.Fatalf("set next override: %v", err)
	}
	postRenewal(t, renewalInvoice(stripeSubID, invoiceID, uniqueID("evt_ren_c2"), "subscription_cycle"))

	st := readRenewalState(t, pool, localID)
	if len(st.levels) != 1 {
		t.Fatalf("expected a single order after replay, got %v", st.levels)
	}
	if st.override == nil || *st.override != 3 {
		t.Fatalf("replay must not consume the override of the next cycle, got %v", st.override)
	}
}

func TestStripeWebhook_Renewal_FirstInvoiceIgnoresOverride(t *testing.T) {
	pool, localID, stripeSubID := renewalFixture(t, 1, intPtr(3))

	postRenewal(t, renewalInvoice(stripeSubID, uniqueID("in_renewal_first"), uniqueID("evt_ren_d"), "subscription_create"))

	st := readRenewalState(t, pool, localID)
	if len(st.levels) != 1 || st.levels[0] != 1 {
		t.Fatalf("expected first order at current level 1, got %v", st.levels)
	}
	if st.override == nil || *st.override != 3 {
		t.Fatalf("first payment must leave the override untouched, got %v", st.override)
	}
}
