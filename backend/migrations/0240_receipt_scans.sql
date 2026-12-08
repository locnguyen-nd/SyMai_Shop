-- +goose Up
-- B-23 (O-08, BR-23): chụp phiếu NCC → OCR bằng model AI → phiếu nhập NHÁP. Chạy lại an toàn.

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'scan_status') THEN
        CREATE TYPE scan_status AS ENUM ('PENDING','PROCESSING','DONE','FAILED');
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS receipt_scans (
    id           BIGSERIAL PRIMARY KEY,
    image_keys   TEXT[] NOT NULL,
    supplier_id  BIGINT REFERENCES suppliers(id),
    status       scan_status NOT NULL DEFAULT 'PENDING',
    provider     TEXT,
    model        TEXT,
    raw_result   JSONB,
    error        TEXT,
    attempts     INT NOT NULL DEFAULT 0,
    receipt_id   BIGINT REFERENCES goods_receipts(id),
    created_by   BIGINT NOT NULL REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE receipt_scans ADD COLUMN IF NOT EXISTS attempts INT NOT NULL DEFAULT 0;
ALTER TABLE receipt_scans ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS ix_receipt_scans_status ON receipt_scans(status, id);
CREATE INDEX IF NOT EXISTS ix_receipt_scans_created ON receipt_scans(created_at);

CREATE TABLE IF NOT EXISTS receipt_scan_lines (
    id           BIGSERIAL PRIMARY KEY,
    scan_id      BIGINT NOT NULL REFERENCES receipt_scans(id) ON DELETE CASCADE,
    line_no      INT NOT NULL,
    raw_name     TEXT NOT NULL,
    qty          NUMERIC(12,2),
    unit_text    TEXT,
    unit_cost    BIGINT,
    batch_code   TEXT,
    expiry_date  DATE,
    product_id   BIGINT REFERENCES products(id),
    unit_id      BIGINT REFERENCES product_units(id),
    match_score  REAL,
    status       TEXT NOT NULL DEFAULT 'UNMATCHED' CHECK (status IN ('MATCHED','UNMATCHED','CONFIRMED','SKIPPED')),
    UNIQUE (scan_id, line_no)
);
ALTER TABLE receipt_scan_lines ADD COLUMN IF NOT EXISTS barcode  TEXT;
ALTER TABLE receipt_scan_lines ADD COLUMN IF NOT EXISTS warnings TEXT[] NOT NULL DEFAULT '{}';

ALTER TABLE goods_receipts ADD COLUMN IF NOT EXISTS scan_id BIGINT REFERENCES receipt_scans(id);

-- Nhật ký mỗi lần gọi AI để theo dõi chi phí (AC7).
CREATE TABLE IF NOT EXISTS ocr_calls (
    id          BIGSERIAL PRIMARY KEY,
    scan_id     BIGINT REFERENCES receipt_scans(id) ON DELETE SET NULL,
    provider    TEXT NOT NULL,
    model       TEXT NOT NULL,
    tokens_in   INT,
    tokens_out  INT,
    duration_ms INT NOT NULL,
    ok          BOOLEAN NOT NULL,
    error       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ix_ocr_calls_created ON ocr_calls(created_at);

-- O-07: gợi ý đơn vị/giá/HSD theo lần nhập gần nhất (SP + NCC); dùng cho khớp dòng OCR.
CREATE OR REPLACE VIEW v_last_receipt_item AS
SELECT DISTINCT ON (gri.product_id, gr.supplier_id)
       gri.product_id, gr.supplier_id, gri.unit_id, gri.qty, gri.unit_cost, gri.batch_code, gri.expiry_date,
       (gri.expiry_date - gr.completed_at::date) AS shelf_days,
       gr.completed_at
FROM goods_receipt_items gri
JOIN goods_receipts gr ON gr.id = gri.receipt_id AND gr.status = 'COMPLETED'
ORDER BY gri.product_id, gr.supplier_id, gr.completed_at DESC;

-- +goose Down
-- Không hoàn tác (giữ dữ liệu OCR).
SELECT 1;
