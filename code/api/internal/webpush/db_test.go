package webpush

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/db"
)

type poolHandle struct {
	pool   *pgxpool.Pool
	unique string
}

func openTestPool(t *testing.T) (context.Context, *poolHandle) {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Pool(ctx)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	var present bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('push_subscriptions') IS NOT NULL`).Scan(&present); err != nil || !present {
		t.Skip("push_subscriptions table missing, apply migration 029")
	}
	return ctx, &poolHandle{pool: pool, unique: fmt.Sprintf("%d", time.Now().UnixNano())}
}

func (h *poolHandle) newUser(t *testing.T, tag string) int {
	t.Helper()
	ctx := context.Background()
	suffix := fmt.Sprintf("%s-%s", h.unique, tag)
	var customerID, userID int
	email := fmt.Sprintf("push-%s@test.invalid", suffix)
	if err := h.pool.QueryRow(ctx, `INSERT INTO customers (email, stripe_customer_id) VALUES ($1, $2) RETURNING id`,
		email, "cus_push_"+suffix).Scan(&customerID); err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	if err := h.pool.QueryRow(ctx, `
		INSERT INTO app_users (customer_id, email, display_name, username, status)
		VALUES ($1, $2, 'Push', $3, 'active') RETURNING id`,
		customerID, email, "push_"+suffix).Scan(&userID); err != nil {
		t.Fatalf("insert app user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = h.pool.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, userID)
		_, _ = h.pool.Exec(ctx, `DELETE FROM customers WHERE id = $1`, customerID)
	})
	return userID
}

func (h *poolHandle) count(t *testing.T, where string, args ...any) int {
	t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM push_subscriptions WHERE `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
