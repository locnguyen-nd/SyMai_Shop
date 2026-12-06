-- +goose Up
-- Nội dung = docs/03-database/schema.sql mục 1–9 (spec v0.2 trong v0.3), giữ nguyên; chỉ thêm marker goose.
-- Extension unaccent/pg_trgm/citext là trusted từ PG13: owner DB tạo được, không cần superuser.
-- =====================================================================
-- Sỹ Mai Shop — PostgreSQL 16 schema
-- Spec version: v0.3 (2026-12-06) — agent: plan
-- Quy ước: tiền = BIGINT (VND), số lượng tồn = INT theo ĐƠN VỊ GỐC,
--          thời gian = timestamptz (UTC), ngày HSD = date.
-- Changelog:
--   v0.1  Khởi tạo.
--   v0.2  Thêm phân hệ Marketing & nội dung (mục 9): banners, promotions, vouchers, posts, pages;
--         orders/order_items thêm cột voucher/promotion.
--   v0.3  Mục 10–13: thành viên & tích điểm, kiểm kê mobile theo lô, công nợ NCC, view lãi gộp theo lô.
--         Chỉ THÊM bảng/cột/view, không đổi bảng cũ → đặt ở migration 0002+.
-- =====================================================================

CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;

-- unaccent không IMMUTABLE → bọc lại để dùng trong index / generated column
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION f_unaccent(text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT AS
$$ SELECT lower(public.unaccent('public.unaccent'::regdictionary, $1)) $$;
-- +goose StatementEnd

-- ---------------------------------------------------------------------
-- 1. Người dùng & phân quyền
-- ---------------------------------------------------------------------
CREATE TYPE user_role AS ENUM ('OWNER','MANAGER','CASHIER','WAREHOUSE');

CREATE TABLE users (
    id              BIGSERIAL PRIMARY KEY,
    username        CITEXT NOT NULL UNIQUE,
    full_name       TEXT   NOT NULL,
    phone           TEXT,
    password_hash   TEXT   NOT NULL,
    pin_hash        TEXT,                          -- PIN duyệt nhanh (giảm giá, vượt hạn mức nợ)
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
    shipping_fee    BIGINT NOT NULL DEFAULT 0,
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
    channel         TEXT NOT NULL,                  -- messenger | zalo_oa | zns | sse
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

CREATE TYPE discount_kind AS ENUM ('PERCENT','AMOUNT','FREESHIP');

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

INSERT INTO warehouses(code, name) VALUES ('MAIN', 'Sỹ Mai Shop') ON CONFLICT DO NOTHING;

-- +goose Down
-- Chỉ dùng dev: xóa toàn bộ schema public.
DROP SCHEMA public CASCADE;
CREATE SCHEMA public;
