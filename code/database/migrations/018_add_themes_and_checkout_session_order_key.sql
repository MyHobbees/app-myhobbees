ALTER TABLE box_plans DROP CONSTRAINT box_plans_theme_check;
ALTER TABLE box_plans
    ADD CONSTRAINT box_plans_theme_check
    CHECK (theme IN ('crochet', 'tricot', 'broderie', 'macrame', 'couture', 'peinture'));

ALTER TABLE subscriptions DROP CONSTRAINT subscriptions_theme_check;
ALTER TABLE subscriptions
    ADD CONSTRAINT subscriptions_theme_check
    CHECK (theme IS NULL OR theme IN ('crochet', 'tricot', 'broderie', 'macrame', 'couture', 'peinture'));

ALTER TABLE orders
    ADD COLUMN stripe_checkout_session_id TEXT,
    ADD CONSTRAINT orders_stripe_checkout_session_id_key UNIQUE (stripe_checkout_session_id);
