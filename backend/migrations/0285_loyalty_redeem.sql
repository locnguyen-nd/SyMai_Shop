-- +goose Up
-- Đổi điểm khi đặt đơn (I-03/I-05): ledger REFUND (hoàn điểm đã đổi khi hủy/trả hàng), REDEEM chỉ 1 lần/đơn (BR-14).
-- Chạy lại an toàn. ALTER TYPE ADD VALUE chạy được trong transaction (PG12+) vì giá trị mới không dùng trong cùng migration.
ALTER TYPE loyalty_entry_type ADD VALUE IF NOT EXISTS 'REFUND';
CREATE UNIQUE INDEX IF NOT EXISTS ux_loyalty_redeem_once ON loyalty_ledger(order_id) WHERE type = 'REDEEM';
-- hỗ trợ job hết hạn điểm (quét theo expires_at)
CREATE INDEX IF NOT EXISTS ix_loyalty_expiry ON loyalty_ledger(expires_at) WHERE expires_at IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS ix_loyalty_expiry;
DROP INDEX IF EXISTS ux_loyalty_redeem_once;
