-- +goose Up
-- B-08b (spec v0.6.1, BR-08): mã tham chiếu đơn cấp trước cho VietQR (POST /pos/vietqr) và dùng làm orders.code khi checkout.
CREATE TABLE IF NOT EXISTS order_refs (
    code       TEXT PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id),
    amount     BIGINT NOT NULL CHECK (amount > 0),
    expires_at TIMESTAMPTZ NOT NULL,
    order_id   BIGINT REFERENCES orders(id),
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_order_refs_expires ON order_refs(expires_at) WHERE used_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS order_refs;
