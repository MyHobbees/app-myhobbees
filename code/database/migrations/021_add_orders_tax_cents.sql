ALTER TABLE orders
    ADD COLUMN tax_cents INTEGER CHECK (tax_cents IS NULL OR tax_cents >= 0);
