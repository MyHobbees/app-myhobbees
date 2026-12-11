CREATE TABLE video_assets (
    id             SERIAL PRIMARY KEY,
    s3_key_source  TEXT NOT NULL,
    s3_key_mp4     TEXT,
    size_bytes     BIGINT CHECK (size_bytes >= 0),
    duration_sec   INTEGER CHECK (duration_sec >= 0),
    status         TEXT NOT NULL DEFAULT 'uploading' CHECK (status IN ('uploading', 'ready', 'failed')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE tutorials (
    id              SERIAL PRIMARY KEY,
    box_plan_id     INTEGER NOT NULL REFERENCES box_plans (id),
    position        SMALLINT NOT NULL CHECK (position >= 1),
    title           TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    description     TEXT,
    duration_sec    INTEGER CHECK (duration_sec >= 0),
    xp              INTEGER NOT NULL DEFAULT 0 CHECK (xp >= 0),
    video_asset_id  INTEGER REFERENCES video_assets (id),
    status          TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    published_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (box_plan_id, position)
);

CREATE INDEX tutorials_video_asset_id_idx ON tutorials (video_asset_id);

CREATE TABLE tutorial_steps (
    id               SERIAL PRIMARY KEY,
    tutorial_id      INTEGER NOT NULL REFERENCES tutorials (id) ON DELETE CASCADE,
    position         SMALLINT NOT NULL CHECK (position >= 1),
    title            TEXT NOT NULL,
    description      TEXT,
    video_start_sec  INTEGER CHECK (video_start_sec >= 0),
    UNIQUE (tutorial_id, position)
);

CREATE TABLE tutorial_materials (
    id           SERIAL PRIMARY KEY,
    tutorial_id  INTEGER NOT NULL REFERENCES tutorials (id) ON DELETE CASCADE,
    position     SMALLINT NOT NULL CHECK (position >= 1),
    label        TEXT NOT NULL,
    UNIQUE (tutorial_id, position)
);
