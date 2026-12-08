-- +goose Up
-- O-14 (schema.sql): nhóm biến thể (mã cha) + products.group_id/variant_values. Chạy lại an toàn.

CREATE TABLE IF NOT EXISTS product_groups (
    id             BIGSERIAL PRIMARY KEY,
    name           TEXT NOT NULL,
    slug           TEXT NOT NULL UNIQUE,
    brand_id       INT REFERENCES brands(id),
    category_id    INT REFERENCES categories(id),
    description    TEXT,
    images         JSONB NOT NULL DEFAULT '[]',
    attribute_keys TEXT[] NOT NULL DEFAULT '{size}',
    is_web_visible BOOLEAN NOT NULL DEFAULT true,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE products
    ADD COLUMN IF NOT EXISTS group_id       BIGINT REFERENCES product_groups(id),
    ADD COLUMN IF NOT EXISTS variant_values JSONB NOT NULL DEFAULT '{}';

CREATE UNIQUE INDEX IF NOT EXISTS uq_products_variant ON products(group_id, variant_values) WHERE group_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_products_group ON products(group_id) WHERE group_id IS NOT NULL;

-- +goose Down
-- Không hoàn tác (giữ dữ liệu).
SELECT 1;
