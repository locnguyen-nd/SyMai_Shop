-- +goose Up
-- B-18 (O-09, O-17): thiết bị tin cậy cho đăng nhập PIN + ngưỡng nghiệp vụ mặc định trong settings.
CREATE TABLE IF NOT EXISTS user_devices (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT NOT NULL,
    token_hash    TEXT NOT NULL UNIQUE,
    registered_by BIGINT NOT NULL REFERENCES users(id),
    last_used_at  TIMESTAMPTZ,
    is_active     BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO settings (key, value) VALUES
    ('staff_max_discount_pct', '5'::jsonb),
    ('return_window_days',     '30'::jsonb),
    ('pin_max_attempts',       '5'::jsonb),
    ('pin_lock_minutes',       '15'::jsonb)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS user_devices;
