-- +goose Up
-- B-27 (O-15, BR-22): đặt hàng NCC. goods_receipts.scan_id thuộc B-23 (0240), không tạo ở đây. Chạy lại an toàn.

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'po_status') THEN
        CREATE TYPE po_status AS ENUM ('DRAFT','SENT','PARTIAL','RECEIVED','CANCELLED');
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS purchase_orders (
    id            BIGSERIAL PRIMARY KEY,
    code          TEXT NOT NULL UNIQUE,
    supplier_id   BIGINT NOT NULL REFERENCES suppliers(id),
    status        po_status NOT NULL DEFAULT 'DRAFT',
    expected_date DATE,
    note          TEXT,
    sent_at       TIMESTAMPTZ,
    created_by    BIGINT NOT NULL REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS purchase_order_items (
    id                BIGSERIAL PRIMARY KEY,
    po_id             BIGINT NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
    product_id        BIGINT NOT NULL REFERENCES products(id),
    unit_id           BIGINT NOT NULL REFERENCES product_units(id),
    qty               INT NOT NULL CHECK (qty > 0),
    base_qty          INT NOT NULL CHECK (base_qty > 0),
    est_unit_cost     BIGINT,
    received_base_qty INT NOT NULL DEFAULT 0 CHECK (received_base_qty >= 0)
);
CREATE INDEX IF NOT EXISTS ix_poi_po ON purchase_order_items(po_id);
CREATE INDEX IF NOT EXISTS ix_poi_product ON purchase_order_items(product_id);
ALTER TABLE goods_receipts      ADD COLUMN IF NOT EXISTS po_id BIGINT REFERENCES purchase_orders(id);
ALTER TABLE goods_receipt_items ADD COLUMN IF NOT EXISTS po_item_id BIGINT REFERENCES purchase_order_items(id);
CREATE INDEX IF NOT EXISTS ix_po_open ON purchase_orders(supplier_id) WHERE status IN ('SENT','PARTIAL');
CREATE INDEX IF NOT EXISTS ix_gr_po ON goods_receipts(po_id) WHERE po_id IS NOT NULL;

-- +goose Down
-- Không hoàn tác (giữ dữ liệu đặt hàng).
SELECT 1;
