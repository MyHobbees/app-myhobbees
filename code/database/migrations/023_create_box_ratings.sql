CREATE TABLE box_ratings (
    app_user_id  INTEGER NOT NULL REFERENCES app_users (id) ON DELETE CASCADE,
    box_plan_id  INTEGER NOT NULL REFERENCES box_plans (id) ON DELETE CASCADE,
    stars        SMALLINT NOT NULL CHECK (stars BETWEEN 1 AND 5),
    comment      TEXT CHECK (comment IS NULL OR char_length(comment) <= 2000),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (app_user_id, box_plan_id)
);

CREATE INDEX box_ratings_box_plan_id_idx ON box_ratings (box_plan_id);
