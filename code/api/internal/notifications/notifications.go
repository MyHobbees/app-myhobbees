package notifications

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Type string

const (
	TypeShipment       Type = "shipment"
	TypeForumReply     Type = "forum_reply"
	TypeForumLike      Type = "forum_like"
	TypeBadge          Type = "badge"
	TypeReminder       Type = "reminder"
	TypeModeration     Type = "moderation"
	TypeRatingReminder Type = "rating_reminder"
)

type Category string

const (
	CategoryShipment  Category = "shipment"
	CategoryCommunity Category = "community"
	CategoryReminders Category = "reminders"
)

var categories = map[Type]Category{
	TypeShipment:       CategoryShipment,
	TypeForumReply:     CategoryCommunity,
	TypeForumLike:      CategoryCommunity,
	TypeBadge:          CategoryCommunity,
	TypeReminder:       CategoryReminders,
	TypeRatingReminder: CategoryReminders,
}

// CategoryOf returns false for moderation, which is always delivered and not toggleable.
func CategoryOf(t Type) (Category, bool) {
	c, ok := categories[t]
	return c, ok
}

func validType(t Type) bool {
	_, ok := categories[t]
	return ok || t == TypeModeration
}

var ErrInvalidType = errors.New("notifications: invalid type")

// --- Notify ---

type Payload struct {
	Title    string
	Body     string
	Link     string
	GroupKey string
	Window   time.Duration
	TitleFor func(count int) string
}

type Result struct {
	ID     int
	Stored bool
	Merged bool
}

type Notification struct {
	ID        int
	UserID    int
	Type      Type
	Title     string
	Body      string
	Link      string
	Count     int
	CreatedAt time.Time
	Merged    bool
}

// Channel is the delivery seam for push channels; it is called only for stored notifications.
type Channel interface {
	Deliver(ctx context.Context, n Notification) error
}

var (
	channelsMu sync.RWMutex
	channels   []Channel
)

func Register(c Channel) {
	channelsMu.Lock()
	defer channelsMu.Unlock()
	channels = append(channels, c)
}

func registeredChannels() []Channel {
	channelsMu.RLock()
	defer channelsMu.RUnlock()
	return append([]Channel(nil), channels...)
}

func (p Payload) titleFor(count int) string {
	if p.TitleFor != nil {
		return p.TitleFor(count)
	}
	return p.Title
}

// Notify stores a notification unless the user disabled its category, then hands it to the channels best-effort.
func Notify(ctx context.Context, pool *pgxpool.Pool, userID int, t Type, p Payload) (Result, error) {
	if !validType(t) {
		return Result{}, fmt.Errorf("%w: %q", ErrInvalidType, t)
	}
	if p.titleFor(1) == "" {
		return Result{}, errors.New("notifications: title required")
	}
	if category, ok := CategoryOf(t); ok {
		prefs, err := GetPreferences(ctx, pool, userID)
		if err != nil {
			return Result{}, err
		}
		if !prefs.Enabled(category) {
			return Result{}, nil
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback(ctx)

	n := Notification{UserID: userID, Type: t, Body: p.Body, Link: p.Link}
	merged := false
	if p.GroupKey != "" && p.Window > 0 {
		merged, err = mergeGrouped(ctx, tx, userID, p, &n)
		if err != nil {
			return Result{}, err
		}
	}
	if !merged {
		n.Title, n.Count = p.titleFor(1), 1
		var link, groupKey *string
		if p.Link != "" {
			link = &p.Link
		}
		if p.GroupKey != "" {
			groupKey = &p.GroupKey
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO notifications (app_user_id, type, title, body, link, group_key)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, created_at`, userID, string(t), n.Title, p.Body, link, groupKey).Scan(&n.ID, &n.CreatedAt); err != nil {
			return Result{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}

	n.Merged = merged
	deliver(ctx, n)
	return Result{ID: n.ID, Stored: true, Merged: merged}, nil
}

func mergeGrouped(ctx context.Context, tx pgx.Tx, userID int, p Payload, n *Notification) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("notifications:%d:%s", userID, p.GroupKey)); err != nil {
		return false, err
	}
	var count int
	err := tx.QueryRow(ctx, `
		SELECT id, count, created_at FROM notifications
		WHERE app_user_id = $1 AND group_key = $2 AND created_at > NOW() - make_interval(secs => $3)
		ORDER BY created_at DESC, id DESC
		LIMIT 1
		FOR UPDATE`, userID, p.GroupKey, p.Window.Seconds()).Scan(&n.ID, &count, &n.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	n.Count = count + 1
	n.Title = p.titleFor(n.Count)
	if _, err := tx.Exec(ctx, `
		UPDATE notifications
		SET count = $2, title = $3, body = $4, read_at = NULL
		WHERE id = $1`, n.ID, n.Count, n.Title, p.Body); err != nil {
		return false, err
	}
	return true, nil
}

func deliver(ctx context.Context, n Notification) {
	for _, c := range registeredChannels() {
		if err := c.Deliver(ctx, n); err != nil {
			log.Printf("notifications: channel delivery for notification %d: %v", n.ID, err)
		}
	}
}

// --- Helpers for other producers ---

// Shipped notifies the buyer that their box left; called from the order-shipped path.
func Shipped(ctx context.Context, pool *pgxpool.Pool, userID int, trackingURL string) error {
	body := "Ta box vient de partir de l'atelier."
	if trackingURL != "" {
		body = "Suis ton colis grâce au lien de suivi."
	}
	_, err := Notify(ctx, pool, userID, TypeShipment, Payload{Title: "Ta box est en route", Body: body, Link: trackingURL})
	return err
}
