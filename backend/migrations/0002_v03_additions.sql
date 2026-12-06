-- +goose Up
-- docs/03-database/schema.sql mục 10–13 (spec v0.3). ALTER TYPE ADD VALUE chạy được trong transaction (PG12+) vì giá trị mới không được dùng trong cùng migration.

-- ---------------------------------------------------------------------
-- 10. Thành viên & tích điểm theo SĐT — v0.3
-- ---------------------------------------------------------------------
CREATE TABLE member_tiers (
    id              SMALLSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,           -- MEMBER, SILVER, GOLD, DIAMOND
    name            TEXT NOT NULL,                  -- Thành viên, Bạc, Vàng, Kim cương
    min_spend_12m   BIGINT NOT NULL DEFAULT 0,      -- ngưỡng chi tiêu 12 tháng
    earn_multiplier NUMERIC(3,2) NOT NULL DEFAULT 1.00 CHECK (earn_multiplier >= 1),
    sort_order      SMALLINT NOT NULL DEFAULT 0
);

ALTER TABLE customers
    ADD COLUMN tier_id SMALLINT REFERENCES member_tiers(id),
    ADD COLUMN spend_12m BIGINT NOT NULL DEFAULT 0,     -- tính lại hằng đêm + khi đơn COMPLETED
    ADD COLUMN points_balance INT NOT NULL DEFAULT 0;   -- cache = SUM(loyalty_ledger), cập nhật cùng TX

CREATE TYPE loyalty_entry_type AS ENUM ('OPENING','EARN','REDEEM','REVERSE','EXPIRE','ADJUST');

CREATE TABLE loyalty_ledger (
    id              BIGSERIAL PRIMARY KEY,
    customer_id     BIGINT NOT NULL REFERENCES customers(id),
    type            loyalty_entry_type NOT NULL,
    points          INT NOT NULL CHECK (points <> 0),   -- + cộng / − trừ
    order_id        BIGINT REFERENCES orders(id),
    expires_at      DATE,                               -- với EARN/OPENING (I-06)
    note            TEXT,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_loyalty_customer ON loyalty_ledger(customer_id, created_at);
CREATE UNIQUE INDEX ux_loyalty_earn_once ON loyalty_ledger(order_id) WHERE type = 'EARN';   -- idempotent tích điểm

ALTER TABLE orders
    ADD COLUMN points_redeemed INT NOT NULL DEFAULT 0 CHECK (points_redeemed >= 0),
    ADD COLUMN points_discount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN points_earned INT NOT NULL DEFAULT 0;

-- ---------------------------------------------------------------------
-- 11. Kiểm kê bằng điện thoại theo lô — v0.3
-- ---------------------------------------------------------------------
CREATE TYPE stocktake_status AS ENUM ('COUNTING','REVIEW','APPLIED','CANCELLED');

CREATE TABLE stocktakes (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,           -- KK2612060001
    name            TEXT NOT NULL,                  -- "Kiểm sữa bột kệ A"
    scope           JSONB NOT NULL DEFAULT '{}',    -- {"category_ids":[1],"brand_ids":[],"all":false}
    status          stocktake_status NOT NULL DEFAULT 'COUNTING',
    uncounted_rule  TEXT NOT NULL DEFAULT 'KEEP' CHECK (uncounted_rule IN ('KEEP','ZERO')),
    snapshot_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    adjustment_id   BIGINT REFERENCES stock_adjustments(id),   -- sinh khi APPLIED
    created_by      BIGINT NOT NULL REFERENCES users(id),
    approved_by     BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    applied_at      TIMESTAMPTZ
);

-- Snapshot tồn từng lô trong phạm vi lúc bắt đầu
CREATE TABLE stocktake_snapshot (
    stocktake_id    BIGINT NOT NULL REFERENCES stocktakes(id) ON DELETE CASCADE,
    batch_id        BIGINT NOT NULL REFERENCES stock_batches(id),
    product_id      BIGINT NOT NULL REFERENCES products(id),
    qty_snapshot    INT NOT NULL,
    PRIMARY KEY (stocktake_id, batch_id)
);

-- Kết quả đếm, cộng dồn theo (phiên, SP, lô, HSD); batch_id NULL = lô mới phát hiện
CREATE TABLE stocktake_counts (
    id              BIGSERIAL PRIMARY KEY,
    stocktake_id    BIGINT NOT NULL REFERENCES stocktakes(id) ON DELETE CASCADE,
    product_id      BIGINT NOT NULL REFERENCES products(id),
    batch_id        BIGINT REFERENCES stock_batches(id),
    batch_code      TEXT NOT NULL,
    expiry_date     DATE,
    counted_qty     INT NOT NULL DEFAULT 0 CHECK (counted_qty >= 0),   -- đơn vị gốc
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (stocktake_id, product_id, batch_code, expiry_date)
);

-- Nhật ký từng lần quét (hoàn tác, truy vết ai đếm)
CREATE TABLE stocktake_scans (
    id              BIGSERIAL PRIMARY KEY,
    count_id        BIGINT NOT NULL REFERENCES stocktake_counts(id) ON DELETE CASCADE,
    unit_id         BIGINT NOT NULL REFERENCES product_units(id),
    qty             INT NOT NULL,                   -- theo unit_id, âm = hoàn tác
    base_qty        INT NOT NULL,
    device_id       TEXT,
    scanned_by      BIGINT NOT NULL REFERENCES users(id),
    client_scan_id  UUID NOT NULL UNIQUE,           -- idempotent khi mạng chập chờn
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Bảng lệch theo lô (BR-16): dự kiến = snapshot + biến động sau snapshot
CREATE VIEW v_stocktake_variance AS
SELECT st.id AS stocktake_id, b.product_id, b.id AS batch_id, b.batch_code, b.expiry_date, b.unit_cost,
       ss.qty_snapshot,
       COALESCE((SELECT SUM(m.qty_delta) FROM stock_movements m
                 WHERE m.batch_id = b.id AND m.created_at > st.snapshot_at), 0) AS moved_since,
       ss.qty_snapshot + COALESCE((SELECT SUM(m.qty_delta) FROM stock_movements m
                 WHERE m.batch_id = b.id AND m.created_at > st.snapshot_at), 0) AS expected_qty,
       c.counted_qty
FROM stocktakes st
JOIN stocktake_snapshot ss ON ss.stocktake_id = st.id
JOIN stock_batches b ON b.id = ss.batch_id
LEFT JOIN stocktake_counts c ON c.stocktake_id = st.id AND c.batch_id = b.id;

-- ---------------------------------------------------------------------
-- 12. Công nợ nhà cung cấp — v0.3
-- ---------------------------------------------------------------------
CREATE TYPE supplier_entry_type AS ENUM ('OPENING','RECEIPT','PAYMENT','RETURN','ADJUST');

CREATE TABLE supplier_payments (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,           -- PC2612060001
    supplier_id     BIGINT NOT NULL REFERENCES suppliers(id),
    method          payment_method NOT NULL CHECK (method <> 'DEBT'),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    receipt_ids     BIGINT[] NOT NULL DEFAULT '{}', -- phiếu nhập được trả (tham khảo)
    note            TEXT,
    created_by      BIGINT NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE supplier_returns (                     -- trả hàng NCC theo lô (K-03)
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,
    supplier_id     BIGINT NOT NULL REFERENCES suppliers(id),
    status          doc_status NOT NULL DEFAULT 'DRAFT',
    total_amount    BIGINT NOT NULL DEFAULT 0,
    reason          TEXT,
    created_by      BIGINT NOT NULL REFERENCES users(id),
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE supplier_return_items (
    id              BIGSERIAL PRIMARY KEY,
    return_id       BIGINT NOT NULL REFERENCES supplier_returns(id) ON DELETE CASCADE,
    batch_id        BIGINT NOT NULL REFERENCES stock_batches(id),
    base_qty        INT NOT NULL CHECK (base_qty > 0),
    unit_cost       BIGINT NOT NULL
);

CREATE TABLE supplier_debt_ledger (                 -- dương = shop nợ NCC thêm, âm = đã trả/giảm
    id              BIGSERIAL PRIMARY KEY,
    supplier_id     BIGINT NOT NULL REFERENCES suppliers(id),
    type            supplier_entry_type NOT NULL,
    amount          BIGINT NOT NULL CHECK (amount <> 0),
    receipt_id      BIGINT REFERENCES goods_receipts(id),
    payment_id      BIGINT REFERENCES supplier_payments(id),
    return_id       BIGINT REFERENCES supplier_returns(id),
    note            TEXT,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_supplier_debt ON supplier_debt_ledger(supplier_id, created_at);

CREATE VIEW v_supplier_debt AS
SELECT supplier_id, SUM(amount) AS balance,
       SUM(amount) FILTER (WHERE type = 'RECEIPT' AND created_at < now() - interval '60 days') AS receipts_over_60d
FROM supplier_debt_ledger GROUP BY supplier_id;

ALTER TYPE movement_type ADD VALUE IF NOT EXISTS 'SUPPLIER_RETURN';

-- ---------------------------------------------------------------------
-- 13. Lãi gộp theo lô — v0.3 (L-01)
-- ---------------------------------------------------------------------
CREATE VIEW v_batch_profit AS
SELECT o.completed_at::date AS day, o.channel, b.id AS batch_id, b.batch_code, b.expiry_date,
       p.id AS product_id, p.name AS product_name, p.brand_id, b.supplier_id, oi.promotion_id,
       (oib.base_qty - oib.returned_qty) AS qty_sold_base,
       -- doanh thu dòng phân bổ theo tỉ lệ base_qty của lô trong dòng
       ROUND(oi.line_total::numeric * (oib.base_qty - oib.returned_qty) / NULLIF(oi.qty * oi.factor, 0))::bigint AS revenue,
       ((oib.base_qty - oib.returned_qty) * oib.unit_cost) AS cogs
FROM order_item_batches oib
JOIN order_items oi ON oi.id = oib.order_item_id
JOIN orders o ON o.id = oi.order_id AND o.status = 'COMPLETED'
JOIN stock_batches b ON b.id = oib.batch_id
JOIN products p ON p.id = oi.product_id;

INSERT INTO member_tiers(code, name, min_spend_12m, earn_multiplier, sort_order) VALUES
  ('MEMBER','Thành viên',0,1.00,0), ('SILVER','Bạc',5000000,1.00,1), ('GOLD','Vàng',15000000,1.20,2), ('DIAMOND','Kim cương',40000000,1.50,3);  -- ngưỡng tạm, chờ chủ shop chốt

-- +goose Down
-- Không hoàn tác ALTER TYPE (Postgres không hỗ trợ DROP VALUE); dùng 0001 down để xóa toàn bộ ở dev.
SELECT 1;
