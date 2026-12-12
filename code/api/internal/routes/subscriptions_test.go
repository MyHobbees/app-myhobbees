package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

func findSubscription(t *testing.T, path string, id int64) *subscriptionJSON {
	t.Helper()
	rec := serve(Subscriptions(), http.MethodGet, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var list []subscriptionJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for i := range list {
		if list[i].ID == strconv.FormatInt(id, 10) {
			return &list[i]
		}
	}
	return nil
}

func TestSubscriptions_ThemedAndDiscovery(t *testing.T) {
	pool := checkoutDBPool(t)
	theme := "tricot"
	themedID, _ := webhookFixture(t, pool, &theme, 2)
	discoveryID, _ := webhookFixture(t, pool, nil, 1)

	themed := findSubscription(t, "/", themedID)
	if themed == nil || themed.Mode != "theme" || themed.Theme == nil || *themed.Theme != "tricot" || themed.CurrentLevel == nil || *themed.CurrentLevel != 2 || themed.Status != "active" {
		t.Fatalf("unexpected themed subscription: %+v", themed)
	}
	if themed.Plan.Kind != "box_app" || themed.Customer.Email == "" {
		t.Fatalf("unexpected plan/customer: %+v", themed)
	}

	discovery := findSubscription(t, "/", discoveryID)
	if discovery == nil || discovery.Mode != "discovery" || discovery.Theme != nil || discovery.CurrentLevel != nil {
		t.Fatalf("unexpected discovery subscription: %+v", discovery)
	}
}

func TestSubscriptions_ReflectsPastDueAndCanceled(t *testing.T) {
	pool := checkoutDBPool(t)
	failedID, _ := webhookFixture(t, pool, nil, 1)
	canceledID, _ := webhookFixture(t, pool, nil, 1)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'past_due' WHERE id = $1`, failedID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'canceled' WHERE id = $1`, canceledID); err != nil {
		t.Fatal(err)
	}

	if s := findSubscription(t, "/", failedID); s == nil || s.Status != "past_due" {
		t.Fatalf("unexpected: %+v", s)
	}
	if s := findSubscription(t, "/", canceledID); s == nil || s.Status != "canceled" {
		t.Fatalf("unexpected: %+v", s)
	}

	if s := findSubscription(t, "/?status=canceled", failedID); s != nil {
		t.Fatalf("status filter leaked a past_due subscription: %+v", s)
	}
	if s := findSubscription(t, "/?status=canceled", canceledID); s == nil {
		t.Fatal("status filter dropped the canceled subscription")
	}
}

func TestSubscriptions_InvalidStatusFilter(t *testing.T) {
	checkoutDBPool(t)
	if rec := serve(Subscriptions(), http.MethodGet, "/?status=bogus"); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid status, got %d", rec.Code)
	}
}
