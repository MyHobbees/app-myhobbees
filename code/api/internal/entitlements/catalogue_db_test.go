package entitlements

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func testTx(t *testing.T) pgx.Tx {
	t.Helper()
	port := os.Getenv("TEST_DB_PORT")
	if port == "" || port == "5433" {
		t.Skip("TEST_DB_PORT not set to a disposable database")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, fmt.Sprintf("host=localhost port=%s dbname=myhobbees_loc user=myhobbees password=myhobbees sslmode=disable", port))
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(ctx)
		_ = conn.Close(ctx)
	})
	return tx
}

type seed struct {
	tx         pgx.Tx
	customerID int64
	appUserID  int64
}

func newSeed(t *testing.T, activatedAt *time.Time) seed {
	t.Helper()
	ctx := context.Background()
	tx := testTx(t)
	s := seed{tx: tx}
	if err := tx.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ('a@b.fr', 'cus_x') RETURNING id`).Scan(&s.customerID); err != nil {
		t.Fatalf("customer: %v", err)
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status, activated_at)
		VALUES ($1, 'a@b.fr', 'A', 'a', 'active', $2) RETURNING id
	`, s.customerID, activatedAt).Scan(&s.appUserID); err != nil {
		t.Fatalf("app user: %v", err)
	}
	return s
}

func (s seed) boxPlan(t *testing.T) int64 {
	t.Helper()
	var id int64
	err := s.tx.QueryRow(context.Background(), `
		INSERT INTO box_plans (theme, level, name, slug, price_cents, stripe_product_id, stripe_price_id)
		VALUES ('crochet', 1, 'Box', 'box-x', 2990, 'prod_x', 'price_x') RETURNING id
	`).Scan(&id)
	if err != nil {
		t.Fatalf("box plan: %v", err)
	}
	return id
}

func (s seed) oneOffOrder(t *testing.T, boxPlanID int64) {
	t.Helper()
	_, err := s.tx.Exec(context.Background(), `
		INSERT INTO orders (box_plan_id, customer_id, order_type, stripe_payment_intent_id) VALUES ($1, $2, 'one_off', 'pi_x')
	`, boxPlanID, s.customerID)
	if err != nil {
		t.Fatalf("order: %v", err)
	}
}

func (s seed) subscription(t *testing.T, status string, periodEnd time.Time) {
	t.Helper()
	ctx := context.Background()
	var planID int64
	err := s.tx.QueryRow(ctx, `
		INSERT INTO subscription_plans (name, frequency, price_cents, stripe_product_id, stripe_price_id, kind)
		VALUES ('Abo', 'monthly', 1990, 'prod_s', 'price_s', 'app_only') RETURNING id
	`).Scan(&planID)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	_, err = s.tx.Exec(ctx, `
		INSERT INTO subscriptions (customer_id, subscription_plan_id, stripe_subscription_id, status, current_period_end)
		VALUES ($1, $2, 'sub_x', $3, $4)
	`, s.customerID, planID, status, periodEnd)
	if err != nil {
		t.Fatalf("subscription: %v", err)
	}
}

func TestCatalogueAccess_Database(t *testing.T) {
	ctx := context.Background()
	at := time.Now()

	t.Run("unknown app user", func(t *testing.T) {
		tx := testTx(t)
		if _, err := CatalogueAccess(ctx, tx, 987654); !errors.Is(err, ErrAppUserNotFound) {
			t.Fatalf("expected ErrAppUserNotFound, got %v", err)
		}
	})

	t.Run("no purchase", func(t *testing.T) {
		s := newSeed(t, &at)
		got, err := CatalogueAccess(ctx, s.tx, s.appUserID)
		if err != nil || got.HasAccess || got.Reason != ReasonNone {
			t.Fatalf("got %+v err=%v", got, err)
		}
	})

	t.Run("paid one-off activated 10 days ago", func(t *testing.T) {
		activated := at.AddDate(0, 0, -10)
		s := newSeed(t, &activated)
		s.oneOffOrder(t, s.boxPlan(t))
		got, err := CatalogueAccess(ctx, s.tx, s.appUserID)
		if err != nil || !got.HasAccess || got.Reason != ReasonOneOff || got.AccessUntil == nil {
			t.Fatalf("got %+v err=%v", got, err)
		}
	})

	t.Run("paid one-off activated 5 weeks ago", func(t *testing.T) {
		activated := at.AddDate(0, 0, -35)
		s := newSeed(t, &activated)
		s.oneOffOrder(t, s.boxPlan(t))
		got, err := CatalogueAccess(ctx, s.tx, s.appUserID)
		if err != nil || got.HasAccess {
			t.Fatalf("got %+v err=%v", got, err)
		}
	})

	t.Run("active subscription", func(t *testing.T) {
		s := newSeed(t, &at)
		s.subscription(t, "active", at.Add(-time.Hour))
		got, err := CatalogueAccess(ctx, s.tx, s.appUserID)
		if err != nil || !got.HasAccess || got.Reason != ReasonSubscription || got.AccessUntil != nil {
			t.Fatalf("got %+v err=%v", got, err)
		}
	})

	t.Run("cancelled subscription with future period end", func(t *testing.T) {
		s := newSeed(t, &at)
		s.subscription(t, "canceled", at.Add(48*time.Hour))
		got, err := CatalogueAccess(ctx, s.tx, s.appUserID)
		if err != nil || !got.HasAccess || got.AccessUntil == nil {
			t.Fatalf("got %+v err=%v", got, err)
		}
	})

	t.Run("not activated yet", func(t *testing.T) {
		s := newSeed(t, nil)
		s.oneOffOrder(t, s.boxPlan(t))
		got, err := CatalogueAccess(ctx, s.tx, s.appUserID)
		if err != nil || got.HasAccess {
			t.Fatalf("got %+v err=%v", got, err)
		}
	})
}
