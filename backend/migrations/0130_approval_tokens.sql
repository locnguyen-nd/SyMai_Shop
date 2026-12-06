-- +goose Up
-- Token duyệt 1 lần (giảm giá vượt quyền, vượt hạn mức nợ) — dùng bởi POST /pos/orders (B-05).
-- Chỉ lưu sha256(token); phát hành bởi POST /auth/verify-pin (hoặc order.IssueApproval).
CREATE TABLE IF NOT EXISTS approval_tokens (
    token_hash   TEXT PRIMARY KEY,
    action       TEXT NOT NULL CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER')),
    approver_id  BIGINT NOT NULL REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS ix_approval_tokens_expires ON approval_tokens(expires_at);

-- +goose Down
DROP TABLE IF EXISTS approval_tokens;
