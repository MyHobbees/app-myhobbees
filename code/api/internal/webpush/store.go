package webpush

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgxpool"
)

const maxSubscriptionsPerUser = 10

type store interface {
	list(ctx context.Context, userID int) ([]Subscription, error)
	remove(ctx context.Context, ids []int) error
	touch(ctx context.Context, ids []int) error
}

type pgStore struct{ pool *pgxpool.Pool }

func (s pgStore) list(ctx context.Context, userID int) ([]Subscription, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, app_user_id, endpoint, COALESCE(keys->>'p256dh', ''), COALESCE(keys->>'auth', '')
		FROM push_subscriptions
		WHERE app_user_id = $1 AND platform = 'web'
		ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		var sub Subscription
		if err := rows.Scan(&sub.ID, &sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.Auth); err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (s pgStore) remove(ctx context.Context, ids []int) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = ANY($1)`, ids)
	return err
}

func (s pgStore) touch(ctx context.Context, ids []int) error {
	_, err := s.pool.Exec(ctx, `UPDATE push_subscriptions SET last_used_at = NOW() WHERE id = ANY($1)`, ids)
	return err
}

func Save(ctx context.Context, pool *pgxpool.Pool, userID int, endpoint, p256dh, auth string) error {
	keys, err := json.Marshal(map[string]string{"p256dh": p256dh, "auth": auth})
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO push_subscriptions (app_user_id, platform, endpoint, keys)
		VALUES ($1, 'web', $2, $3)
		ON CONFLICT (endpoint) DO UPDATE
		SET app_user_id = EXCLUDED.app_user_id, platform = 'web', keys = EXCLUDED.keys, last_used_at = NOW()`,
		userID, endpoint, keys); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM push_subscriptions
		WHERE app_user_id = $1 AND id NOT IN (
			SELECT id FROM push_subscriptions WHERE app_user_id = $1
			ORDER BY last_used_at DESC, id DESC LIMIT $2
		)`, userID, maxSubscriptionsPerUser); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func Delete(ctx context.Context, pool *pgxpool.Pool, userID int, endpoint string) error {
	_, err := pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE app_user_id = $1 AND endpoint = $2`, userID, endpoint)
	return err
}
