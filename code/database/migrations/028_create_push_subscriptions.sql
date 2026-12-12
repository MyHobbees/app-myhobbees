CREATE TABLE push_subscriptions (
    id            SERIAL PRIMARY KEY,
    app_user_id   INTEGER NOT NULL REFERENCES app_users(id) ON DELETE CASCADE,
    platform      TEXT NOT NULL DEFAULT 'web' CHECK (platform IN ('web', 'ios', 'android')),
    endpoint      TEXT NOT NULL UNIQUE,
    keys          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX push_subscriptions_app_user_id_idx ON push_subscriptions (app_user_id);
