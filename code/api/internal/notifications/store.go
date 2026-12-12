package notifications

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Item struct {
	ID        int        `json:"id"`
	Type      Type       `json:"type"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      *string    `json:"link"`
	Count     int        `json:"count"`
	ReadAt    *time.Time `json:"readAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

// List returns one keyset page (id DESC) after cursor, 0 meaning the first page; nextCursor is 0 on the last page.
func List(ctx context.Context, pool *pgxpool.Pool, userID, cursor, limit int) ([]Item, int, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, type, title, body, link, count, read_at, created_at
		FROM notifications
		WHERE app_user_id = $1 AND ($2::int = 0 OR id < $2::int)
		ORDER BY id DESC
		LIMIT $3`, userID, cursor, limit+1)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.Type, &it.Title, &it.Body, &it.Link, &it.Count, &it.ReadAt, &it.CreatedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	next := 0
	if len(items) > limit {
		items = items[:limit]
		next = items[len(items)-1].ID
	}
	return items, next, nil
}

func UnreadCount(ctx context.Context, pool *pgxpool.Pool, userID int) (int, error) {
	var n int
	err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM notifications WHERE app_user_id = $1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkRead marks the user's own rows as read, either the given ids or all of them.
func MarkRead(ctx context.Context, pool *pgxpool.Pool, userID int, ids []int, all bool) error {
	if all {
		_, err := pool.Exec(ctx, `UPDATE notifications SET read_at = NOW() WHERE app_user_id = $1 AND read_at IS NULL`, userID)
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `
		UPDATE notifications SET read_at = NOW()
		WHERE app_user_id = $1 AND id = ANY($2) AND read_at IS NULL`, userID, ids)
	return err
}

// --- Preferences ---

type Preferences struct {
	Shipment  bool `json:"shipment"`
	Community bool `json:"community"`
	Reminders bool `json:"reminders"`
}

type PreferencesUpdate struct {
	Shipment  *bool
	Community *bool
	Reminders *bool
}

func (p Preferences) Enabled(c Category) bool {
	switch c {
	case CategoryShipment:
		return p.Shipment
	case CategoryCommunity:
		return p.Community
	case CategoryReminders:
		return p.Reminders
	}
	return true
}

// GetPreferences treats a missing row as everything enabled.
func GetPreferences(ctx context.Context, pool *pgxpool.Pool, userID int) (Preferences, error) {
	prefs := Preferences{Shipment: true, Community: true, Reminders: true}
	rows, err := pool.Query(ctx, `SELECT shipment, community, reminders FROM notification_preferences WHERE app_user_id = $1`, userID)
	if err != nil {
		return prefs, err
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&prefs.Shipment, &prefs.Community, &prefs.Reminders); err != nil {
			return prefs, err
		}
	}
	return prefs, rows.Err()
}

func SetPreferences(ctx context.Context, pool *pgxpool.Pool, userID int, u PreferencesUpdate) (Preferences, error) {
	var prefs Preferences
	err := pool.QueryRow(ctx, `
		INSERT INTO notification_preferences (app_user_id, shipment, community, reminders)
		VALUES ($1, COALESCE($2::boolean, TRUE), COALESCE($3::boolean, TRUE), COALESCE($4::boolean, TRUE))
		ON CONFLICT (app_user_id) DO UPDATE SET
			shipment = COALESCE($2::boolean, notification_preferences.shipment),
			community = COALESCE($3::boolean, notification_preferences.community),
			reminders = COALESCE($4::boolean, notification_preferences.reminders),
			updated_at = NOW()
		RETURNING shipment, community, reminders`, userID, u.Shipment, u.Community, u.Reminders).
		Scan(&prefs.Shipment, &prefs.Community, &prefs.Reminders)
	return prefs, err
}
