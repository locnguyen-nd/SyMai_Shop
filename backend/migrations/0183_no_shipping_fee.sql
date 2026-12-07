-- +goose Up
-- B-09 AC7 / BR-25 (spec v0.6.3): shop không thu phí ship. Chuẩn hóa dữ liệu cũ về 0 rồi chặn bằng CHECK. Chạy lại an toàn.
-- +goose StatementBegin
UPDATE orders SET shipping_fee = 0, total = subtotal - discount_amount WHERE shipping_fee <> 0;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'orders_shipping_fee_zero' AND conrelid = 'orders'::regclass) THEN
        ALTER TABLE orders ADD CONSTRAINT orders_shipping_fee_zero CHECK (shipping_fee = 0);
    END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_shipping_fee_zero;
