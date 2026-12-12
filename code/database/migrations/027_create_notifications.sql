CREATE TABLE notifications (
    id           SERIAL PRIMARY KEY,
    app_user_id  INTEGER NOT NULL REFERENCES app_users(id) ON DELETE CASCADE,
    type         TEXT NOT NULL
                 CHECK (type IN ('shipment', 'forum_reply', 'forum_like', 'badge', 'reminder', 'moderation', 'rating_reminder')),
    title        TEXT NOT NULL,
    body         TEXT NOT NULL DEFAULT '',
    link         TEXT,
    group_key    TEXT,
    count        INTEGER NOT NULL DEFAULT 1 CHECK (count >= 1),
    read_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX notifications_app_user_id_id_idx ON notifications (app_user_id, id DESC);

CREATE INDEX notifications_unread_idx ON notifications (app_user_id) WHERE read_at IS NULL;

CREATE INDEX notifications_group_idx ON notifications (app_user_id, group_key, created_at DESC) WHERE group_key IS NOT NULL;

CREATE TABLE notification_preferences (
    app_user_id  INTEGER PRIMARY KEY REFERENCES app_users(id) ON DELETE CASCADE,
    shipment     BOOLEAN NOT NULL DEFAULT TRUE,
    community    BOOLEAN NOT NULL DEFAULT TRUE,
    reminders    BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
