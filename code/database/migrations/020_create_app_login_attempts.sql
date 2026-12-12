CREATE TABLE app_login_attempts (
    id            SERIAL PRIMARY KEY,
    email         TEXT NOT NULL,
    attempted_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX app_login_attempts_email_attempted_at_idx ON app_login_attempts (email, attempted_at);
