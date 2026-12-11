CREATE TABLE order_items (
    id                SERIAL PRIMARY KEY,
    order_id          INTEGER NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    box_plan_id       INTEGER NOT NULL REFERENCES box_plans (id),
    quantity          INTEGER NOT NULL CHECK (quantity BETWEEN 1 AND 10),
    unit_price_cents  INTEGER NOT NULL CHECK (unit_price_cents >= 0),
    UNIQUE (order_id, box_plan_id)
);

CREATE INDEX order_items_order_id_idx ON order_items (order_id);
CREATE INDEX order_items_box_plan_id_idx ON order_items (box_plan_id);

INSERT INTO order_items (order_id, box_plan_id, quantity, unit_price_cents)
SELECT o.id, o.box_plan_id, 1, COALESCE(o.amount_cents, bp.price_cents)
FROM orders o
JOIN box_plans bp ON bp.id = o.box_plan_id
WHERE o.order_type = 'one_off';
