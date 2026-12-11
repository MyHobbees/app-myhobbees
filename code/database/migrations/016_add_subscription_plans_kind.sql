ALTER TABLE subscription_plans
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'box_app' CHECK (kind IN ('box', 'box_app', 'app_only'));
