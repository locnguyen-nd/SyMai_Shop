-- +goose Up
-- B-20 (spec v0.5, O-04/BR-18): bán dưới giá vốn. Chạy lại an toàn (IF NOT EXISTS / DROP IF EXISTS).
ALTER TABLE orders      ADD COLUMN IF NOT EXISTS approved_by BIGINT REFERENCES users(id);
ALTER TABLE orders      ADD COLUMN IF NOT EXISTS approval_reason TEXT;
ALTER TABLE order_items ADD COLUMN IF NOT EXISTS sold_below_cost BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE approval_tokens DROP CONSTRAINT IF EXISTS approval_tokens_action_check;
ALTER TABLE approval_tokens ADD CONSTRAINT approval_tokens_action_check
    CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER','BELOW_COST'));

-- +goose Down
ALTER TABLE approval_tokens DROP CONSTRAINT IF EXISTS approval_tokens_action_check;
ALTER TABLE approval_tokens ADD CONSTRAINT approval_tokens_action_check
    CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER'));
ALTER TABLE order_items DROP COLUMN IF EXISTS sold_below_cost;
ALTER TABLE orders      DROP COLUMN IF EXISTS approval_reason;
ALTER TABLE orders      DROP COLUMN IF EXISTS approved_by;
