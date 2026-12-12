package routes

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/myhobbees/api/internal/notifications"
)

func afterOrderShipped(ctx context.Context, pool *pgxpool.Pool, orderID int64, newlyShipped bool) {
	if newlyShipped {
		notifyOrderShipped(ctx, pool, orderID)
	}
	sendOrderShippedEmail(ctx, pool, orderID)
}

type shippedTarget struct {
	userID      int
	trackingURL *string
}

func notifyOrderShipped(ctx context.Context, pool *pgxpool.Pool, orderID int64) {
	rows, err := pool.Query(ctx, `
		SELECT u.id, o.tracking_url
		FROM orders o
		JOIN app_users u ON u.customer_id = o.customer_id
		WHERE o.id = $1 AND u.status <> 'disabled'
	`, orderID)
	if err != nil {
		log.Printf("notifications: shipped order %d: lookup: %v", orderID, err)
		return
	}
	var targets []shippedTarget
	for rows.Next() {
		var t shippedTarget
		if err := rows.Scan(&t.userID, &t.trackingURL); err != nil {
			rows.Close()
			log.Printf("notifications: shipped order %d: scan: %v", orderID, err)
			return
		}
		targets = append(targets, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Printf("notifications: shipped order %d: rows: %v", orderID, err)
		return
	}
	for _, t := range targets {
		link := strOrEmpty(safeTrackingURL(t.trackingURL))
		if err := notifications.Shipped(ctx, pool, t.userID, link); err != nil {
			log.Printf("notifications: shipped order %d user %d: %v", orderID, t.userID, err)
		}
	}
}
