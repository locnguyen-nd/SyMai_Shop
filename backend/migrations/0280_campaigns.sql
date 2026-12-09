-- +goose Up
-- P-03: khung chương trình dùng chung A (Vòng quay, WHEEL) + B (Quay lấy số, NUMBER).
-- campaign_spins tạo sẵn cho A. Chạy lại an toàn (IF NOT EXISTS / DO block).

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'campaign_kind') THEN
        CREATE TYPE campaign_kind AS ENUM ('WHEEL','NUMBER');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'campaign_status') THEN
        CREATE TYPE campaign_status AS ENUM ('DRAFT','ACTIVE','PAUSED','ENDED');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'prize_kind') THEN
        CREATE TYPE prize_kind AS ENUM ('NONE','VOUCHER','POINTS','PHYSICAL');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'prize_state') THEN
        CREATE TYPE prize_state AS ENUM ('WON','PENDING_PICKUP','FULFILLED','EXPIRED','VOID');
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS campaigns (
    id                       BIGSERIAL PRIMARY KEY,
    kind                     campaign_kind NOT NULL,
    status                   campaign_status NOT NULL DEFAULT 'DRAFT',
    name                     TEXT NOT NULL,
    slug                     CITEXT UNIQUE NOT NULL,
    banner_key               TEXT,
    intro                    TEXT,
    rules_text               TEXT NOT NULL DEFAULT '',
    legal_ref                TEXT,
    starts_at                TIMESTAMPTZ NOT NULL,
    ends_at                  TIMESTAMPTZ NOT NULL,
    -- WHEEL
    order_window_hours       INT NOT NULL DEFAULT 24,
    channels                 order_channel[] NOT NULL DEFAULT '{WEB,POS}',
    earn_tiers               JSONB NOT NULL DEFAULT '[{"min_order":0,"spins":1}]',
    max_spins_per_phone      INT NOT NULL DEFAULT 1,
    max_spins_per_phone_day  INT,
    total_budget             BIGINT NOT NULL DEFAULT 0,
    daily_budget             BIGINT,
    spent_budget             BIGINT NOT NULL DEFAULT 0,
    -- NUMBER
    number_min               INT,
    number_max               INT,
    announce_at              TIMESTAMPTZ,
    announced_at             TIMESTAMPTZ,
    pickup_days              INT NOT NULL DEFAULT 30,
    win_message              TEXT,
    lose_message             TEXT,
    require_otp              BOOLEAN NOT NULL DEFAULT FALSE,
    created_by               BIGINT REFERENCES users(id),
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_campaign_time CHECK (ends_at > starts_at),
    CONSTRAINT ck_campaign_number_range CHECK (number_min IS NULL OR number_max IS NULL OR number_min <= number_max)
);
CREATE INDEX IF NOT EXISTS ix_campaigns_status ON campaigns(status, kind);

CREATE TABLE IF NOT EXISTS campaign_prizes (
    id                 BIGSERIAL PRIMARY KEY,
    campaign_id        BIGINT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    kind               prize_kind NOT NULL,
    name               TEXT NOT NULL,
    image_key          TEXT,
    rank               INT,
    weight             INT NOT NULL DEFAULT 0 CHECK (weight >= 0),
    winners            INT NOT NULL DEFAULT 1,
    stock              INT,
    used               INT NOT NULL DEFAULT 0,
    value_vnd          BIGINT NOT NULL DEFAULT 0,
    voucher_kind       discount_kind,
    voucher_value      BIGINT,
    voucher_min_order  BIGINT,
    voucher_valid_days INT,
    points             INT,
    sort_order         INT NOT NULL DEFAULT 0,
    CONSTRAINT ck_prize_stock CHECK (stock IS NULL OR used <= stock)
);
CREATE INDEX IF NOT EXISTS ix_campaign_prizes_campaign ON campaign_prizes(campaign_id, sort_order);

-- A: mỗi lần quay dùng 1 đơn
CREATE TABLE IF NOT EXISTS campaign_spins (
    id                 BIGSERIAL PRIMARY KEY,
    campaign_id        BIGINT NOT NULL REFERENCES campaigns(id),
    phone              TEXT NOT NULL,
    customer_id        BIGINT REFERENCES customers(id),
    order_id           BIGINT NOT NULL REFERENCES orders(id),
    prize_id           BIGINT NOT NULL REFERENCES campaign_prizes(id),
    state              prize_state NOT NULL,
    voucher_id         BIGINT REFERENCES vouchers(id),
    pickup_code        TEXT,
    pickup_expires_at  TIMESTAMPTZ,
    fulfilled_by       BIGINT REFERENCES users(id),
    fulfilled_at       TIMESTAMPTZ,
    ip_hash            TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_spin_order UNIQUE (campaign_id, order_id)
);
CREATE INDEX IF NOT EXISTS ix_spins_phone ON campaign_spins(campaign_id, phone);
CREATE INDEX IF NOT EXISTS ix_spins_pickup_code ON campaign_spins(pickup_code) WHERE pickup_code IS NOT NULL;

-- B: số đã cấp
CREATE TABLE IF NOT EXISTS campaign_numbers (
    id            BIGSERIAL PRIMARY KEY,
    campaign_id   BIGINT NOT NULL REFERENCES campaigns(id),
    number        INT NOT NULL,
    full_name     TEXT NOT NULL,
    phone         TEXT NOT NULL,
    consent_at    TIMESTAMPTZ NOT NULL,
    ip_hash       TEXT,
    prize_id      BIGINT REFERENCES campaign_prizes(id),
    state         prize_state,
    announced_at  TIMESTAMPTZ,
    fulfilled_by  BIGINT REFERENCES users(id),
    fulfilled_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_campaign_number UNIQUE (campaign_id, number),
    CONSTRAINT uq_campaign_phone UNIQUE (campaign_id, phone)
);
CREATE INDEX IF NOT EXISTS ix_campaign_numbers_prize ON campaign_numbers(prize_id) WHERE prize_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_campaign_numbers_pickup ON campaign_numbers(state) WHERE state = 'PENDING_PICKUP';
CREATE INDEX IF NOT EXISTS ix_campaign_numbers_ip ON campaign_numbers(campaign_id, ip_hash);

-- +goose Down
-- Hoàn tác khung chương trình (mất dữ liệu quay số/vòng quay). Enum bỏ sau cùng.
DROP TABLE IF EXISTS campaign_numbers;
DROP TABLE IF EXISTS campaign_spins;
DROP TABLE IF EXISTS campaign_prizes;
DROP TABLE IF EXISTS campaigns;
DROP TYPE IF EXISTS prize_state;
DROP TYPE IF EXISTS prize_kind;
DROP TYPE IF EXISTS campaign_status;
DROP TYPE IF EXISTS campaign_kind;
