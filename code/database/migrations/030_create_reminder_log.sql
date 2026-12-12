ALTER TABLE tutorial_progress
    ADD COLUMN updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

UPDATE tutorial_progress SET updated_at = COALESCE(completed_at, started_at);

CREATE TABLE reminder_log (
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    sent_on      DATE NOT NULL,
    kind         TEXT NOT NULL CHECK (kind IN ('streak', 'tutorial')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (app_user_id, sent_on)
);
