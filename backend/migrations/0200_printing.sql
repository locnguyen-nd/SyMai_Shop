-- +goose Up
-- B-17 (spec v0.6.2, schema.sql mục 14): in hóa đơn, hàng đợi print_jobs, Print Agent. Chạy lại an toàn.

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'printer_kind') THEN
        CREATE TYPE printer_kind AS ENUM ('NETWORK_AGENT','BLUETOOTH_WEB','BLUETOOTH_RAWBT','BROWSER');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'print_doc_type') THEN
        CREATE TYPE print_doc_type AS ENUM ('RECEIPT','PACKING_SLIP','SHELF_LABEL','DAILY_REPORT');
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'print_job_status') THEN
        CREATE TYPE print_job_status AS ENUM ('QUEUED','CLAIMED','PRINTED','FAILED','CANCELLED');
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS print_agents (
    id           SERIAL PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL,
    last_seen_at TIMESTAMPTZ,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Bổ sung so với schema.sql: tra agent theo hash token ở mỗi request nên cần unique index.
CREATE UNIQUE INDEX IF NOT EXISTS uq_print_agents_token ON print_agents(token_hash);

CREATE TABLE IF NOT EXISTS printers (
    id         SERIAL PRIMARY KEY,
    name       TEXT NOT NULL,
    kind       printer_kind NOT NULL,
    paper_mm   SMALLINT NOT NULL DEFAULT 80 CHECK (paper_mm IN (58,80)),
    host       INET,
    port       INT NOT NULL DEFAULT 9100,
    agent_id   INT REFERENCES print_agents(id),
    ble_name   TEXT,
    auto_print print_doc_type[] NOT NULL DEFAULT '{}',
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    is_active  BOOLEAN NOT NULL DEFAULT TRUE,
    CHECK (kind <> 'NETWORK_AGENT' OR (host IS NOT NULL AND agent_id IS NOT NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_printers_default ON printers((true)) WHERE is_default AND is_active;

CREATE TABLE IF NOT EXISTS print_jobs (
    id         BIGSERIAL PRIMARY KEY,
    printer_id INT NOT NULL REFERENCES printers(id),
    doc_type   print_doc_type NOT NULL,
    ref_type   TEXT,
    ref_id     BIGINT,
    payload    BYTEA NOT NULL,
    status     print_job_status NOT NULL DEFAULT 'QUEUED',
    attempts   INT NOT NULL DEFAULT 0,
    error      TEXT,
    idem_key   UUID UNIQUE,
    created_by INT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_at TIMESTAMPTZ,
    printed_at TIMESTAMPTZ
);
-- Bổ sung so với schema.sql: thời điểm sớm nhất được claim lại (backoff 5s/15s/60s).
ALTER TABLE print_jobs ADD COLUMN IF NOT EXISTS available_at TIMESTAMPTZ NOT NULL DEFAULT now();
CREATE INDEX IF NOT EXISTS idx_print_jobs_queue ON print_jobs(printer_id, id) WHERE status IN ('QUEUED','CLAIMED');

-- +goose Down
DROP TABLE IF EXISTS print_jobs;
DROP TABLE IF EXISTS printers;
DROP TABLE IF EXISTS print_agents;
DROP TYPE IF EXISTS print_job_status;
DROP TYPE IF EXISTS print_doc_type;
DROP TYPE IF EXISTS printer_kind;
