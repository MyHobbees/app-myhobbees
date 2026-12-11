ALTER TABLE app_users ADD COLUMN suspended_until TIMESTAMPTZ;

CREATE TABLE forum_topics (
    id              SERIAL PRIMARY KEY,
    author_id       INTEGER NOT NULL REFERENCES app_users (id),
    title           TEXT NOT NULL,
    body            TEXT NOT NULL,
    box_plan_id     INTEGER REFERENCES box_plans (id),
    status          TEXT NOT NULL DEFAULT 'visible' CHECK (status IN ('visible', 'hidden', 'deleted')),
    is_pinned       BOOLEAN NOT NULL DEFAULT FALSE,
    is_staff        BOOLEAN NOT NULL DEFAULT FALSE,
    likes_count     INTEGER NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    comments_count  INTEGER NOT NULL DEFAULT 0 CHECK (comments_count >= 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX forum_topics_author_id_idx ON forum_topics (author_id);
CREATE INDEX forum_topics_box_plan_id_idx ON forum_topics (box_plan_id);
CREATE INDEX forum_topics_status_created_at_idx ON forum_topics (status, created_at DESC);

CREATE TABLE forum_topic_images (
    id        SERIAL PRIMARY KEY,
    topic_id  INTEGER NOT NULL REFERENCES forum_topics (id) ON DELETE CASCADE,
    s3_key    TEXT NOT NULL,
    position  SMALLINT NOT NULL CHECK (position BETWEEN 1 AND 4),
    UNIQUE (topic_id, position)
);

CREATE TABLE forum_comments (
    id           SERIAL PRIMARY KEY,
    topic_id     INTEGER NOT NULL REFERENCES forum_topics (id) ON DELETE CASCADE,
    author_id    INTEGER NOT NULL REFERENCES app_users (id),
    parent_id    INTEGER,
    body         TEXT NOT NULL,
    image_key    TEXT,
    status       TEXT NOT NULL DEFAULT 'visible' CHECK (status IN ('visible', 'hidden', 'deleted')),
    likes_count  INTEGER NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (id, topic_id),
    FOREIGN KEY (parent_id, topic_id) REFERENCES forum_comments (id, topic_id),
    CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE INDEX forum_comments_topic_id_created_at_idx ON forum_comments (topic_id, created_at);
CREATE INDEX forum_comments_parent_id_idx ON forum_comments (parent_id);
CREATE INDEX forum_comments_author_id_idx ON forum_comments (author_id);

CREATE TABLE forum_likes (
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    target_type  TEXT NOT NULL CHECK (target_type IN ('topic', 'comment')),
    target_id    INTEGER NOT NULL,
    PRIMARY KEY (app_user_id, target_type, target_id)
);

CREATE INDEX forum_likes_target_idx ON forum_likes (target_type, target_id);

CREATE TABLE forum_reports (
    id           SERIAL PRIMARY KEY,
    reporter_id  INTEGER NOT NULL REFERENCES app_users (id),
    target_type  TEXT NOT NULL CHECK (target_type IN ('topic', 'comment')),
    target_id    INTEGER NOT NULL,
    reason       TEXT NOT NULL CHECK (reason IN ('spam', 'inappropriate', 'harassment', 'other')),
    details      TEXT,
    status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'actioned', 'dismissed')),
    handled_by   INTEGER REFERENCES admins (id) ON DELETE SET NULL,
    handled_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (reporter_id, target_type, target_id)
);

CREATE INDEX forum_reports_status_created_at_idx ON forum_reports (status, created_at);
CREATE INDEX forum_reports_target_idx ON forum_reports (target_type, target_id);
CREATE INDEX forum_reports_handled_by_idx ON forum_reports (handled_by);

CREATE TABLE moderation_actions (
    id           SERIAL PRIMARY KEY,
    admin_id     INTEGER REFERENCES admins (id) ON DELETE SET NULL,
    action       TEXT NOT NULL CHECK (action IN ('hide', 'delete', 'restore', 'dismiss_reports', 'suspend', 'unsuspend')),
    target_type  TEXT NOT NULL CHECK (target_type IN ('topic', 'comment', 'user')),
    target_id    INTEGER NOT NULL,
    reason       TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((action IN ('suspend', 'unsuspend')) = (target_type = 'user'))
);

CREATE INDEX moderation_actions_admin_id_idx ON moderation_actions (admin_id);
CREATE INDEX moderation_actions_target_idx ON moderation_actions (target_type, target_id);
