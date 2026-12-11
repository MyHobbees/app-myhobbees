CREATE TABLE tutorial_progress (
    app_user_id         INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    tutorial_id         INTEGER NOT NULL REFERENCES tutorials (id) ON DELETE CASCADE,
    completed_step_ids  BIGINT[] NOT NULL DEFAULT '{}',
    started_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at        TIMESTAMPTZ,
    PRIMARY KEY (app_user_id, tutorial_id)
);

CREATE INDEX tutorial_progress_tutorial_id_idx ON tutorial_progress (tutorial_id);

CREATE TABLE xp_events (
    id           BIGSERIAL PRIMARY KEY,
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    source       TEXT NOT NULL CHECK (source IN ('tutorial_completed', 'badge')),
    source_id    TEXT NOT NULL,
    amount       INTEGER NOT NULL CHECK (amount >= 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (app_user_id, source, source_id)
);

CREATE TABLE activity_days (
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    day          DATE NOT NULL,
    PRIMARY KEY (app_user_id, day)
);

CREATE TABLE user_badges (
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    badge_code   TEXT NOT NULL,
    unlocked_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (app_user_id, badge_code)
);
