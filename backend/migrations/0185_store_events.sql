-- +goose Up
-- B-30 AC5 (spec v0.6.5, schema mục 20): sự kiện funnel storefront ẩn danh, không PII, giữ 90 ngày. Chạy lại an toàn.
CREATE TABLE IF NOT EXISTS store_events (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL CHECK (name IN ('view_item','add_to_cart','begin_checkout','purchase')),
    session_id  TEXT NOT NULL,
    slug        TEXT,
    unit_id     BIGINT,
    value       BIGINT,
    order_code  TEXT,
    utm         JSONB NOT NULL DEFAULT '{}',
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_store_events_time ON store_events(occurred_at, name);

-- +goose Down
DROP TABLE IF EXISTS store_events;
