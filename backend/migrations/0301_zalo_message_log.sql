-- +goose Up
-- Nhật ký tin Zalo đã gửi theo đơn để không gửi trùng khi worker retry/chạy lại (kind: created | created_paid | paid).
-- Cài đặt zalo_paid_wait_seconds (mặc định 30) là độ trễ tin "ĐƠN MỚI" của đơn web chuyển khoản; không cần cột mới.
CREATE TABLE IF NOT EXISTS zalo_message_log (
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    kind     TEXT   NOT NULL CHECK (kind IN ('created','created_paid','paid')),
    sent_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (order_id, kind)
);

-- +goose Down
DROP TABLE IF EXISTS zalo_message_log;
