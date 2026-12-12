-- =====================================================================
-- Sỹ Mai Shop — PostgreSQL 16 schema
-- Spec version: v0.7.2 (2026-12-08) — agent: plan (đồng bộ migration 0250/0260/0280 lô 6)
-- Quy ước: tiền = BIGINT (VND), số lượng tồn = INT theo ĐƠN VỊ GỐC,
--          thời gian = timestamptz (UTC), ngày HSD = date.
-- Changelog:
--   v0.1  Khởi tạo.
--   v0.2  Thêm phân hệ Marketing & nội dung (mục 9): banners, promotions, vouchers, posts, pages;
--         orders/order_items thêm cột voucher/promotion.
--   v0.3  Mục 10–13: thành viên & tích điểm, kiểm kê mobile theo lô, công nợ NCC, view lãi gộp theo lô.
--         Chỉ THÊM bảng/cột/view, không đổi bảng cũ → đặt ở migration 0002+.
--   v0.7.0 Mục 21: chương trình khuyến mại may rủi (campaigns, campaign_prizes, campaign_spins, campaign_numbers) — migration 0280.
--   v0.7.1 Mục 21: vòng quay A: campaign_spins.spin_no (nhiều lượt/đơn), points_granted, pickup_code duy nhất, vouchers.allowed_phone — migration 0281.
--   v0.7.0 (C) Mục 21b: chương trình C "Tặng quà khi mua" (promotions mở rộng, promotion_buy_conditions, promotion_gifts, products.promo_excluded/is_gift_only,
--         order_returns.gift_deduction, approval GIFT_REMOVE). Migration 0270_gift_promotions.sql; promotion_items.gift_* deprecated.
--   v0.7.1 Đồng bộ code lô 6: v_batch_profit.day tính theo ngày Việt Nam ((completed_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date) — migration 0260_batch_profit_vn_day.sql
--         (cột/kiểu giữ nguyên nên v_net_profit_month vẫn dùng được). product_groups/products.group_id/variant_values đã khớp migration 0250_product_groups.sql (không đổi schema).
--         Ghi chú: vouchers.usage_limit hiển thị ở API là `total_limit`; promotion_items.per_order_limit lưu `per_customer_limit` của flash sale. Số migration kế: 0290+.
--   v0.7.2 Đồng bộ migration 0285_loyalty_redeem.sql: loyalty_entry_type thêm REFUND, ux_loyalty_redeem_once, ix_loyalty_expiry. API 0.7.2 không đổi schema DB (post_categories/posts đã có từ 0001).
--   v0.8.1 zalo_message_log (chống gửi trùng tin Zalo theo đơn; kind created|created_paid|paid) + settings zalo_paid_wait_seconds. Migration 0301_zalo_message_log.sql.
--   v0.8.0 Hóa đơn điện tử: einvoices, orders.einvoice_wanted/einvoice_buyer, customers.invoice_info; settings einvoice_*, cờ einvoice. Migration 0300_einvoices.sql.
-- =====================================================================

CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;

-- unaccent không IMMUTABLE → bọc lại để dùng trong index / generated column
CREATE OR REPLACE FUNCTION f_unaccent(text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT AS
$$ SELECT lower(public.unaccent('public.unaccent'::regdictionary, $1)) $$;

-- ---------------------------------------------------------------------
-- 1. Người dùng & phân quyền
-- ---------------------------------------------------------------------
CREATE TYPE user_role AS ENUM ('OWNER','STAFF');   -- v0.5 (O-16): chỉ 2 vai trò; duyệt vượt quyền bằng PIN của OWNER

CREATE TABLE users (
    id              BIGSERIAL PRIMARY KEY,
    username        CITEXT NOT NULL UNIQUE,
    full_name       TEXT   NOT NULL,
    phone           TEXT,
    password_hash   TEXT   NOT NULL,
    pin_hash        TEXT,                          -- PIN 4–6 số: đăng nhập nhanh trên thiết bị tin cậy (O-09) + duyệt vượt quyền (OWNER)
    pin_failed_count SMALLINT NOT NULL DEFAULT 0,
    pin_locked_until TIMESTAMPTZ,                  -- sai 5 lần → khóa 15 phút
    default_screen  TEXT NOT NULL DEFAULT 'HOME' CHECK (default_screen IN ('HOME','POS','RECEIVE','STOCKTAKE','WEB_ORDERS','DASHBOARD')),  -- O-05
    role            user_role NOT NULL,
    max_discount_pct SMALLINT NOT NULL DEFAULT 0 CHECK (max_discount_pct BETWEEN 0 AND 100),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id              UUID PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id),
    refresh_hash    TEXT NOT NULL,
    user_agent      TEXT,
    ip              INET,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_sessions_user ON sessions(user_id) WHERE revoked_at IS NULL;

CREATE TABLE settings (                             -- cấu hình key-value (thông tin shop, ngân hàng, bật ZNS…)
    key             TEXT PRIMARY KEY,
    value           JSONB NOT NULL,
    updated_by      BIGINT REFERENCES users(id),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------
-- 2. Danh mục sản phẩm
-- ---------------------------------------------------------------------
CREATE TABLE warehouses (
    id              SMALLSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL
);

CREATE TABLE brands (
    id              SERIAL PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    slug            TEXT NOT NULL UNIQUE,
    logo_url        TEXT,
    sort_order      INT NOT NULL DEFAULT 0
);

CREATE TABLE categories (                           -- Sữa bột, Sữa nước, Bỉm/Tã, Ăn dặm, Phụ kiện …
    id              SERIAL PRIMARY KEY,
    parent_id       INT REFERENCES categories(id),
    name            TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    sort_order      INT NOT NULL DEFAULT 0
);

CREATE TYPE age_range AS ENUM ('0_6M','6_12M','1_3Y','3Y_PLUS','ALL');

CREATE TABLE products (
    id              BIGSERIAL PRIMARY KEY,
    sku             TEXT NOT NULL UNIQUE,           -- mã hàng (giữ mã KiotViet)
    name            TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    brand_id        INT REFERENCES brands(id),
    category_id     INT REFERENCES categories(id),
    age_ranges      age_range[] NOT NULL DEFAULT '{}',
    size_label      TEXT,                           -- NB, S, M, L, XL, XXL, 800g, 900g
    base_unit_name  TEXT NOT NULL,                  -- Lon / Bịch / Hộp
    attributes      JSONB NOT NULL DEFAULT '{}',    -- thuộc tính tự do
    description     TEXT,
    images          JSONB NOT NULL DEFAULT '[]',    -- [{"key":"p/123/a.webp","w":1200}]
    tags            TEXT[] NOT NULL DEFAULT '{}',   -- FAR_EXPIRY, GIFT, CASE_SAVING (nhãn nổi bật)
    min_stock       INT NOT NULL DEFAULT 0,         -- ngưỡng cảnh báo (đơn vị gốc)
    track_expiry    BOOLEAN NOT NULL DEFAULT TRUE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    is_web_visible  BOOLEAN NOT NULL DEFAULT TRUE,
    kv_product_id   TEXT,                           -- id nguồn KiotViet (truy vết migrate)
    search_text     TEXT GENERATED ALWAYS AS (f_unaccent(coalesce(name,'') || ' ' || sku || ' ' || coalesce(size_label,''))) STORED,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_products_search_trgm ON products USING gin (search_text gin_trgm_ops);
CREATE INDEX ix_products_brand ON products(brand_id);
CREATE INDEX ix_products_category ON products(category_id);
CREATE INDEX ix_products_age ON products USING gin (age_ranges);

-- Đơn vị bán: luôn có 1 dòng factor=1 là đơn vị gốc
CREATE TABLE product_units (
    id              BIGSERIAL PRIMARY KEY,
    product_id      BIGINT NOT NULL REFERENCES products(id),
    name            TEXT NOT NULL,                  -- Lon, Thùng, Lốc, Combo 2
    factor          INT NOT NULL CHECK (factor > 0),-- số đơn vị gốc
    is_base         BOOLEAN NOT NULL DEFAULT FALSE,
    price           BIGINT NOT NULL CHECK (price >= 0),          -- giá bán POS
    web_price       BIGINT CHECK (web_price >= 0),               -- NULL = dùng price
    compare_at_price BIGINT,                                     -- giá gạch trên web
    is_sellable     BOOLEAN NOT NULL DEFAULT TRUE,
    is_web_visible  BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order      INT NOT NULL DEFAULT 0,
    UNIQUE (product_id, name),
    CHECK (NOT is_base OR factor = 1)
);
CREATE UNIQUE INDEX ux_product_units_base ON product_units(product_id) WHERE is_base;

CREATE TABLE barcodes (                             -- 1 đơn vị có thể có nhiều mã vạch
    code            TEXT PRIMARY KEY,
    unit_id         BIGINT NOT NULL REFERENCES product_units(id)
);
CREATE INDEX ix_barcodes_unit ON barcodes(unit_id);

-- ---------------------------------------------------------------------
-- 3. Kho: lô, hạn dùng, chứng từ
-- ---------------------------------------------------------------------
CREATE TABLE suppliers (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT UNIQUE,
    name            TEXT NOT NULL,
    phone           TEXT,
    address         TEXT,
    note            TEXT,
    kv_supplier_id  TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT true,  -- xóa mềm (migration 0290)
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE stock_batches (
    id              BIGSERIAL PRIMARY KEY,
    warehouse_id    SMALLINT NOT NULL DEFAULT 1 REFERENCES warehouses(id),
    product_id      BIGINT NOT NULL REFERENCES products(id),
    batch_code      TEXT NOT NULL,                  -- số lô; 'NOLOT' nếu SP không có lô
    expiry_date     DATE,                           -- NULL nếu track_expiry = false
    unit_cost       BIGINT NOT NULL DEFAULT 0,      -- giá vốn / 1 đơn vị gốc
    qty_received    INT NOT NULL DEFAULT 0,
    qty_on_hand     INT NOT NULL CHECK (qty_on_hand >= 0),   -- chốt chặn cuối chống âm kho
    is_blocked      BOOLEAN NOT NULL DEFAULT FALSE, -- khóa bán (hàng lỗi, hoàn về lô hết hạn)
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    supplier_id     BIGINT REFERENCES suppliers(id),
    UNIQUE NULLS NOT DISTINCT (warehouse_id, product_id, batch_code, expiry_date)
);
-- Truy vấn FEFO
CREATE INDEX ix_batches_fefo ON stock_batches(product_id, expiry_date NULLS LAST, received_at)
    WHERE qty_on_hand > 0 AND NOT is_blocked;
-- Dashboard cận date
CREATE INDEX ix_batches_expiry ON stock_batches(expiry_date) WHERE qty_on_hand > 0;

-- Tồn tổng hợp: cập nhật trong cùng TX với stock_batches, dùng làm điểm khóa cho reservation
CREATE TABLE product_stock (
    product_id      BIGINT NOT NULL REFERENCES products(id),
    warehouse_id    SMALLINT NOT NULL DEFAULT 1 REFERENCES warehouses(id),
    qty_on_hand     INT NOT NULL DEFAULT 0 CHECK (qty_on_hand >= 0),
    qty_reserved    INT NOT NULL DEFAULT 0 CHECK (qty_reserved >= 0),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, warehouse_id)
);

CREATE TYPE doc_status AS ENUM ('DRAFT','COMPLETED','CANCELLED');

CREATE TABLE goods_receipts (                       -- phiếu nhập
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,           -- PN2612060001
    supplier_id     BIGINT REFERENCES suppliers(id),
    status          doc_status NOT NULL DEFAULT 'DRAFT',
    total_amount    BIGINT NOT NULL DEFAULT 0,
    paid_amount     BIGINT NOT NULL DEFAULT 0,
    note            TEXT,
    created_by      BIGINT NOT NULL REFERENCES users(id),
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE goods_receipt_items (
    id              BIGSERIAL PRIMARY KEY,
    receipt_id      BIGINT NOT NULL REFERENCES goods_receipts(id) ON DELETE CASCADE,
    product_id      BIGINT NOT NULL REFERENCES products(id),
    unit_id         BIGINT NOT NULL REFERENCES product_units(id),
    qty             INT NOT NULL CHECK (qty > 0),   -- theo unit_id
    base_qty        INT NOT NULL CHECK (base_qty > 0), -- = qty * factor (snapshot)
    unit_cost       BIGINT NOT NULL CHECK (unit_cost >= 0), -- giá nhập / unit_id
    batch_code      TEXT NOT NULL DEFAULT 'NOLOT',
    expiry_date     DATE,
    batch_id        BIGINT REFERENCES stock_batches(id) -- gán khi COMPLETED
);
CREATE INDEX ix_gri_receipt ON goods_receipt_items(receipt_id);

CREATE TABLE stock_adjustments (                    -- kiểm kê / điều chỉnh
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,
    kind            TEXT NOT NULL CHECK (kind IN ('STOCKTAKE','DAMAGE','EXPIRED','OPENING','OTHER')),
    status          doc_status NOT NULL DEFAULT 'DRAFT',
    reason          TEXT NOT NULL,
    created_by      BIGINT NOT NULL REFERENCES users(id),
    approved_by     BIGINT REFERENCES users(id),
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE stock_adjustment_items (
    id              BIGSERIAL PRIMARY KEY,
    adjustment_id   BIGINT NOT NULL REFERENCES stock_adjustments(id) ON DELETE CASCADE,
    batch_id        BIGINT REFERENCES stock_batches(id),     -- NULL = tạo lô mới
    product_id      BIGINT NOT NULL REFERENCES products(id),
    batch_code      TEXT,
    expiry_date     DATE,
    system_qty      INT NOT NULL,
    actual_qty      INT NOT NULL CHECK (actual_qty >= 0),
    unit_cost       BIGINT
);

-- Sổ cái kho bất biến: mọi thay đổi qty_on_hand đều có 1 dòng ở đây
CREATE TYPE movement_type AS ENUM ('RECEIPT','SALE','RETURN','ADJUST','OPENING','CANCEL');

CREATE TABLE stock_movements (
    id              BIGSERIAL PRIMARY KEY,
    batch_id        BIGINT NOT NULL REFERENCES stock_batches(id),
    product_id      BIGINT NOT NULL REFERENCES products(id),
    type            movement_type NOT NULL,
    qty_delta       INT NOT NULL,                   -- +nhập / -xuất (đơn vị gốc)
    ref_type        TEXT NOT NULL,                  -- order | receipt | adjustment | return
    ref_id          BIGINT NOT NULL,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_movements_product_time ON stock_movements(product_id, created_at DESC);
CREATE INDEX ix_movements_ref ON stock_movements(ref_type, ref_id);

-- ---------------------------------------------------------------------
-- 4. Khách hàng & công nợ
-- ---------------------------------------------------------------------
CREATE TABLE customers (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT UNIQUE,                    -- KH000123 (giữ mã KiotViet)
    phone           TEXT UNIQUE,                    -- chuẩn hóa 84xxxxxxxxx
    name            TEXT NOT NULL,
    address         TEXT,
    note            TEXT,
    child_birthday  DATE,                           -- gợi ý độ tuổi / chăm sóc
    debt_limit      BIGINT NOT NULL DEFAULT 0,      -- 0 = không cho nợ
    zalo_user_id    TEXT,                           -- follower OA (nếu có)
    messenger_psid  TEXT,
    kv_customer_id  TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT true,  -- xóa mềm (migration 0290)
    search_text     TEXT GENERATED ALWAYS AS (f_unaccent(name || ' ' || coalesce(phone,'') || ' ' || coalesce(code,''))) STORED,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_customers_search_trgm ON customers USING gin (search_text gin_trgm_ops);

CREATE TYPE debt_entry_type AS ENUM ('OPENING','SALE_ON_CREDIT','PAYMENT','RETURN','ADJUST');

CREATE TABLE customer_debt_ledger (                 -- dương = khách nợ thêm, âm = khách trả
    id              BIGSERIAL PRIMARY KEY,
    customer_id     BIGINT NOT NULL REFERENCES customers(id),
    type            debt_entry_type NOT NULL,
    amount          BIGINT NOT NULL CHECK (amount <> 0),
    order_id        BIGINT,                         -- FK thêm sau khi tạo orders
    payment_id      BIGINT,
    note            TEXT,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_debt_customer ON customer_debt_ledger(customer_id, created_at);

CREATE VIEW v_customer_debt AS
SELECT customer_id, SUM(amount) AS balance
FROM customer_debt_ledger GROUP BY customer_id;

-- ---------------------------------------------------------------------
-- 5. Đơn hàng
-- ---------------------------------------------------------------------
CREATE TYPE order_channel AS ENUM ('POS','WEB');
CREATE TYPE order_status AS ENUM ('NEW','CONFIRMED','PACKING','SHIPPING','READY_PICKUP','COMPLETED','CANCELLED','RETURNED');
CREATE TYPE payment_status AS ENUM ('UNPAID','PARTIAL','PAID','REFUNDED');
CREATE TYPE fulfillment_type AS ENUM ('IN_STORE','DELIVERY','PICKUP');

CREATE TABLE orders (
    id              BIGSERIAL PRIMARY KEY,
    code            TEXT NOT NULL UNIQUE,           -- SM2612060012 (BR-08)
    channel         order_channel NOT NULL,
    status          order_status NOT NULL,
    payment_status  payment_status NOT NULL DEFAULT 'UNPAID',
    fulfillment     fulfillment_type NOT NULL,
    customer_id     BIGINT REFERENCES customers(id),
    customer_name   TEXT,                           -- snapshot
    customer_phone  TEXT,
    shipping_address TEXT,
    subtotal        BIGINT NOT NULL,                -- Σ line_total
    discount_amount BIGINT NOT NULL DEFAULT 0,
    shipping_fee    BIGINT NOT NULL DEFAULT 0 CHECK (shipping_fee = 0),  -- v0.6.3: shop không thu phí ship (BR-25)
    total           BIGINT NOT NULL,                -- subtotal - discount + shipping
    paid_amount     BIGINT NOT NULL DEFAULT 0,
    cogs_amount     BIGINT NOT NULL DEFAULT 0,      -- giá vốn thực tế (BR-04), set khi xuất kho
    note            TEXT,
    shift_id        BIGINT,
    created_by      BIGINT REFERENCES users(id),    -- NULL với đơn web
    confirmed_at    TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    cancelled_at    TIMESTAMPTZ,
    cancel_reason   TEXT,
    client_ip       INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (total = subtotal - discount_amount + shipping_fee)
);
CREATE INDEX ix_orders_created ON orders(created_at DESC);
CREATE INDEX ix_orders_status ON orders(status) WHERE status IN ('NEW','CONFIRMED','PACKING','SHIPPING','READY_PICKUP');
CREATE INDEX ix_orders_customer ON orders(customer_id, created_at DESC);

CREATE TABLE order_items (
    id              BIGSERIAL PRIMARY KEY,
    order_id        BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id      BIGINT NOT NULL REFERENCES products(id),
    unit_id         BIGINT NOT NULL REFERENCES product_units(id),
    product_name    TEXT NOT NULL,                  -- snapshot
    unit_name       TEXT NOT NULL,
    factor          INT NOT NULL,
    qty             INT NOT NULL CHECK (qty > 0),
    unit_price      BIGINT NOT NULL,
    discount_amount BIGINT NOT NULL DEFAULT 0,
    line_total      BIGINT NOT NULL,                -- qty*unit_price - discount
    cogs_amount     BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX ix_order_items_order ON order_items(order_id);
CREATE INDEX ix_order_items_product ON order_items(product_id);

-- Lô thực tế đã xuất cho từng dòng (FEFO có thể tách nhiều lô) → hoàn trả đúng lô
CREATE TABLE order_item_batches (
    order_item_id   BIGINT NOT NULL REFERENCES order_items(id) ON DELETE CASCADE,
    batch_id        BIGINT NOT NULL REFERENCES stock_batches(id),
    base_qty        INT NOT NULL CHECK (base_qty > 0),
    returned_qty    INT NOT NULL DEFAULT 0,
    unit_cost       BIGINT NOT NULL,                -- snapshot giá vốn lô
    PRIMARY KEY (order_item_id, batch_id)
);

CREATE TABLE stock_reservations (                   -- giữ chỗ cho đơn web (BR-03, D-02)
    id              BIGSERIAL PRIMARY KEY,
    order_id        BIGINT NOT NULL REFERENCES orders(id),
    product_id      BIGINT NOT NULL REFERENCES products(id),
    base_qty        INT NOT NULL CHECK (base_qty > 0),
    expires_at      TIMESTAMPTZ NOT NULL,
    released_at     TIMESTAMPTZ,
    release_reason  TEXT                            -- FULFILLED | CANCELLED | EXPIRED
);
CREATE INDEX ix_resv_active ON stock_reservations(expires_at) WHERE released_at IS NULL;
CREATE INDEX ix_resv_order ON stock_reservations(order_id);

CREATE TABLE order_status_history (
    id              BIGSERIAL PRIMARY KEY,
    order_id        BIGINT NOT NULL REFERENCES orders(id),
    from_status     order_status,
    to_status       order_status NOT NULL,
    changed_by      BIGINT REFERENCES users(id),
    note            TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_osh_order ON order_status_history(order_id);

CREATE TABLE daily_counters (                       -- sinh mã SMyyMMddNNNN không trùng, reset theo ngày
    scope           TEXT NOT NULL,                  -- 'order' | 'receipt' | 'adjust'
    day             DATE NOT NULL,
    value           INT NOT NULL,
    PRIMARY KEY (scope, day)
);

-- ---------------------------------------------------------------------
-- 6. Thanh toán, ca
-- ---------------------------------------------------------------------
CREATE TYPE payment_method AS ENUM ('CASH','BANK_TRANSFER','DEBT');

CREATE TABLE shifts (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id),
    opening_cash    BIGINT NOT NULL,
    closing_cash    BIGINT,
    expected_cash   BIGINT,
    opened_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at       TIMESTAMPTZ,
    note            TEXT
);
ALTER TABLE orders ADD CONSTRAINT fk_orders_shift FOREIGN KEY (shift_id) REFERENCES shifts(id);

CREATE TABLE payments (
    id              BIGSERIAL PRIMARY KEY,
    order_id        BIGINT REFERENCES orders(id),   -- NULL = thu nợ không gắn đơn
    customer_id     BIGINT REFERENCES customers(id),
    method          payment_method NOT NULL,
    amount          BIGINT NOT NULL,                -- âm = hoàn tiền
    cash_received   BIGINT,                         -- tiền khách đưa (CASH)
    change_amount   BIGINT,
    bank_txn_id     TEXT UNIQUE,                    -- idempotent webhook ngân hàng
    bank_payload    JSONB,
    shift_id        BIGINT REFERENCES shifts(id),
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_payments_order ON payments(order_id);
CREATE INDEX ix_payments_created ON payments(created_at);

ALTER TABLE customer_debt_ledger
    ADD CONSTRAINT fk_debt_order   FOREIGN KEY (order_id)   REFERENCES orders(id),
    ADD CONSTRAINT fk_debt_payment FOREIGN KEY (payment_id) REFERENCES payments(id);

-- Giao dịch ngân hàng chưa khớp đơn (nội dung CK sai) → thu ngân gán tay
CREATE TABLE bank_transactions (
    id              BIGSERIAL PRIMARY KEY,
    provider        TEXT NOT NULL,                  -- sepay | casso
    provider_txn_id TEXT NOT NULL,
    amount          BIGINT NOT NULL,
    content         TEXT,
    txn_time        TIMESTAMPTZ NOT NULL,
    matched_order_id BIGINT REFERENCES orders(id),
    payment_id      BIGINT REFERENCES payments(id),
    raw             JSONB NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_txn_id)
);
CREATE INDEX ix_bank_txn_unmatched ON bank_transactions(created_at) WHERE matched_order_id IS NULL;

-- ---------------------------------------------------------------------
-- 7. Hạ tầng: idempotency, outbox, audit
-- ---------------------------------------------------------------------
CREATE TABLE idempotency_keys (
    key             TEXT NOT NULL,
    scope           TEXT NOT NULL,                  -- 'pos.order' | 'store.order' | 'payment'
    request_hash    TEXT NOT NULL,
    response_status INT,
    response_body   JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (scope, key)
);

CREATE TYPE outbox_status AS ENUM ('PENDING','PROCESSING','SENT','DEAD');

CREATE TABLE outbox_events (
    id              BIGSERIAL PRIMARY KEY,
    event_type      TEXT NOT NULL,                  -- order.created, payment.received, stock.low …
    channel         TEXT NOT NULL,                  -- zalo_bot | webpush | sse | messenger | zalo_oa | zns
    payload         JSONB NOT NULL,
    status          outbox_status NOT NULL DEFAULT 'PENDING',
    attempts        SMALLINT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at         TIMESTAMPTZ
);
CREATE INDEX ix_outbox_due ON outbox_events(next_attempt_at) WHERE status = 'PENDING';

CREATE TABLE audit_logs (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT REFERENCES users(id),
    action          TEXT NOT NULL,                  -- order.cancel, price.update, stock.adjust …
    entity_type     TEXT NOT NULL,
    entity_id       BIGINT,
    before          JSONB,
    after           JSONB,
    ip              INET,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_audit_entity ON audit_logs(entity_type, entity_id);

-- Chạy migrate KiotViet qua API (/migrate/kiotviet/*)
CREATE TABLE migration_runs (
  id           BIGSERIAL PRIMARY KEY,
  step         TEXT NOT NULL CHECK (step IN ('validate','dry_run','import')),
  status       TEXT NOT NULL DEFAULT 'QUEUED' CHECK (status IN ('QUEUED','RUNNING','SUCCEEDED','FAILED')),
  error_count  INT NOT NULL DEFAULT 0,
  report       JSONB,                                -- lỗi theo dòng + bảng đối soát
  started_by   BIGINT REFERENCES users(id),
  started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at  TIMESTAMPTZ
);
-- Chỉ một import thành công được phép
CREATE UNIQUE INDEX uq_migration_import_once ON migration_runs((true)) WHERE step = 'import' AND status = 'SUCCEEDED';

-- Bảng staging cho migrate KiotViet (xem docs/07-migration)
CREATE SCHEMA IF NOT EXISTS kv_staging;

-- ---------------------------------------------------------------------
-- 8. View báo cáo / dashboard
-- ---------------------------------------------------------------------
CREATE VIEW v_near_expiry AS
SELECT b.id AS batch_id, p.id AS product_id, p.sku, p.name, b.batch_code, b.expiry_date,
       b.qty_on_hand, (b.expiry_date - CURRENT_DATE) AS days_left,
       CASE WHEN b.expiry_date < CURRENT_DATE THEN 'EXPIRED'
            WHEN b.expiry_date < CURRENT_DATE + 90  THEN 'LT_90'
            WHEN b.expiry_date < CURRENT_DATE + 180 THEN 'LT_180' END AS bucket
FROM stock_batches b JOIN products p ON p.id = b.product_id
WHERE b.qty_on_hand > 0 AND b.expiry_date IS NOT NULL
  AND b.expiry_date < CURRENT_DATE + 180;

CREATE VIEW v_low_stock AS
SELECT p.id AS product_id, p.sku, p.name, p.min_stock,
       COALESCE(s.qty_on_hand,0) AS qty_on_hand, COALESCE(s.qty_reserved,0) AS qty_reserved
FROM products p LEFT JOIN product_stock s ON s.product_id = p.id
WHERE p.is_active AND COALESCE(s.qty_on_hand,0) - COALESCE(s.qty_reserved,0) <= p.min_stock;


-- ---------------------------------------------------------------------
-- 9. Marketing & nội dung (storefront kéo khách) — v0.2
-- ---------------------------------------------------------------------
CREATE TYPE banner_placement AS ENUM ('HOME_HERO','HOME_STRIP','PROMO_PAGE','CATEGORY');

CREATE TABLE banners (
    id              BIGSERIAL PRIMARY KEY,
    title           TEXT NOT NULL,
    subtitle        TEXT,
    image_key       TEXT NOT NULL,                  -- R2 key (WebP)
    link_url        TEXT,                           -- /khuyen-mai/tuan-le-sua-nhat, /p/meiji-0 …
    placement       banner_placement NOT NULL,
    sort_order      INT NOT NULL DEFAULT 0,
    starts_at       TIMESTAMPTZ,
    ends_at         TIMESTAMPTZ,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at IS NULL OR starts_at IS NULL OR ends_at > starts_at)
);
CREATE INDEX ix_banners_live ON banners(placement, sort_order) WHERE is_active;

CREATE TYPE promotion_type AS ENUM ('ITEM_PRICE','FLASH_SALE','GIFT','BUNDLE');

-- Chương trình khuyến mãi: giá KM theo đơn vị bán, flash sale có quota, quà tặng, combo
CREATE TABLE promotions (
    id              BIGSERIAL PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    type            promotion_type NOT NULL,
    description     TEXT,
    cover_key       TEXT,
    channels        order_channel[] NOT NULL DEFAULT '{WEB,POS}',
    starts_at       TIMESTAMPTZ NOT NULL,
    ends_at         TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    priority        INT NOT NULL DEFAULT 0,         -- nhiều KM trên 1 SP: lấy priority cao nhất
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_promotions_live ON promotions(starts_at, ends_at) WHERE is_active;

CREATE TABLE promotion_items (
    id              BIGSERIAL PRIMARY KEY,
    promotion_id    BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    unit_id         BIGINT NOT NULL REFERENCES product_units(id),
    sale_price      BIGINT CHECK (sale_price >= 0),         -- ITEM_PRICE / FLASH_SALE / BUNDLE
    qty_limit       INT CHECK (qty_limit > 0),              -- quota flash sale (theo unit)
    sold_qty        INT NOT NULL DEFAULT 0,
    per_order_limit INT CHECK (per_order_limit > 0),
    gift_unit_id    BIGINT REFERENCES product_units(id),    -- GIFT: tặng kèm
    gift_qty        INT CHECK (gift_qty > 0),
    UNIQUE (promotion_id, unit_id),
    CHECK (qty_limit IS NULL OR sold_qty <= qty_limit)      -- chốt chặn bán vượt quota
);
CREATE INDEX ix_promo_items_unit ON promotion_items(unit_id);

CREATE TYPE discount_kind AS ENUM ('PERCENT','AMOUNT','FREESHIP');   -- FREESHIP không dùng từ v0.6.3 (BR-25), giữ giá trị enum để không phải đổi kiểu

CREATE TABLE vouchers (
    id              BIGSERIAL PRIMARY KEY,
    code            CITEXT NOT NULL UNIQUE,         -- MOI50
    name            TEXT NOT NULL,
    kind            discount_kind NOT NULL,
    value           BIGINT NOT NULL CHECK (value >= 0),     -- % (0-100) hoặc VND
    max_discount    BIGINT,                          -- trần cho PERCENT
    min_order       BIGINT NOT NULL DEFAULT 0,
    usage_limit     INT,                             -- tổng lượt
    used_count      INT NOT NULL DEFAULT 0,
    per_phone_limit INT NOT NULL DEFAULT 1,
    new_customer_only BOOLEAN NOT NULL DEFAULT FALSE,
    channels        order_channel[] NOT NULL DEFAULT '{WEB}',
    is_public       BOOLEAN NOT NULL DEFAULT TRUE,   -- hiện trên trang khuyến mãi
    starts_at       TIMESTAMPTZ NOT NULL,
    ends_at         TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    CHECK (kind <> 'PERCENT' OR value <= 100),
    CHECK (usage_limit IS NULL OR used_count <= usage_limit)
);

ALTER TABLE orders
    ADD COLUMN voucher_id BIGINT REFERENCES vouchers(id),
    ADD COLUMN voucher_discount BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN utm JSONB;                            -- nguồn khách: utm_source/campaign, ref bài viết
ALTER TABLE order_items
    ADD COLUMN promotion_id BIGINT REFERENCES promotions(id),
    ADD COLUMN is_gift BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE voucher_redemptions (
    id              BIGSERIAL PRIMARY KEY,
    voucher_id      BIGINT NOT NULL REFERENCES vouchers(id),
    order_id        BIGINT NOT NULL REFERENCES orders(id),
    phone           TEXT NOT NULL,
    amount          BIGINT NOT NULL,
    released_at     TIMESTAMPTZ,                     -- hủy đơn → trả lượt
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (voucher_id, order_id)
);
CREATE INDEX ix_voucher_phone ON voucher_redemptions(voucher_id, phone) WHERE released_at IS NULL;

CREATE TABLE post_categories (
    id              SERIAL PRIMARY KEY,
    name            TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    sort_order      INT NOT NULL DEFAULT 0
);

CREATE TYPE post_status AS ENUM ('DRAFT','SCHEDULED','PUBLISHED','ARCHIVED');

CREATE TABLE posts (                                -- blog kiến thức (SEO + kéo khách)
    id              BIGSERIAL PRIMARY KEY,
    slug            TEXT NOT NULL UNIQUE,
    title           TEXT NOT NULL,
    excerpt         TEXT,
    cover_key       TEXT,
    body_md         TEXT NOT NULL,                  -- Markdown, render HTML lúc build (sanitize)
    category_id     INT REFERENCES post_categories(id),
    tags            TEXT[] NOT NULL DEFAULT '{}',
    age_ranges      age_range[] NOT NULL DEFAULT '{}',
    status          post_status NOT NULL DEFAULT 'DRAFT',
    published_at    TIMESTAMPTZ,
    reading_minutes SMALLINT,
    seo_title       TEXT,
    seo_description TEXT,
    view_count      BIGINT NOT NULL DEFAULT 0,
    author_id       BIGINT REFERENCES users(id),
    search_text     TEXT GENERATED ALWAYS AS (f_unaccent(title || ' ' || coalesce(excerpt,''))) STORED,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (status <> 'PUBLISHED' OR published_at IS NOT NULL)
);
CREATE INDEX ix_posts_published ON posts(published_at DESC) WHERE status = 'PUBLISHED';
CREATE INDEX ix_posts_search_trgm ON posts USING gin (search_text gin_trgm_ops);

CREATE TABLE post_products (                        -- sản phẩm gắn trong bài → nút "Mua"
    post_id         BIGINT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    product_id      BIGINT NOT NULL REFERENCES products(id),
    sort_order      INT NOT NULL DEFAULT 0,
    PRIMARY KEY (post_id, product_id)
);

CREATE TABLE pages (                                -- trang tĩnh: gioi-thieu, chinh-sach-doi-tra, giao-hang, bao-mat
    slug            TEXT PRIMARY KEY,
    title           TEXT NOT NULL,
    body_md         TEXT NOT NULL,
    seo_description TEXT,
    updated_by      BIGINT REFERENCES users(id),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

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

CREATE TYPE loyalty_entry_type AS ENUM ('OPENING','EARN','REDEEM','REVERSE','EXPIRE','ADJUST','REFUND');   -- REFUND: hoàn điểm đã đổi khi hủy/trả hàng (0280)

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
CREATE UNIQUE INDEX ux_loyalty_earn_once ON loyalty_ledger(order_id) WHERE type = 'EARN';
CREATE UNIQUE INDEX ux_loyalty_redeem_once ON loyalty_ledger(order_id) WHERE type = 'REDEEM';   -- BR-14, 0280
CREATE INDEX ix_loyalty_expiry ON loyalty_ledger(expires_at) WHERE expires_at IS NOT NULL;      -- job hết hạn điểm, 0280   -- idempotent tích điểm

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

-- ---------------------------------------------------------------------
-- 14. In ấn từ điện thoại — v0.4 (N-01..N-08)
-- Hàng đợi in: điện thoại/POS tạo print_job, Print Agent trong LAN cửa hàng
-- (hoặc máy in cloud) kéo job qua HTTPS ra ngoài và gửi RAW TCP :9100.
-- ---------------------------------------------------------------------
CREATE TYPE printer_kind AS ENUM ('NETWORK_AGENT','BLUETOOTH_WEB','BLUETOOTH_RAWBT','BROWSER');  -- WEB = BLE qua Web Bluetooth; RAWBT = Classic SPP qua app RawBT
CREATE TYPE print_doc_type AS ENUM ('RECEIPT','PACKING_SLIP','SHELF_LABEL','DAILY_REPORT');
CREATE TYPE print_job_status AS ENUM ('QUEUED','CLAIMED','PRINTED','FAILED','CANCELLED');

CREATE TABLE print_agents (                          -- máy chạy Print Agent (PC quầy, Raspberry, mini-PC)
  id           serial PRIMARY KEY,
  name         text NOT NULL,
  token_hash   text NOT NULL UNIQUE,                 -- chỉ lưu hash (UNIQUE: tra agent theo token), token hiển thị 1 lần khi tạo
  last_seen_at timestamptz,
  is_active    boolean NOT NULL DEFAULT true,
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE printers (
  id             serial PRIMARY KEY,
  name           text NOT NULL,                      -- "Máy in quầy", "Máy in kho"
  kind           printer_kind NOT NULL,
  paper_mm       smallint NOT NULL DEFAULT 80 CHECK (paper_mm IN (58,80)),
  host           inet,                               -- NETWORK_AGENT: IP máy in trong LAN
  port           int  NOT NULL DEFAULT 9100,
  agent_id       int REFERENCES print_agents(id),    -- NETWORK_AGENT: agent nào gửi
  ble_name       text,                               -- BLUETOOTH_*: tên gợi nhớ (ghép cặp lưu ở trình duyệt từng máy)
  auto_print     print_doc_type[] NOT NULL DEFAULT '{}',  -- vd {PACKING_SLIP}: tự in khi đơn web CONFIRMED
  is_default     boolean NOT NULL DEFAULT false,
  is_active      boolean NOT NULL DEFAULT true,
  CHECK (kind <> 'NETWORK_AGENT' OR (host IS NOT NULL AND agent_id IS NOT NULL))
);
CREATE UNIQUE INDEX uq_printers_default ON printers((true)) WHERE is_default AND is_active;

CREATE TABLE print_jobs (
  id          bigserial PRIMARY KEY,
  printer_id  int NOT NULL REFERENCES printers(id),
  doc_type    print_doc_type NOT NULL,
  ref_type    text,                                  -- 'order' | 'product' | 'report'
  ref_id      bigint,
  payload     bytea NOT NULL,                        -- ESC/POS đã render (raster) -> in lại giống hệt
  status      print_job_status NOT NULL DEFAULT 'QUEUED',
  attempts    int NOT NULL DEFAULT 0,
  error       text,
  idem_key    uuid UNIQUE,                           -- bấm đúp không in 2 lần
  created_by  int REFERENCES users(id),
  created_at  timestamptz NOT NULL DEFAULT now(),
  claimed_at  timestamptz,
  printed_at  timestamptz,
  available_at timestamptz NOT NULL DEFAULT now()    -- v0.6.7: chưa tới giờ này thì /agent/print/claim không lấy (backoff khi in lỗi)
);
CREATE INDEX idx_print_jobs_queue ON print_jobs(printer_id, id) WHERE status IN ('QUEUED','CLAIMED');

-- ---------------------------------------------------------------------
-- 15. v0.5 — các chức năng chủ shop chốt thêm (O-01..O-16)
-- ---------------------------------------------------------------------

-- O-09: thiết bị tin cậy cho đăng nhập PIN (OWNER đăng ký 1 lần bằng mật khẩu)
CREATE TABLE user_devices (
  id           BIGSERIAL PRIMARY KEY,
  name         TEXT NOT NULL,                        -- "iPhone Lan", "Máy quầy"
  token_hash   TEXT NOT NULL UNIQUE,
  registered_by BIGINT NOT NULL REFERENCES users(id),
  last_used_at TIMESTAMPTZ,
  is_active    BOOLEAN NOT NULL DEFAULT true,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- O-01: đối soát két cuối ca
ALTER TABLE shifts
  ADD COLUMN cash_count      JSONB,                  -- {"500000":2,"200000":3,...} (tùy chọn)
  ADD COLUMN variance_reason TEXT,
  ADD COLUMN variance        BIGINT GENERATED ALWAYS AS (closing_cash - expected_cash) STORED;
  -- expected_cash = opening_cash + tiền mặt thu trong ca − hoàn tiền mặt − chi tiền mặt (cash_entries.shift_id)

-- O-04: duyệt giảm giá lớn / bán dưới giá vốn
ALTER TABLE orders      ADD COLUMN approved_by BIGINT REFERENCES users(id), ADD COLUMN approval_reason TEXT;
ALTER TABLE order_items ADD COLUMN sold_below_cost BOOLEAN NOT NULL DEFAULT false;

-- O-14: hàng cùng loại nhiều size (mã cha)
CREATE TABLE product_groups (
  id            BIGSERIAL PRIMARY KEY,
  name          TEXT NOT NULL,                       -- "Bỉm Bobby Fresh"
  slug          TEXT NOT NULL UNIQUE,
  brand_id      INT REFERENCES brands(id),
  category_id   INT REFERENCES categories(id),
  description   TEXT,
  images        JSONB NOT NULL DEFAULT '[]',
  attribute_keys TEXT[] NOT NULL DEFAULT '{size}',   -- chiều biến thể: size, vị, màu…
  is_web_visible BOOLEAN NOT NULL DEFAULT true,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- O-06/O-08/O-14: nguồn tạo SP, cờ cần bổ sung, nhóm biến thể
ALTER TABLE products
  ADD COLUMN created_via     TEXT NOT NULL DEFAULT 'ADMIN' CHECK (created_via IN ('ADMIN','QUICK_SCAN','OCR','IMPORT')),
  ADD COLUMN needs_review    BOOLEAN NOT NULL DEFAULT false,   -- tạo nhanh khi quét mã lạ: thiếu hãng/nhóm/giá vốn
  ADD COLUMN group_id        BIGINT REFERENCES product_groups(id),
  ADD COLUMN variant_values  JSONB NOT NULL DEFAULT '{}';      -- {"size":"L"}
CREATE UNIQUE INDEX uq_products_variant ON products(group_id, variant_values) WHERE group_id IS NOT NULL;
CREATE INDEX ix_products_needs_review ON products(id) WHERE needs_review;

-- O-11: thống kê bán chạy để xếp hạng tìm kiếm POS và gợi ý nhập (làm mới mỗi 15 phút + sau khi hoàn tất đơn)
CREATE TABLE product_stats (
  product_id   BIGINT PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
  qty_30d      INT NOT NULL DEFAULT 0,               -- đơn vị gốc
  orders_30d   INT NOT NULL DEFAULT 0,
  last_sold_at TIMESTAMPTZ,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- O-07: gợi ý lô/HSD/giá nhập theo lần nhập gần nhất (theo SP + NCC)
CREATE VIEW v_last_receipt_item AS
SELECT DISTINCT ON (gri.product_id, gr.supplier_id)
       gri.product_id, gr.supplier_id, gri.unit_id, gri.qty, gri.unit_cost, gri.batch_code, gri.expiry_date,
       (gri.expiry_date - gr.completed_at::date) AS shelf_days,        -- hạn dùng còn lại lúc nhập → gợi ý HSD
       gr.completed_at
FROM goods_receipt_items gri
JOIN goods_receipts gr ON gr.id = gri.receipt_id AND gr.status = 'COMPLETED'
ORDER BY gri.product_id, gr.supplier_id, gr.completed_at DESC;

-- O-08: chụp phiếu NCC → OCR → phiếu nhập NHÁP (không bao giờ tự COMPLETED)
CREATE TYPE scan_status AS ENUM ('PENDING','PROCESSING','DONE','FAILED');
CREATE TABLE receipt_scans (
  id           BIGSERIAL PRIMARY KEY,
  image_keys   TEXT[] NOT NULL,                      -- ảnh trên R2
  supplier_id  BIGINT REFERENCES suppliers(id),      -- đoán từ ảnh hoặc chọn tay
  status       scan_status NOT NULL DEFAULT 'PENDING',
  provider     TEXT,                                 -- cấu hình trong settings
  model        TEXT,
  raw_result   JSONB,
  error        TEXT,
  receipt_id   BIGINT REFERENCES goods_receipts(id), -- phiếu nháp được tạo
  created_by   BIGINT NOT NULL REFERENCES users(id),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE receipt_scan_lines (
  id           BIGSERIAL PRIMARY KEY,
  scan_id      BIGINT NOT NULL REFERENCES receipt_scans(id) ON DELETE CASCADE,
  line_no      INT NOT NULL,
  raw_name     TEXT NOT NULL,
  qty          NUMERIC(12,2), unit_text TEXT, unit_cost BIGINT, batch_code TEXT, expiry_date DATE,
  product_id   BIGINT REFERENCES products(id),       -- khớp theo mã vạch/tên (pg_trgm)
  unit_id      BIGINT REFERENCES product_units(id),
  match_score  REAL,
  status       TEXT NOT NULL DEFAULT 'UNMATCHED' CHECK (status IN ('MATCHED','UNMATCHED','CONFIRMED','SKIPPED')),
  UNIQUE (scan_id, line_no)
);

-- O-13: sổ quỹ thu chi ngoài bán hàng + chi định kỳ tự sinh
CREATE TYPE cash_direction AS ENUM ('IN','OUT');
CREATE TYPE cash_account   AS ENUM ('CASH','BANK');
CREATE TABLE cash_categories (
  id         SERIAL PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  direction  cash_direction NOT NULL,
  kind       TEXT NOT NULL CHECK (kind IN ('RECURRING','VARIABLE')),   -- định kỳ | biến động
  is_opex    BOOLEAN NOT NULL DEFAULT true,          -- false: rút vốn/chuyển quỹ, không tính vào lãi thực
  is_active  BOOLEAN NOT NULL DEFAULT true
);
CREATE TABLE recurring_expenses (
  id            SERIAL PRIMARY KEY,
  category_id   INT NOT NULL REFERENCES cash_categories(id),
  name          TEXT NOT NULL,                       -- "Tiền thuê mặt bằng"
  amount        BIGINT NOT NULL CHECK (amount > 0),  -- mức dự kiến
  account       cash_account NOT NULL DEFAULT 'BANK',
  frequency     TEXT NOT NULL CHECK (frequency IN ('MONTHLY','WEEKLY')),
  day_of_month  SMALLINT CHECK (day_of_month BETWEEN 1 AND 28),
  weekday       SMALLINT CHECK (weekday BETWEEN 0 AND 6),
  auto_post     BOOLEAN NOT NULL DEFAULT false,      -- true: ghi luôn; false: tạo bản chờ xác nhận số tiền thật (điện, nước)
  next_run_date DATE NOT NULL,
  is_active     BOOLEAN NOT NULL DEFAULT true
);
CREATE TABLE cash_entries (
  id            BIGSERIAL PRIMARY KEY,
  entry_date    DATE NOT NULL DEFAULT CURRENT_DATE,
  direction     cash_direction NOT NULL,
  category_id   INT NOT NULL REFERENCES cash_categories(id),
  amount        BIGINT NOT NULL CHECK (amount > 0),
  account       cash_account NOT NULL,
  status        TEXT NOT NULL DEFAULT 'POSTED' CHECK (status IN ('POSTED','PENDING','CANCELLED')),  -- PENDING = chi định kỳ chờ xác nhận
  note          TEXT,
  recurring_id  INT REFERENCES recurring_expenses(id),
  shift_id      BIGINT REFERENCES shifts(id),        -- chi tiền mặt trong ca → trừ khỏi expected_cash
  attachment_key TEXT,
  created_by    BIGINT REFERENCES users(id),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (recurring_id, entry_date)                  -- job sinh định kỳ idempotent
);
CREATE INDEX ix_cash_entries_date ON cash_entries(entry_date) WHERE status = 'POSTED';

CREATE VIEW v_cashbook AS
  SELECT p.created_at AS at, (CASE p.method WHEN 'CASH' THEN 'CASH' ELSE 'BANK' END)::cash_account AS account,
         (CASE WHEN p.amount >= 0 THEN 'IN' ELSE 'OUT' END)::cash_direction AS direction, abs(p.amount) AS amount,
         (CASE WHEN p.order_id IS NULL THEN 'DEBT_PAYMENT' ELSE 'SALE' END) AS source, p.id AS ref_id
  FROM payments p WHERE p.method <> 'DEBT'
  UNION ALL
  SELECT sp.created_at, (CASE sp.method WHEN 'CASH' THEN 'CASH' ELSE 'BANK' END)::cash_account, 'OUT', sp.amount, 'SUPPLIER_PAYMENT', sp.id
  FROM supplier_payments sp
  UNION ALL
  SELECT ce.entry_date::timestamptz, ce.account, ce.direction, ce.amount, 'CASH_ENTRY', ce.id
  FROM cash_entries ce WHERE ce.status = 'POSTED';

-- Lãi thực = lãi gộp theo lô + thu khác − chi phí (trả NCC KHÔNG tính: giá vốn đã nằm trong lãi gộp)
CREATE VIEW v_net_profit_month AS
WITH g AS (
  SELECT date_trunc('month', day)::date AS month, SUM(revenue - cogs) AS gross_profit
  FROM v_batch_profit GROUP BY 1
), c AS (
  SELECT date_trunc('month', ce.entry_date)::date AS month,
         SUM(ce.amount) FILTER (WHERE ce.direction = 'OUT' AND cat.is_opex) AS opex,
         SUM(ce.amount) FILTER (WHERE ce.direction = 'IN'  AND cat.is_opex) AS other_income
  FROM cash_entries ce JOIN cash_categories cat ON cat.id = ce.category_id
  WHERE ce.status = 'POSTED' GROUP BY 1
)
SELECT COALESCE(g.month, c.month) AS month,
       COALESCE(g.gross_profit,0) AS gross_profit, COALESCE(c.other_income,0) AS other_income, COALESCE(c.opex,0) AS opex,
       COALESCE(g.gross_profit,0) + COALESCE(c.other_income,0) - COALESCE(c.opex,0) AS net_profit
FROM g FULL JOIN c ON c.month = g.month;

-- O-15: đặt hàng NCC từ danh sách sắp hết; hàng về → phiếu nhập
CREATE TYPE po_status AS ENUM ('DRAFT','SENT','PARTIAL','RECEIVED','CANCELLED');
CREATE TABLE purchase_orders (
  id            BIGSERIAL PRIMARY KEY,
  code          TEXT NOT NULL UNIQUE,                -- DH2612060001
  supplier_id   BIGINT NOT NULL REFERENCES suppliers(id),
  status        po_status NOT NULL DEFAULT 'DRAFT',
  expected_date DATE,
  note          TEXT,
  sent_at       TIMESTAMPTZ,
  created_by    BIGINT NOT NULL REFERENCES users(id),
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE purchase_order_items (
  id            BIGSERIAL PRIMARY KEY,
  po_id         BIGINT NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
  product_id    BIGINT NOT NULL REFERENCES products(id),
  unit_id       BIGINT NOT NULL REFERENCES product_units(id),
  qty           INT NOT NULL CHECK (qty > 0),
  base_qty      INT NOT NULL CHECK (base_qty > 0),
  est_unit_cost BIGINT,                              -- gợi ý từ lần nhập trước
  received_base_qty INT NOT NULL DEFAULT 0 CHECK (received_base_qty >= 0)
);
ALTER TABLE goods_receipts      ADD COLUMN po_id BIGINT REFERENCES purchase_orders(id), ADD COLUMN scan_id BIGINT REFERENCES receipt_scans(id);
ALTER TABLE goods_receipt_items ADD COLUMN po_item_id BIGINT REFERENCES purchase_order_items(id);
CREATE INDEX ix_po_open ON purchase_orders(supplier_id) WHERE status IN ('SENT','PARTIAL');

-- ---------------------------------------------------------------------
-- 16. Nhãn sản phẩm có icon, CRUD ở admin — v0.6 (docs/05-ui/storefront-review.md 7.1–7.2)
-- Migration: backend/migrations/0192_product_labels.sql (đổi từ 0180 do trùng 0180_order_refs)
-- Icon chọn từ thư viện cố định, màu chọn từ bảng token (validate ở app).
-- Chỉ OWNER tạo/sửa/xóa; STAFF gán nhãn MANUAL. Tối đa 20 nhãn bật, 6 nhãn/SP (validate ở app).
-- ---------------------------------------------------------------------
CREATE TYPE label_kind AS ENUM ('MANUAL','AUTO_FAR_EXPIRY');

CREATE TABLE product_labels (
    id           SERIAL PRIMARY KEY,
    code         TEXT NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9_]{2,40}$'),  -- far_expiry, gift, case_saving...
    name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 2 AND 30), -- "Date xa"
    description  TEXT CHECK (char_length(description) <= 140),            -- tooltip/trang SP
    icon_key     TEXT NOT NULL,                                           -- khóa trong thư viện icon (validate ở app)
    color_key    TEXT NOT NULL DEFAULT 'brand',                           -- mint|brand|amber|rose|sky|violet|slate
    kind         label_kind NOT NULL DEFAULT 'MANUAL',
    auto_config  JSONB NOT NULL DEFAULT '{}',                             -- {"min_months":12} cho AUTO_FAR_EXPIRY
    sort_order   INT NOT NULL DEFAULT 100,
    is_system    BOOLEAN NOT NULL DEFAULT FALSE,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE product_label_links (
    product_id   BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    label_id     INT    NOT NULL REFERENCES product_labels(id) ON DELETE CASCADE,
    source       TEXT   NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('MANUAL','AUTO')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, label_id)
);
CREATE INDEX ix_pll_label ON product_label_links(label_id);

-- Seed 3 nhãn hệ thống (không xóa được, chỉ tắt/đổi tên/đổi icon)
INSERT INTO product_labels(code, name, description, icon_key, color_key, kind, auto_config, sort_order, is_system) VALUES
  ('far_expiry','Date xa','Hạn dùng còn từ 12 tháng trở lên','calendar-check','mint','AUTO_FAR_EXPIRY','{"min_months":12}',10,true),
  ('gift','Tặng quà','Có quà tặng kèm khi mua','gift','brand','MANUAL','{}',20,true),
  ('case_saving','Giá thùng tiết kiệm','Mua thùng rẻ hơn mua lẻ','package','amber','MANUAL','{}',30,true);
-- Migration backfill (không nằm trong schema này): products.tags FAR_EXPIRY → link source AUTO; GIFT/CASE_SAVING → MANUAL;
-- sau đó gỡ 3 giá trị khỏi products.tags (tags giữ cho phân loại cat:*). Mọi thay đổi nhãn ghi audit_logs.
-- Job nền mỗi 15 phút + khi nhập hàng/bán hết lô tính lại link AUTO theo HSD lô FEFO gần nhất ≥ min_months.

-- ---------------------------------------------------------------------
-- 17. v0.6.1 — mã tham chiếu VietQR trước khi có đơn, token duyệt (BELOW_COST…)
-- ---------------------------------------------------------------------
-- /pos/vietqr cấp mã đơn theo BR-08 (daily_counters scope 'order') trước khi tạo đơn; checkout gửi order_ref.
CREATE TABLE order_refs (
    code          TEXT PRIMARY KEY,                    -- SM2612060012 (sẽ thành orders.code)
    issued_by     BIGINT NOT NULL REFERENCES users(id),
    amount        BIGINT NOT NULL,                     -- số tiền của QR gần nhất
    issued_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ NOT NULL,                -- +30 phút
    used_order_id BIGINT REFERENCES orders(id)         -- đặt khi checkout dùng ref (UNIQUE bên dưới)
);
CREATE UNIQUE INDEX uq_order_refs_used ON order_refs(used_order_id) WHERE used_order_id IS NOT NULL;
CREATE INDEX ix_order_refs_expires ON order_refs(expires_at) WHERE used_order_id IS NULL;

-- Token duyệt dùng 1 lần (đã có ở backend 0130_approval_tokens.sql; v0.6.1 thêm BELOW_COST, RETURN_OVER_WINDOW, reason, requested_by)
CREATE TABLE approval_tokens (
    token_hash   TEXT PRIMARY KEY,                     -- sha256(token)
    action       TEXT NOT NULL CHECK (action IN ('DISCOUNT_OVER_LIMIT','DEBT_OVER_LIMIT','CANCEL_PAID_ORDER','BELOW_COST','RETURN_OVER_WINDOW')),
    approver_id  BIGINT NOT NULL REFERENCES users(id), -- OWNER đã nhập PIN
    requested_by BIGINT REFERENCES users(id),          -- người xin duyệt (STAFF)
    reason       TEXT,                                 -- bắt buộc với BELOW_COST, RETURN_OVER_WINDOW (validate ở app)
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,                 -- +2 phút
    used_at      TIMESTAMPTZ
);
CREATE INDEX ix_approval_tokens_expires ON approval_tokens(expires_at);

-- ---------------------------------------------------------------------
-- 18. v0.6.2 — thông báo: Web Push, Messenger (ADR-10; trước đây chỉ ghi trong integrations.md)
-- ---------------------------------------------------------------------
CREATE TABLE push_subscriptions (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint     TEXT NOT NULL UNIQUE,
    p256dh       TEXT NOT NULL,
    auth         TEXT NOT NULL,
    user_agent   TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_ok_at   TIMESTAMPTZ,
    failed_count SMALLINT NOT NULL DEFAULT 0            -- 404/410 từ push service → xóa ngay
);
CREATE INDEX ix_push_user ON push_subscriptions(user_id);

CREATE TABLE messenger_threads (                        -- cửa sổ 24h để gửi tin tự động (best-effort)
    psid                 TEXT PRIMARY KEY,
    customer_id          BIGINT REFERENCES customers(id),
    last_user_message_at TIMESTAMPTZ NOT NULL,
    last_ref             TEXT                           -- order_SM… | product_<slug>
);
-- Zalo Bot chat_id người nhận: settings key notify.zalo_bot_recipients (mảng {user_id, chat_id}); mã ghép cặp: settings tạm hoặc bảng cache app.

-- ---------------------------------------------------------------------
-- 19. v0.6.2 — chứng từ trả hàng theo hóa đơn (O-03, B-07). Trước đây chỉ có order_item_batches.returned_qty.
-- ---------------------------------------------------------------------
CREATE TABLE order_returns (
    id             BIGSERIAL PRIMARY KEY,
    code           TEXT NOT NULL UNIQUE,                -- TH2612060001 (daily_counters scope 'return')
    order_id       BIGINT NOT NULL REFERENCES orders(id),
    refund_method  payment_method NOT NULL,             -- CASH | BANK_TRANSFER | DEBT (giảm nợ)
    refund_amount  BIGINT NOT NULL CHECK (refund_amount >= 0),
    points_reversed INT NOT NULL DEFAULT 0,             -- điểm đã thu hồi (BR-14)
    reason         TEXT,
    approved_by    BIGINT REFERENCES users(id),         -- khi quá hạn đổi trả (RETURN_OVER_WINDOW)
    created_by     BIGINT NOT NULL REFERENCES users(id),
    shift_id       BIGINT REFERENCES shifts(id),        -- hoàn tiền mặt trừ vào két của ca
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_order_returns_order ON order_returns(order_id);
CREATE TABLE order_return_items (
    return_id      BIGINT NOT NULL REFERENCES order_returns(id) ON DELETE CASCADE,
    order_item_id  BIGINT NOT NULL REFERENCES order_items(id),
    qty            INT NOT NULL CHECK (qty > 0),        -- theo đơn vị bán của dòng
    base_qty       INT NOT NULL CHECK (base_qty > 0),
    refund_amount  BIGINT NOT NULL CHECK (refund_amount >= 0),  -- v0.6.7 (BR-26): tỉ lệ (line_total - order_discount_share), làm tròn xuống; lần trả cuối của dòng nhận phần dư
    order_discount_share BIGINT NOT NULL DEFAULT 0 CHECK (order_discount_share >= 0),  -- phần giảm giá cấp đơn phân bổ cho phần dòng trả lần này (chỉ để đối chiếu)
    PRIMARY KEY (return_id, order_item_id)
);
ALTER TABLE orders ADD COLUMN returned_amount BIGINT NOT NULL DEFAULT 0;   -- Σ refund_amount; RETURNED khi trả hết mọi dòng

-- ---------------------------------------------------------------------
-- 20. v0.6.5 — sự kiện funnel storefront ẩn danh (P0-9). Không PII, giữ 90 ngày.
-- ---------------------------------------------------------------------
CREATE TABLE store_events (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL CHECK (name IN ('view_item','add_to_cart','begin_checkout','purchase')),
    session_id  TEXT NOT NULL,                       -- ngẫu nhiên phía client, không gắn khách
    slug        TEXT,
    unit_id     BIGINT,
    value       BIGINT,
    order_code  TEXT,                                -- purchase
    utm         JSONB NOT NULL DEFAULT '{}',
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_store_events_time ON store_events(occurred_at, name);
-- Job hằng đêm xóa bản ghi cũ hơn 90 ngày.

-- ---------------------------------------------------------------------
-- 21. v0.7.0 — chương trình khuyến mại may rủi dùng chung A (WHEEL) + B (NUMBER)
--     Migration 0280_campaigns.sql. Spec: docs/01-requirements/promo-gifts-lucky-draw.md mục 6 và 13.
--     campaign_spins dùng cho A (API P-04, migration 0281 bổ sung cột). Mọi giải/số gắn SĐT chuẩn hóa 84xxxxxxxxx.
-- ---------------------------------------------------------------------
CREATE TYPE campaign_kind   AS ENUM ('WHEEL','NUMBER');
CREATE TYPE campaign_status AS ENUM ('DRAFT','ACTIVE','PAUSED','ENDED');
CREATE TYPE prize_kind      AS ENUM ('NONE','VOUCHER','POINTS','PHYSICAL');
CREATE TYPE prize_state     AS ENUM ('WON','PENDING_PICKUP','FULFILLED','EXPIRED','VOID');

CREATE TABLE campaigns (
    id BIGSERIAL PRIMARY KEY, kind campaign_kind NOT NULL, status campaign_status NOT NULL DEFAULT 'DRAFT',
    name TEXT NOT NULL, slug CITEXT UNIQUE NOT NULL, banner_key TEXT, intro TEXT, rules_text TEXT NOT NULL DEFAULT '',
    legal_ref TEXT,                                   -- số văn bản thông báo/đăng ký Sở Công Thương
    starts_at TIMESTAMPTZ NOT NULL, ends_at TIMESTAMPTZ NOT NULL,
    -- WHEEL
    order_window_hours INT NOT NULL DEFAULT 24, channels order_channel[] NOT NULL DEFAULT '{WEB,POS}',
    earn_tiers JSONB NOT NULL DEFAULT '[{"min_order":0,"spins":1}]',
    max_spins_per_phone INT NOT NULL DEFAULT 1, max_spins_per_phone_day INT,
    total_budget BIGINT NOT NULL DEFAULT 0, daily_budget BIGINT, spent_budget BIGINT NOT NULL DEFAULT 0,
    -- NUMBER
    number_min INT, number_max INT, announce_at TIMESTAMPTZ, announced_at TIMESTAMPTZ,
    pickup_days INT NOT NULL DEFAULT 30, win_message TEXT, lose_message TEXT, require_otp BOOLEAN NOT NULL DEFAULT FALSE,
    created_by BIGINT REFERENCES users(id), created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ck_campaign_time CHECK (ends_at > starts_at),
    CONSTRAINT ck_campaign_number_range CHECK (number_min IS NULL OR number_max IS NULL OR number_min <= number_max)
);
CREATE INDEX ix_campaigns_status ON campaigns(status, kind);

CREATE TABLE campaign_prizes (
    id BIGSERIAL PRIMARY KEY, campaign_id BIGINT NOT NULL REFERENCES campaigns(id) ON DELETE CASCADE,
    kind prize_kind NOT NULL, name TEXT NOT NULL, image_key TEXT, rank INT,          -- rank cho NUMBER (giải nhất...)
    weight INT NOT NULL DEFAULT 0 CHECK (weight >= 0),                               -- WHEEL: tỉ lệ (tổng = 100)
    winners INT NOT NULL DEFAULT 1,                                                  -- NUMBER: số giải
    stock INT, used INT NOT NULL DEFAULT 0, value_vnd BIGINT NOT NULL DEFAULT 0,     -- NUMBER: used = số người đã được công bố trúng
    voucher_kind discount_kind, voucher_value BIGINT, voucher_min_order BIGINT, voucher_valid_days INT,
    points INT, sort_order INT NOT NULL DEFAULT 0,
    CONSTRAINT ck_prize_stock CHECK (stock IS NULL OR used <= stock)
);
CREATE INDEX ix_campaign_prizes_campaign ON campaign_prizes(campaign_id, sort_order);

CREATE TABLE campaign_spins (                                  -- A: mỗi lượt quay dùng 1 lượt của 1 đơn
    id BIGSERIAL PRIMARY KEY, campaign_id BIGINT NOT NULL REFERENCES campaigns(id),
    phone TEXT NOT NULL, customer_id BIGINT REFERENCES customers(id), order_id BIGINT NOT NULL REFERENCES orders(id),
    prize_id BIGINT NOT NULL REFERENCES campaign_prizes(id), state prize_state NOT NULL,
    voucher_id BIGINT REFERENCES vouchers(id), pickup_code TEXT, pickup_expires_at TIMESTAMPTZ,
    fulfilled_by BIGINT REFERENCES users(id), fulfilled_at TIMESTAMPTZ, ip_hash TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    spin_no INT NOT NULL DEFAULT 1,            -- v0.7.1: đơn đạt bậc cao có nhiều lượt
    points_granted INT                         -- v0.7.1: điểm đã cộng (giải POINTS)
);
CREATE UNIQUE INDEX ux_spin_order_no ON campaign_spins(campaign_id, order_id, spin_no);   -- thay uq_spin_order (v0.7.1)
ALTER TABLE vouchers ADD COLUMN allowed_phone TEXT;     -- v0.7.1: voucher quà vòng quay chỉ dùng với đúng SĐT (chuẩn hóa); NULL = không giới hạn
CREATE INDEX ix_vouchers_allowed_phone ON vouchers(allowed_phone) WHERE allowed_phone IS NOT NULL;
CREATE INDEX ix_spins_phone ON campaign_spins(campaign_id, phone);
CREATE UNIQUE INDEX ux_spins_pickup_code ON campaign_spins(pickup_code) WHERE pickup_code IS NOT NULL;
CREATE INDEX ix_spins_created ON campaign_spins(campaign_id, created_at);

CREATE TABLE campaign_numbers (                                -- B: số đã cấp; mỗi SĐT 1 số/chương trình
    id BIGSERIAL PRIMARY KEY, campaign_id BIGINT NOT NULL REFERENCES campaigns(id),
    number INT NOT NULL, full_name TEXT NOT NULL, phone TEXT NOT NULL, consent_at TIMESTAMPTZ NOT NULL, ip_hash TEXT,
    prize_id BIGINT REFERENCES campaign_prizes(id), state prize_state, announced_at TIMESTAMPTZ,
    fulfilled_by BIGINT REFERENCES users(id), fulfilled_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_campaign_number UNIQUE (campaign_id, number), CONSTRAINT uq_campaign_phone UNIQUE (campaign_id, phone)
);
CREATE INDEX ix_campaign_numbers_prize ON campaign_numbers(prize_id) WHERE prize_id IS NOT NULL;
CREATE INDEX ix_campaign_numbers_pickup ON campaign_numbers(state) WHERE state = 'PENDING_PICKUP';
CREATE INDEX ix_campaign_numbers_ip ON campaign_numbers(campaign_id, ip_hash);
-- Số B hiển thị đệm 0 theo số chữ số của number_max (0001–9999 -> "0237"). Job hằng giờ chuyển PENDING_PICKUP quá pickup_days sang EXPIRED.
-- ---------------------------------------------------------------------
-- 21b. v0.7.0 — chương trình C "Tặng quà khi mua" (TASK-P-01, migration 0270). Spec: docs/01-requirements/promo-gifts-lucky-draw.md mục 4, 12.
-- ---------------------------------------------------------------------
ALTER TABLE promotions
    ADD COLUMN min_order_amount BIGINT NOT NULL DEFAULT 0 CHECK (min_order_amount >= 0),   -- ngưỡng tổng tiền hàng (không tính quà)
    ADD COLUMN repeatable   BOOLEAN NOT NULL DEFAULT FALSE,                                  -- nhân bội: mua gấp k lần, tặng gấp k lần
    ADD COLUMN max_repeat   INT NOT NULL DEFAULT 1 CHECK (max_repeat >= 1),
    ADD COLUMN gift_quota   INT CHECK (gift_quota IS NULL OR gift_quota >= 0),               -- tổng số "bộ quà" (số lần k) được tặng; NULL = không giới hạn
    ADD COLUMN gift_given   INT NOT NULL DEFAULT 0 CHECK (gift_given >= 0),                  -- cộng trong TX tạo đơn, trừ lại khi hủy đơn web
    ADD COLUMN on_gift_out  TEXT NOT NULL DEFAULT 'SKIP' CHECK (on_gift_out IN ('SKIP','BLOCK')),
    ADD COLUMN stackable    BOOLEAN NOT NULL DEFAULT FALSE;                                   -- lưu sẵn; chưa có tác dụng tới khi có voucher (B-13)
CREATE TABLE promotion_buy_conditions (            -- điều kiện mua (AND): đủ min_qty của từng unit_id (đúng đơn vị bán)
    id           BIGSERIAL PRIMARY KEY,
    promotion_id BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    unit_id      BIGINT NOT NULL REFERENCES product_units(id),
    min_qty      INT NOT NULL CHECK (min_qty > 0),
    UNIQUE (promotion_id, unit_id)
);
CREATE INDEX ix_promo_buy_unit ON promotion_buy_conditions(unit_id);
CREATE TABLE promotion_gifts (
    id           BIGSERIAL PRIMARY KEY,
    promotion_id BIGINT NOT NULL REFERENCES promotions(id) ON DELETE CASCADE,
    unit_id      BIGINT NOT NULL REFERENCES product_units(id),
    qty          INT NOT NULL CHECK (qty > 0),
    UNIQUE (promotion_id, unit_id)
);
CREATE INDEX ix_promo_gift_unit ON promotion_gifts(unit_id);
-- promotion_items.gift_unit_id / gift_qty: DEPRECATED, đã chuyển sang 2 bảng trên (KM nhiều dòng quà được tách thành nhiều KM).
ALTER TABLE products
    ADD COLUMN promo_excluded BOOLEAN NOT NULL DEFAULT FALSE,   -- ND100: sữa thay thế sữa mẹ < 24 tháng; không là điều kiện/quà, không áp KM
    ADD COLUMN is_gift_only   BOOLEAN NOT NULL DEFAULT FALSE;   -- hàng quà tặng: nhập kho/lô/HSD bình thường nhưng không bán lẻ (POS lookup, storefront)
-- order_items.promotion_id, order_items.is_gift: đã có từ mục 9; dòng quà: unit_price=0, line_total=0, giá vốn FEFO vào cogs_amount.
CREATE INDEX ix_order_items_promotion ON order_items(promotion_id) WHERE promotion_id IS NOT NULL;
ALTER TABLE order_returns ADD COLUMN gift_deduction BIGINT NOT NULL DEFAULT 0 CHECK (gift_deduction >= 0);  -- giá bán lẻ quà khách không trả, đã trừ khỏi refund_amount
-- approval_tokens.action thêm 'GIFT_REMOVE' (bỏ/đổi quà tự chèn ở POS).

INSERT INTO warehouses(code, name) VALUES ('MAIN', 'Sỹ Mai Shop');
INSERT INTO member_tiers(code, name, min_spend_12m, earn_multiplier, sort_order) VALUES
  ('MEMBER','Thành viên',0,1.00,0), ('SILVER','Bạc',5000000,1.00,1), ('GOLD','Vàng',15000000,1.20,2), ('DIAMOND','Kim cương',40000000,1.50,3);  -- ngưỡng tạm, chờ chủ shop chốt
INSERT INTO cash_categories(name, direction, kind, is_opex) VALUES
  ('Tiền thuê mặt bằng','OUT','RECURRING',true), ('Tiền điện','OUT','RECURRING',true), ('Tiền nước','OUT','RECURRING',true),
  ('Internet/điện thoại','OUT','RECURRING',true), ('Lương nhân viên','OUT','RECURRING',true),
  ('Phí ship/vận chuyển','OUT','VARIABLE',true), ('Marketing/quảng cáo','OUT','VARIABLE',true), ('Bao bì/văn phòng phẩm','OUT','VARIABLE',true),
  ('Sửa chữa/bảo trì','OUT','VARIABLE',true), ('Chi khác','OUT','VARIABLE',true),
  ('Thu khác','IN','VARIABLE',true), ('Chủ shop rút tiền/bổ sung vốn','OUT','VARIABLE',false);
-- Thông tin shop thật (chủ shop cung cấp 07/12/2026) — hiển thị trên hóa đơn, footer storefront, trang giới thiệu
INSERT INTO settings(key, value) VALUES
  ('shop_name',          '"Sỹ Mai Shop"'),
  ('shop_owner_name',    '"Nguyễn Thị Mai"'),
  ('shop_address',       '"Thị Tứ Thọ Thành - Yên Thành - Nghệ An"'),
  ('shop_phone',         '"0965789728"'),
  ('shop_facebook_name', '"Nguyễn Mai"'),
  ('shop_facebook_url',  '"https://www.facebook.com/share/18cKb1k1kH/"'),
  ('shop_hours',         '""'),      -- chủ shop điền; rỗng = không hiển thị
  ('shop_zalo_url',      '""'),      -- chủ shop điền (link Zalo/OA)
  ('shop_messenger_url', '""'),      -- chủ shop điền (m.me/<page>); rỗng → nút Messenger dùng shop_facebook_url
  ('ocr_provider',       '"gemini"'),
  ('ocr_model',          '"gemini-2.5-flash-lite"'),
  ('ocr_daily_limit',    '30')
ON CONFLICT (key) DO NOTHING;

-- ---------------------------------------------------------------------
-- 22. v0.8.1 — nhật ký tin Zalo (migration 0301)
-- ---------------------------------------------------------------------
CREATE TABLE zalo_message_log (
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    kind     TEXT   NOT NULL CHECK (kind IN ('created','created_paid','paid')),
    sent_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (order_id, kind)
);

-- ---------------------------------------------------------------------
-- 21. v0.8.0 — hóa đơn điện tử (migration 0300_einvoices.sql; docs/06-integrations/einvoice.md mục 6)
-- ---------------------------------------------------------------------
CREATE TYPE einvoice_status AS ENUM ('PENDING','SUBMITTED','ISSUED','FAILED','NEEDS_ACTION','CANCELLED','SKIPPED');
CREATE TYPE einvoice_kind   AS ENUM ('ISSUE','REPLACE','ADJUST','CANCEL');   -- CANCEL chưa dùng (SePay không có API hủy)
CREATE TABLE einvoices (
    id              BIGSERIAL PRIMARY KEY,
    order_id        BIGINT NOT NULL REFERENCES orders(id),
    return_id       BIGINT REFERENCES order_returns(id),           -- bản sinh từ trả hàng
    parent_id       BIGINT REFERENCES einvoices(id),               -- hóa đơn gốc của REPLACE/ADJUST
    kind            einvoice_kind NOT NULL DEFAULT 'ISSUE',
    status          einvoice_status NOT NULL DEFAULT 'PENDING',
    provider        TEXT NOT NULL,                                  -- sepay | mock
    reference_code  TEXT NOT NULL UNIQUE,                           -- idempotency key: mã đơn; -R{n} thay thế; -DC{n} điều chỉnh
    tracking_code   TEXT,
    provider_state  JSONB NOT NULL DEFAULT '{}',                    -- {stage, tracking} để Check tiếp
    template_code   TEXT, series TEXT, invoice_no TEXT,
    lookup_code     TEXT, lookup_url TEXT, pdf_url TEXT, xml_url TEXT,
    total_amount    BIGINT NOT NULL DEFAULT 0 CHECK (total_amount >= 0),
    buyer           JSONB NOT NULL DEFAULT '{}',                    -- {name, tax_code, address, email, phone}; rỗng = Bán cho người tiêu dùng
    reason          TEXT,
    attempts        SMALLINT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT, last_error_code TEXT,
    issued_at       TIMESTAMPTZ,
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ux_einvoice_one_issue ON einvoices(order_id) WHERE kind = 'ISSUE' AND status <> 'CANCELLED';
CREATE INDEX ix_einvoice_due ON einvoices(next_attempt_at) WHERE status IN ('PENDING','SUBMITTED');
CREATE INDEX ix_einvoice_order ON einvoices(order_id);
CREATE INDEX ix_einvoice_status ON einvoices(status, created_at DESC);
ALTER TABLE orders ADD COLUMN einvoice_wanted BOOLEAN NOT NULL DEFAULT false;   -- khách/thu ngân yêu cầu xuất (chế độ ON_REQUEST)
ALTER TABLE orders ADD COLUMN einvoice_buyer  JSONB;
ALTER TABLE customers ADD COLUMN invoice_info JSONB;                            -- MST/tên đơn vị lưu để tự điền lần sau
