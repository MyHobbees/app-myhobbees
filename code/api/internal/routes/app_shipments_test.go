package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/auth"
	"github.com/myhobbees/api/internal/jwt"
)

const shipmentsTestSecret = "test-secret-at-least-32-characters-long"

func strp(s string) *string { return &s }

func TestShipmentStatus(t *testing.T) {
	now := time.Now()
	if got := shipmentStatus(nil); got != "preparing" {
		t.Fatalf("unshipped: got %q", got)
	}
	if got := shipmentStatus(&now); got != "shipped" {
		t.Fatalf("shipped: got %q", got)
	}
}

func TestSafeTrackingURL(t *testing.T) {
	cases := []struct {
		name string
		in   *string
		want *string
	}{
		{"nil", nil, nil},
		{"https", strp("https://www.boxtal.com/suivi/abc"), strp("https://www.boxtal.com/suivi/abc")},
		{"trimmed", strp("  https://carrier.example/t/1 "), strp("https://carrier.example/t/1")},
		{"javascript", strp("javascript:alert(1)"), nil},
		{"no host", strp("https://"), nil},
		{"relative", strp("/suivi/abc"), nil},
		{"empty", strp(""), nil},
	}
	for _, c := range cases {
		got := safeTrackingURL(c.in)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestBuildNextShipment(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	theme := "crochet"
	box := &shipmentBoxJSON{Name: "Box", Theme: theme, Level: 2}

	open := buildNextShipment(mySubscription{theme: &theme, currentPeriodEnd: now.Add(10 * 24 * time.Hour)}, box, now)
	if !open.CanChange || open.Box != box || open.Date != formatTime(now.Add(10*24*time.Hour)) {
		t.Fatalf("open window: %+v", open)
	}
	if open.ChangeDeadline != formatTime(now.Add(3*24*time.Hour)) {
		t.Fatalf("deadline: %s", open.ChangeDeadline)
	}

	closed := buildNextShipment(mySubscription{theme: &theme, currentPeriodEnd: now.Add(5 * 24 * time.Hour)}, box, now)
	if closed.CanChange {
		t.Fatalf("past deadline must not be changeable: %+v", closed)
	}

	discovery := buildNextShipment(mySubscription{currentPeriodEnd: now.Add(30 * 24 * time.Hour)}, nil, now)
	if discovery.CanChange || discovery.Box != nil {
		t.Fatalf("discovery has no box nor choice: %+v", discovery)
	}
}

type shipmentsFixture struct {
	pool *pgxpool.Pool
	srv  *httptest.Server
}

func newShipmentsFixture(t *testing.T) *shipmentsFixture {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT must point to a disposable postgres (never 5433)")
	}
	t.Setenv("JWT_SECRET", shipmentsTestSecret)
	pool := testLeadsPool(t)
	srv := httptest.NewServer(auth.AppMiddleware(App()))
	t.Cleanup(srv.Close)
	return &shipmentsFixture{pool: pool, srv: srv}
}

func (f *shipmentsFixture) appUser(t *testing.T, customerID int64) int64 {
	t.Helper()
	ctx := context.Background()
	tag := uniqueID("ship")
	var id int64
	if err := f.pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, $2, 'Ship', $3, 'active', now()) RETURNING id
	`, customerID, tag+"@test.invalid", tag).Scan(&id); err != nil {
		t.Fatalf("app user: %v", err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM app_users WHERE id = $1`, id) })
	return id
}

func (f *shipmentsFixture) customer(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := f.pool.QueryRow(context.Background(),
		`INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		uniqueID("ship")+"@test.invalid", uniqueID("cus_ship"),
	).Scan(&id); err != nil {
		t.Fatalf("customer: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = f.pool.Exec(ctx, `DELETE FROM orders WHERE customer_id = $1`, id)
		_, _ = f.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, id)
	})
	return id
}

func (f *shipmentsFixture) order(t *testing.T, customerID, boxPlanID int64, code, url *string, shippedAt *time.Time, createdAt time.Time) int64 {
	t.Helper()
	var id int64
	if err := f.pool.QueryRow(context.Background(), `
		INSERT INTO orders (box_plan_id, customer_id, order_type, tracking_code, tracking_url, shipped_at, created_at)
		VALUES ($1, $2, 'one_off', $3, $4, $5, $6) RETURNING id
	`, boxPlanID, customerID, code, url, shippedAt, createdAt).Scan(&id); err != nil {
		t.Fatalf("order: %v", err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM orders WHERE id = $1`, id) })
	return id
}

func (f *shipmentsFixture) get(t *testing.T, userID string) (*http.Response, myShipmentsJSON) {
	t.Helper()
	token, err := jwt.Sign(shipmentsTestSecret, userID, "ship@test.invalid", false, jwt.AudienceApp, time.Hour)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	req, _ := http.NewRequest(http.MethodGet, f.srv.URL+"/me/shipments", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	t.Cleanup(func() { res.Body.Close() })
	var body myShipmentsJSON
	if res.StatusCode == http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return res, body
}

func TestMyShipments_NoSubscriptionHasNoNextShipment(t *testing.T) {
	f := newShipmentsFixture(t)
	customerID := f.customer(t)
	userID := f.appUser(t, customerID)

	res, body := f.get(t, strconv.FormatInt(userID, 10))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if body.NextShipment != nil || body.Shipments == nil || len(body.Shipments) != 0 {
		t.Fatalf("expected no next shipment and an empty list, got %+v", body)
	}
}

func TestMyShipments_ListsOwnOrdersWithTracking(t *testing.T) {
	f := newShipmentsFixture(t)
	ctx := context.Background()
	boxID := insertTestBoxPlan(t, f.pool, "macrame", 2)
	var boxName string
	if err := f.pool.QueryRow(ctx, `SELECT name FROM box_plans WHERE id = $1`, boxID).Scan(&boxName); err != nil {
		t.Fatal(err)
	}

	subID, _ := webhookFixture(t, f.pool, strp("macrame"), 2)
	var customerID int64
	if err := f.pool.QueryRow(ctx, `SELECT customer_id FROM subscriptions WHERE id = $1`, subID).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	userID := f.appUser(t, customerID)

	otherCustomer := f.customer(t)
	f.order(t, otherCustomer, boxID, strp("OTHER"), strp("https://carrier.example/other"), nil, time.Now())

	shipped := time.Now().Add(-48 * time.Hour)
	shippedID := f.order(t, customerID, boxID, strp("TRK1"), strp("https://carrier.example/t/TRK1"), &shipped, time.Now().Add(-72*time.Hour))
	preparingID := f.order(t, customerID, boxID, nil, nil, nil, time.Now().Add(-1*time.Hour))
	unsafeID := f.order(t, customerID, boxID, strp("TRK2"), strp("javascript:alert(1)"), &shipped, time.Now().Add(-96*time.Hour))

	res, body := f.get(t, strconv.FormatInt(userID, 10))
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}

	if len(body.Shipments) != 3 {
		t.Fatalf("expected 3 own orders, got %d: %+v", len(body.Shipments), body.Shipments)
	}
	if body.Shipments[0].ID != strconv.FormatInt(preparingID, 10) || body.Shipments[0].Status != "preparing" || body.Shipments[0].TrackingURL != nil || body.Shipments[0].ShippedAt != nil {
		t.Fatalf("newest should be preparing without tracking: %+v", body.Shipments[0])
	}
	got := body.Shipments[1]
	if got.ID != strconv.FormatInt(shippedID, 10) || got.Status != "shipped" || got.TrackingURL == nil || *got.TrackingURL != "https://carrier.example/t/TRK1" || got.TrackingCode == nil || *got.TrackingCode != "TRK1" || got.ShippedAt == nil {
		t.Fatalf("shipped order: %+v", got)
	}
	if got.Box.Name != boxName || got.Box.Theme != "macrame" || got.Box.Level != 2 {
		t.Fatalf("box: %+v", got.Box)
	}
	if body.Shipments[2].ID != strconv.FormatInt(unsafeID, 10) || body.Shipments[2].TrackingURL != nil {
		t.Fatalf("non-http tracking url must be dropped: %+v", body.Shipments[2])
	}

	next := body.NextShipment
	if next == nil || next.Box == nil || next.Box.Theme != "macrame" || next.Box.Level != 2 || next.Date == "" {
		t.Fatalf("next shipment: %+v", next)
	}
	if !next.CanChange {
		t.Fatalf("period ends in a month, the choice should be open: %+v", next)
	}
}

func TestMyShipments_NextBoxFollowsOverride(t *testing.T) {
	f := newShipmentsFixture(t)
	ctx := context.Background()
	insertTestBoxPlan(t, f.pool, "macrame", 1)
	insertTestBoxPlan(t, f.pool, "macrame", 3)
	subID, _ := webhookFixture(t, f.pool, strp("macrame"), 3)
	var customerID int64
	if err := f.pool.QueryRow(ctx, `SELECT customer_id FROM subscriptions WHERE id = $1`, subID).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE subscriptions SET next_level_override = 1 WHERE id = $1`, subID); err != nil {
		t.Fatal(err)
	}
	userID := f.appUser(t, customerID)

	_, body := f.get(t, strconv.FormatInt(userID, 10))
	if body.NextShipment == nil || body.NextShipment.Box == nil || body.NextShipment.Box.Level != 1 {
		t.Fatalf("override should win: %+v", body.NextShipment)
	}
}

func TestMyShipments_RejectsInvalidPrincipal(t *testing.T) {
	f := newShipmentsFixture(t)
	res, _ := f.get(t, "not-a-number")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", res.StatusCode)
	}
}

func TestMyShipments_AppOnlySubscriptionHasNoNextShipment(t *testing.T) {
	f := newShipmentsFixture(t)
	ctx := context.Background()
	subID, _ := webhookFixture(t, f.pool, strp("macrame"), 1)
	var customerID int64
	if err := f.pool.QueryRow(ctx, `SELECT customer_id FROM subscriptions WHERE id = $1`, subID).Scan(&customerID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE subscription_plans SET kind = 'app_only' WHERE id = (SELECT subscription_plan_id FROM subscriptions WHERE id = $1)`, subID); err != nil {
		t.Fatal(err)
	}
	userID := f.appUser(t, customerID)

	_, body := f.get(t, strconv.FormatInt(userID, 10))
	if body.NextShipment != nil {
		t.Fatalf("app-only plans ship no box: %+v", body.NextShipment)
	}
}
