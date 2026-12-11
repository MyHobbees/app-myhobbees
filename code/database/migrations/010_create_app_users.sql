CREATE TABLE app_users (
    id              SERIAL PRIMARY KEY,
    customer_id     INTEGER NOT NULL UNIQUE REFERENCES customers(id),
    email           TEXT NOT NULL,
    password_hash   TEXT,
    display_name    TEXT NOT NULL,
    username        TEXT NOT NULL UNIQUE,
    avatar_key      TEXT,
    status          TEXT NOT NULL DEFAULT 'pending_activation'
                    CHECK (status IN ('pending_activation', 'active', 'disabled')),
    activated_at    TIMESTAMPTZ,
    last_login_at   TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX app_users_email_lower_key ON app_users (LOWER(email));

CREATE TABLE app_user_tokens (
    id           SERIAL PRIMARY KEY,
    app_user_id  INTEGER NOT NULL REFERENCES app_users(id) ON DELETE CASCADE,
    purpose      TEXT NOT NULL CHECK (purpose IN ('activation', 'password_reset')),
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TIMESTAMPTZ NOT NULL,
    consumed_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX app_user_tokens_app_user_id_idx ON app_user_tokens (app_user_id);
