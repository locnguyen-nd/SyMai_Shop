-- +goose Up
-- P-04: chương trình A "Vòng quay may mắn" (WHEEL). Chạy lại an toàn.
--  * vouchers.allowed_phone: voucher quà tặng chỉ dùng được với đúng SĐT (NULL = không giới hạn).
--  * campaign_spins.spin_no: một đơn có thể cho nhiều lượt theo bậc earn_tiers -> UNIQUE(campaign_id, order_id, spin_no).
--  * campaign_spins.points_granted: số điểm đã cộng khi trúng giải POINTS.
--  * mã nhận hiện vật duy nhất.

ALTER TABLE vouchers ADD COLUMN IF NOT EXISTS allowed_phone TEXT;
CREATE INDEX IF NOT EXISTS ix_vouchers_allowed_phone ON vouchers(allowed_phone) WHERE allowed_phone IS NOT NULL;

ALTER TABLE campaign_spins ADD COLUMN IF NOT EXISTS spin_no INT NOT NULL DEFAULT 1;
ALTER TABLE campaign_spins ADD COLUMN IF NOT EXISTS points_granted INT;
ALTER TABLE campaign_spins DROP CONSTRAINT IF EXISTS uq_spin_order;
CREATE UNIQUE INDEX IF NOT EXISTS ux_spin_order_no ON campaign_spins(campaign_id, order_id, spin_no);

DROP INDEX IF EXISTS ix_spins_pickup_code;
CREATE UNIQUE INDEX IF NOT EXISTS ux_spins_pickup_code ON campaign_spins(pickup_code) WHERE pickup_code IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_spins_created ON campaign_spins(campaign_id, created_at);

-- +goose Down
-- Hoàn tác: lượt quay thứ 2 trở đi của cùng đơn bị xóa (mất dữ liệu) để khôi phục UNIQUE(campaign_id, order_id).
DROP INDEX IF EXISTS ix_spins_created;
DROP INDEX IF EXISTS ux_spins_pickup_code;
CREATE INDEX IF NOT EXISTS ix_spins_pickup_code ON campaign_spins(pickup_code) WHERE pickup_code IS NOT NULL;
DROP INDEX IF EXISTS ux_spin_order_no;
DELETE FROM campaign_spins WHERE spin_no > 1;
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'uq_spin_order') THEN
        ALTER TABLE campaign_spins ADD CONSTRAINT uq_spin_order UNIQUE (campaign_id, order_id);
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE campaign_spins DROP COLUMN IF EXISTS points_granted;
ALTER TABLE campaign_spins DROP COLUMN IF EXISTS spin_no;
DROP INDEX IF EXISTS ix_vouchers_allowed_phone;
ALTER TABLE vouchers DROP COLUMN IF EXISTS allowed_phone;
