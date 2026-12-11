ALTER TABLE orders
    ADD COLUMN amount_cents          INTEGER CHECK (amount_cents IS NULL OR amount_cents >= 0),
    ADD COLUMN currency              TEXT,
    ADD COLUMN shipping_name         TEXT,
    ADD COLUMN shipping_line1        TEXT,
    ADD COLUMN shipping_line2        TEXT,
    ADD COLUMN shipping_postal_code  TEXT,
    ADD COLUMN shipping_city         TEXT,
    ADD COLUMN shipping_state        TEXT,
    ADD COLUMN shipping_country      TEXT;

ALTER TABLE customers
    ADD COLUMN name                  TEXT,
    ADD COLUMN shipping_name         TEXT,
    ADD COLUMN shipping_line1        TEXT,
    ADD COLUMN shipping_line2        TEXT,
    ADD COLUMN shipping_postal_code  TEXT,
    ADD COLUMN shipping_city         TEXT,
    ADD COLUMN shipping_state        TEXT,
    ADD COLUMN shipping_country      TEXT;

CREATE INDEX orders_created_at_idx ON orders (created_at DESC);
