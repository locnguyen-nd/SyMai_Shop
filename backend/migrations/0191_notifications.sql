-- +goose Up
-- I-02: thông báo Zalo Bot / Web Push / SSE (schema.sql mục 18, v0.6.2).
-- Số 0191 vì 0190 đã dùng cho 0190_approval_reason.sql. Chạy lại an toàn.

CREATE TABLE IF NOT EXISTS push_subscriptions (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint     TEXT NOT NULL UNIQUE,
    p256dh       TEXT NOT NULL,
    auth         TEXT NOT NULL,
    user_agent   TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_ok_at   TIMESTAMPTZ,
    failed_count SMALLINT NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS ix_push_user ON push_subscriptions(user_id);

CREATE TABLE IF NOT EXISTS messenger_threads (
    psid                 TEXT PRIMARY KEY,
    customer_id          BIGINT REFERENCES customers(id),
    last_user_message_at TIMESTAMPTZ NOT NULL,
    last_ref             TEXT
);

ALTER TABLE outbox_events ADD COLUMN IF NOT EXISTS processing_at TIMESTAMPTZ;

-- outbox_events.channel là TEXT tự do (zalo_bot|webpush|sse|messenger|zalo_oa|zns|...): đã chấp nhận mọi giá trị,
-- không thêm CHECK để module khác (site.rebuild...) không bị chặn; kênh lạ -> dispatcher đánh DEAD.

CREATE INDEX IF NOT EXISTS ix_outbox_processing ON outbox_events(processing_at) WHERE status = 'PROCESSING';
CREATE INDEX IF NOT EXISTS ix_outbox_status ON outbox_events(status, id);

-- Đánh thức dispatcher (LISTEN outbox) khi có event mới; NOTIFY gửi lúc COMMIT.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION outbox_notify() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('outbox', '');
    RETURN NULL;
END $$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trg_outbox_notify ON outbox_events;
CREATE TRIGGER trg_outbox_notify AFTER INSERT ON outbox_events
    FOR EACH STATEMENT EXECUTE FUNCTION outbox_notify();

-- +goose Down
DROP TRIGGER IF EXISTS trg_outbox_notify ON outbox_events;
DROP FUNCTION IF EXISTS outbox_notify();
DROP TABLE IF EXISTS messenger_threads;
DROP TABLE IF EXISTS push_subscriptions;
