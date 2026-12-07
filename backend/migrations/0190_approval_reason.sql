-- +goose Up
-- spec v0.6.1: token duyệt có lý do + người xin; thêm action RETURN_OVER_WINDOW (B-07).
ALTER TABLE approval_tokens ADD COLUMN IF NOT EXISTS reason TEXT;
ALTER TABLE approval_tokens ADD COLUMN IF NOT EXISTS requested_by BIGINT REFERENCES users(id);
ALTER TABLE approval_tokens DROP CONSTRAINT IF EXISTS approval_tokens_action_check;
ALTER TABLE approval_tokens ADD CONSTRAINT approval_tokens_action_check
    CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER','BELOW_COST','RETURN_OVER_WINDOW'));

-- +goose Down
ALTER TABLE approval_tokens DROP CONSTRAINT IF EXISTS approval_tokens_action_check;
ALTER TABLE approval_tokens ADD CONSTRAINT approval_tokens_action_check
    CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER','BELOW_COST'));
ALTER TABLE approval_tokens DROP COLUMN IF EXISTS requested_by;
ALTER TABLE approval_tokens DROP COLUMN IF EXISTS reason;
