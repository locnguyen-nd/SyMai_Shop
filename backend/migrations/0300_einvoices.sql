-- +goose Up
-- B-31: hóa đơn điện tử (docs/06-integrations/einvoice.md mục 6). Chạy lại an toàn.
-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE einvoice_status AS ENUM ('PENDING','SUBMITTED','ISSUED','FAILED','NEEDS_ACTION','CANCELLED','SKIPPED');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$ BEGIN
    CREATE TYPE einvoice_kind AS ENUM ('ISSUE','REPLACE','ADJUST','CANCEL');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS einvoices (
    id              BIGSERIAL PRIMARY KEY,
    order_id        BIGINT NOT NULL REFERENCES orders(id),
    return_id       BIGINT REFERENCES order_returns(id),
    parent_id       BIGINT REFERENCES einvoices(id),
    kind            einvoice_kind NOT NULL DEFAULT 'ISSUE',
    status          einvoice_status NOT NULL DEFAULT 'PENDING',
    provider        TEXT NOT NULL,
    reference_code  TEXT NOT NULL UNIQUE,
    tracking_code   TEXT,
    provider_state  JSONB NOT NULL DEFAULT '{}',
    template_code   TEXT,
    series          TEXT,
    invoice_no      TEXT,
    lookup_code     TEXT,
    lookup_url      TEXT,
    pdf_url         TEXT,
    xml_url         TEXT,
    total_amount    BIGINT NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    buyer           JSONB NOT NULL DEFAULT '{}',
    reason          TEXT,
    attempts        SMALLINT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT,
    last_error_code TEXT,
    issued_at       TIMESTAMPTZ,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS ux_einvoice_one_issue ON einvoices(order_id) WHERE kind = 'ISSUE' AND status <> 'CANCELLED';
CREATE INDEX IF NOT EXISTS ix_einvoice_due ON einvoices(next_attempt_at) WHERE status IN ('PENDING','SUBMITTED');
CREATE INDEX IF NOT EXISTS ix_einvoice_order ON einvoices(order_id);
CREATE INDEX IF NOT EXISTS ix_einvoice_status ON einvoices(status, created_at DESC);

ALTER TABLE orders ADD COLUMN IF NOT EXISTS einvoice_wanted BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS einvoice_buyer JSONB;
ALTER TABLE customers ADD COLUMN IF NOT EXISTS invoice_info JSONB;

-- +goose Down
ALTER TABLE customers DROP COLUMN IF EXISTS invoice_info;
ALTER TABLE orders DROP COLUMN IF EXISTS einvoice_buyer;
ALTER TABLE orders DROP COLUMN IF EXISTS einvoice_wanted;
DROP TABLE IF EXISTS einvoices;
DROP TYPE IF EXISTS einvoice_kind;
DROP TYPE IF EXISTS einvoice_status;
