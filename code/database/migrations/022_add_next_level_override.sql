ALTER TABLE subscriptions
    ADD COLUMN next_level_override SMALLINT CHECK (next_level_override IS NULL OR next_level_override BETWEEN 1 AND 3);
