-- +goose Up
-- TASK-P-01 (spec v0.7.0): chương trình C "Tặng quà khi mua". Chạy lại an toàn (IF NOT EXISTS / guard).

-- 1. promotions: điều kiện theo giá trị đơn, nhân bội, quota quà, hành vi khi hết quà, cộng dồn
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS min_order_amount BIGINT NOT NULL DEFAULT 0 CHECK (min_order_amount >= 0);
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS repeatable BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS max_repeat INT NOT NULL DEFAULT 1 CHECK (max_repeat >= 1);
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS gift_quota INT CHECK (gift_quota IS NULL OR gift_quota >= 0);
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS gift_given INT NOT NULL DEFAULT 0 CHECK (gift_given >= 0);
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS on_gift_out TEXT NOT NULL DEFAULT 'SKIP' CHECK (on_gift_out IN ('SKIP','BLOCK'));
ALTER TABLE promotions ADD COLUMN IF NOT EXISTS stackable BOOLEAN NOT NULL DEFAULT FALSE;

-- 2. điều kiện mua (AND) và quà
CREATE TABLE IF NOT EXISTS promotion_buy_conditions (
    id           BIGSERIAL PRIMARY KEY,
    promotion_id BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    unit_id      BIGINT NOT NULL REFERENCES product_units(id),
    min_qty      INT NOT NULL CHECK (min_qty > 0),
    UNIQUE (promotion_id, unit_id)
);
CREATE INDEX IF NOT EXISTS ix_promo_buy_unit ON promotion_buy_conditions(unit_id);

CREATE TABLE IF NOT EXISTS promotion_gifts (
    id           BIGSERIAL PRIMARY KEY,
    promotion_id BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    unit_id      BIGINT NOT NULL REFERENCES product_units(id),
    qty          INT NOT NULL CHECK (qty > 0),
    UNIQUE (promotion_id, unit_id)
);
CREATE INDEX IF NOT EXISTS ix_promo_gift_unit ON promotion_gifts(unit_id);

-- 3. sản phẩm: cờ ND100 và hàng quà không bán lẻ
ALTER TABLE products ADD COLUMN IF NOT EXISTS promo_excluded BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE products ADD COLUMN IF NOT EXISTS is_gift_only BOOLEAN NOT NULL DEFAULT FALSE;

-- 4. dòng đơn thuộc KM nào (đã có từ 0001, giữ để an toàn) + tiền trừ quà không trả khi trả hàng
ALTER TABLE order_items ADD COLUMN IF NOT EXISTS promotion_id BIGINT REFERENCES promotions(id);
ALTER TABLE order_items ADD COLUMN IF NOT EXISTS is_gift BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX IF NOT EXISTS ix_order_items_promotion ON order_items(promotion_id) WHERE promotion_id IS NOT NULL;
ALTER TABLE order_returns ADD COLUMN IF NOT EXISTS gift_deduction BIGINT NOT NULL DEFAULT 0 CHECK (gift_deduction >= 0);

-- 5. token duyệt bỏ/đổi quà tại POS
ALTER TABLE approval_tokens DROP CONSTRAINT IF EXISTS approval_tokens_action_check;
ALTER TABLE approval_tokens ADD CONSTRAINT approval_tokens_action_check
    CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER','BELOW_COST','RETURN_OVER_WINDOW','GIFT_REMOVE'));

-- 6. chuyển promotion_items.gift_* cũ sang 2 bảng mới (mua 1 đơn vị, tặng gift_qty).
-- KM GIFT cũ có nhiều dòng quà: dòng đầu giữ KM gốc, mỗi dòng sau tách thành KM riêng (slug có hậu tố) để giữ nghĩa "mua A tặng X, mua B tặng Y".
-- Chỉ xử lý KM chưa có điều kiện mới nên chạy lại không nhân đôi.
-- +goose StatementBegin
DO $$
DECLARE
    pr RECORD;
    it RECORD;
    n  INT;
    new_id BIGINT;
BEGIN
    FOR pr IN
        SELECT p.id FROM promotions p
         WHERE p.type = 'GIFT'
           AND NOT EXISTS (SELECT 1 FROM promotion_buy_conditions c WHERE c.promotion_id = p.id)
           AND EXISTS (SELECT 1 FROM promotion_items i WHERE i.promotion_id = p.id AND i.gift_unit_id IS NOT NULL AND i.gift_qty IS NOT NULL)
         ORDER BY p.id
    LOOP
        n := 0;
        FOR it IN
            SELECT i.id, i.unit_id, i.gift_unit_id, i.gift_qty FROM promotion_items i
             WHERE i.promotion_id = pr.id AND i.gift_unit_id IS NOT NULL AND i.gift_qty IS NOT NULL
             ORDER BY i.id
        LOOP
            n := n + 1;
            IF n = 1 THEN
                new_id := pr.id;
            ELSE
                INSERT INTO promotions (slug, name, type, description, cover_key, channels, starts_at, ends_at, priority, is_active, created_by)
                SELECT slug || '-' || it.id, name, type, description, cover_key, channels, starts_at, ends_at, priority, is_active, created_by
                  FROM promotions WHERE id = pr.id
                RETURNING id INTO new_id;
            END IF;
            INSERT INTO promotion_buy_conditions (promotion_id, unit_id, min_qty) VALUES (new_id, it.unit_id, 1) ON CONFLICT DO NOTHING;
            INSERT INTO promotion_gifts (promotion_id, unit_id, qty) VALUES (new_id, it.gift_unit_id, it.gift_qty) ON CONFLICT DO NOTHING;
        END LOOP;
    END LOOP;
END $$;
-- +goose StatementEnd

COMMENT ON COLUMN promotion_items.gift_unit_id IS 'DEPRECATED từ v0.7.0: dùng promotion_gifts';
COMMENT ON COLUMN promotion_items.gift_qty IS 'DEPRECATED từ v0.7.0: dùng promotion_gifts';

-- +goose Down
ALTER TABLE approval_tokens DROP CONSTRAINT IF EXISTS approval_tokens_action_check;
ALTER TABLE approval_tokens ADD CONSTRAINT approval_tokens_action_check
    CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER','BELOW_COST','RETURN_OVER_WINDOW'));
ALTER TABLE order_returns DROP COLUMN IF EXISTS gift_deduction;
DROP INDEX IF EXISTS ix_order_items_promotion;
ALTER TABLE products DROP COLUMN IF EXISTS is_gift_only;
ALTER TABLE products DROP COLUMN IF EXISTS promo_excluded;
DROP TABLE IF EXISTS promotion_gifts;
DROP TABLE IF EXISTS promotion_buy_conditions;
ALTER TABLE promotions DROP COLUMN IF EXISTS stackable;
ALTER TABLE promotions DROP COLUMN IF EXISTS on_gift_out;
ALTER TABLE promotions DROP COLUMN IF EXISTS gift_given;
ALTER TABLE promotions DROP COLUMN IF EXISTS gift_quota;
ALTER TABLE promotions DROP COLUMN IF EXISTS max_repeat;
ALTER TABLE promotions DROP COLUMN IF EXISTS repeatable;
ALTER TABLE promotions DROP COLUMN IF EXISTS min_order_amount;
