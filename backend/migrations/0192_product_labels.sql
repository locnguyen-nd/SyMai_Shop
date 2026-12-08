-- +goose Up
-- S-01 (spec v0.6): nhãn sản phẩm có icon + liên kết SP. Số 0192 vì 0180 đã dùng cho order_refs. Chạy lại an toàn.

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_type WHERE typname = 'label_kind') THEN
        CREATE TYPE label_kind AS ENUM ('MANUAL','AUTO_FAR_EXPIRY');
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS product_labels (
    id           SERIAL PRIMARY KEY,
    code         TEXT NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9_]{2,40}$'),
    name         TEXT NOT NULL CHECK (char_length(name) BETWEEN 2 AND 30),
    description  TEXT CHECK (char_length(description) <= 140),
    icon_key     TEXT NOT NULL,
    color_key    TEXT NOT NULL DEFAULT 'brand',
    kind         label_kind NOT NULL DEFAULT 'MANUAL',
    auto_config  JSONB NOT NULL DEFAULT '{}',
    sort_order   INT NOT NULL DEFAULT 100,
    is_system    BOOLEAN NOT NULL DEFAULT FALSE,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS product_label_links (
    product_id   BIGINT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    label_id     INT    NOT NULL REFERENCES product_labels(id) ON DELETE CASCADE,
    source       TEXT   NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('MANUAL','AUTO')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, label_id)
);
CREATE INDEX IF NOT EXISTS ix_pll_label ON product_label_links(label_id);

INSERT INTO product_labels(code, name, description, icon_key, color_key, kind, auto_config, sort_order, is_system) VALUES
  ('far_expiry','Date xa','Hạn dùng còn từ 12 tháng trở lên','calendar-check','mint','AUTO_FAR_EXPIRY','{"min_months":12}',10,true),
  ('gift','Tặng quà','Có quà tặng kèm khi mua','gift','brand','MANUAL','{}',20,true),
  ('case_saving','Giá thùng tiết kiệm','Mua thùng rẻ hơn mua lẻ','package','amber','MANUAL','{}',30,true)
ON CONFLICT (code) DO NOTHING;

-- Backfill từ products.tags (FAR_EXPIRY → AUTO; GIFT/CASE_SAVING → MANUAL) rồi gỡ 3 giá trị khỏi tags.
INSERT INTO product_label_links (product_id, label_id, source)
SELECT p.id, l.id, CASE WHEN l.code = 'far_expiry' THEN 'AUTO' ELSE 'MANUAL' END
  FROM products p
  CROSS JOIN LATERAL unnest(p.tags) AS t(tag)
  JOIN product_labels l ON l.code = lower(t.tag)
 WHERE t.tag IN ('FAR_EXPIRY','GIFT','CASE_SAVING')
ON CONFLICT DO NOTHING;
UPDATE products SET tags = array_remove(array_remove(array_remove(tags, 'FAR_EXPIRY'), 'GIFT'), 'CASE_SAVING')
 WHERE tags && ARRAY['FAR_EXPIRY','GIFT','CASE_SAVING'];

-- +goose Down
-- Không hoàn tác (giữ dữ liệu nhãn).
SELECT 1;
