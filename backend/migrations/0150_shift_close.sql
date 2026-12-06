-- +goose Up
-- B-19 (spec v0.5, O-01/BR-19): chốt ca + sổ quỹ thu chi (cash_entries). Chạy lại an toàn (IF NOT EXISTS / DO block).

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'cash_direction') THEN
        CREATE TYPE cash_direction AS ENUM ('IN','OUT');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'cash_account') THEN
        CREATE TYPE cash_account AS ENUM ('CASH','BANK');
    END IF;
END
$$;
-- +goose StatementEnd

ALTER TABLE shifts ADD COLUMN IF NOT EXISTS cash_count JSONB;
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS variance_reason TEXT;
ALTER TABLE shifts ADD COLUMN IF NOT EXISTS variance BIGINT GENERATED ALWAYS AS (closing_cash - expected_cash) STORED;
-- Mỗi user chỉ 1 ca mở (AC1), chống race ở mức DB.
CREATE UNIQUE INDEX IF NOT EXISTS uq_shifts_one_open_per_user ON shifts(user_id) WHERE closed_at IS NULL;

CREATE TABLE IF NOT EXISTS cash_categories (
    id         SERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    direction  cash_direction NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('RECURRING','VARIABLE')),
    is_opex    BOOLEAN NOT NULL DEFAULT true,
    is_active  BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS recurring_expenses (
    id            SERIAL PRIMARY KEY,
    category_id   INT NOT NULL REFERENCES cash_categories(id),
    name          TEXT NOT NULL,
    amount        BIGINT NOT NULL CHECK (amount > 0),
    account       cash_account NOT NULL DEFAULT 'BANK',
    frequency     TEXT NOT NULL CHECK (frequency IN ('MONTHLY','WEEKLY')),
    day_of_month  SMALLINT CHECK (day_of_month BETWEEN 1 AND 28),
    weekday       SMALLINT CHECK (weekday BETWEEN 0 AND 6),
    auto_post     BOOLEAN NOT NULL DEFAULT false,
    next_run_date DATE NOT NULL,
    is_active     BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE IF NOT EXISTS cash_entries (
    id             BIGSERIAL PRIMARY KEY,
    entry_date     DATE NOT NULL DEFAULT CURRENT_DATE,
    direction      cash_direction NOT NULL,
    category_id    INT NOT NULL REFERENCES cash_categories(id),
    amount         BIGINT NOT NULL CHECK (amount > 0),
    account        cash_account NOT NULL,
    status         TEXT NOT NULL DEFAULT 'POSTED' CHECK (status IN ('POSTED','PENDING','CANCELLED')),
    note           TEXT,
    recurring_id   INT REFERENCES recurring_expenses(id),
    shift_id       BIGINT REFERENCES shifts(id),
    attachment_key TEXT,
    created_by     BIGINT REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (recurring_id, entry_date)
);
CREATE INDEX IF NOT EXISTS ix_cash_entries_date ON cash_entries(entry_date) WHERE status = 'POSTED';
CREATE INDEX IF NOT EXISTS ix_cash_entries_shift ON cash_entries(shift_id) WHERE shift_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_payments_shift ON payments(shift_id) WHERE shift_id IS NOT NULL;

INSERT INTO cash_categories (name, direction, kind, is_opex) VALUES
    ('Chi khác', 'OUT', 'VARIABLE', true),
    ('Thu khác', 'IN', 'VARIABLE', true)
ON CONFLICT (name) DO NOTHING;

-- +goose Down
-- Không hoàn tác (giữ dữ liệu sổ quỹ).
SELECT 1;
