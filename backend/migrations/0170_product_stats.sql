-- +goose Up
-- B-24 / O-11 (spec v0.5): thống kê bán chạy cho xếp hạng tìm kiếm POS. Chạy lại an toàn (IF NOT EXISTS).
CREATE TABLE IF NOT EXISTS product_stats (
  product_id   BIGINT PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
  qty_30d      INT NOT NULL DEFAULT 0,               -- đơn vị gốc
  orders_30d   INT NOT NULL DEFAULT 0,
  last_sold_at TIMESTAMPTZ,
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS product_stats;
