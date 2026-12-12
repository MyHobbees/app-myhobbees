ALTER TABLE orders ADD COLUMN label_error TEXT;

COMMENT ON COLUMN orders.label_error IS 'Why the last label purchase attempt failed (shown in the back-office); cleared when a label is stored';
