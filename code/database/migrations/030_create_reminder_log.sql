ALTER TABLE tutorial_progress
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

UPDATE tutorial_progress p
SET updated_at = GREATEST(
    COALESCE(p.completed_at, p.started_at),
    COALESCE((SELECT MAX(a.day)::timestamptz FROM activity_days a WHERE a.app_user_id = p.app_user_id), p.started_at)
);

CREATE TABLE reminder_log (
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    sent_on      DATE NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('streak', 'tutorial')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (app_user_id, sent_on)
);
