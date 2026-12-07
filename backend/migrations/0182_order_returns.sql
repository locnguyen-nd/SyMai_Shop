-- +goose Up
-- B-07 (spec v0.6.2, schema.sql mục 19): chứng từ trả hàng theo hóa đơn. Chạy lại an toàn.
CREATE TABLE IF NOT EXISTS order_returns (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,
    order_id        BIGINT NOT NULL REFERENCES orders(id),
    refund_method   payment_method NOT NULL,
    refund_amount   BIGINT NOT NULL CHECK (refund_amount >= 0),
    points_reversed INT NOT NULL DEFAULT 0,
    reason          TEXT,
    approved_by     BIGINT REFERENCES users(id),
    created_by      BIGINT NOT NULL REFERENCES users(id),
    shift_id        BIGINT REFERENCES shifts(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_order_returns_order ON order_returns(order_id);

CREATE TABLE IF NOT EXISTS order_return_items (
    return_id     BIGINT NOT NULL REFERENCES order_returns(id) ON DELETE CASCADE,
    order_item_id BIGINT NOT NULL REFERENCES order_items(id),
    qty           INT NOT NULL CHECK (qty > 0),
    base_qty      INT NOT NULL CHECK (base_qty > 0),
    refund_amount BIGINT NOT NULL CHECK (refund_amount >= 0),
    PRIMARY KEY (return_id, order_item_id)
);
CREATE INDEX IF NOT EXISTS ix_order_return_items_item ON order_return_items(order_item_id);

ALTER TABLE orders ADD COLUMN IF NOT EXISTS returned_amount BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE orders DROP COLUMN IF EXISTS returned_amount;
DROP TABLE IF EXISTS order_return_items;
DROP TABLE IF EXISTS order_returns;
