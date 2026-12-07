-- +goose Up
-- B-25 (spec v0.6.x, O-13/BR-19/BR-21): sổ quỹ thu chi. Bảng cash_categories/recurring_expenses/cash_entries đã có từ 0150;
-- migration này bổ sung danh mục mặc định, view sổ quỹ và lãi thực. Chạy lại an toàn.

INSERT INTO cash_categories(name, direction, kind, is_opex) VALUES
  ('Tiền thuê mặt bằng','OUT','RECURRING',true), ('Tiền điện','OUT','RECURRING',true), ('Tiền nước','OUT','RECURRING',true),
  ('Internet/điện thoại','OUT','RECURRING',true), ('Lương nhân viên','OUT','RECURRING',true),
  ('Phí ship/vận chuyển','OUT','VARIABLE',true), ('Marketing/quảng cáo','OUT','VARIABLE',true), ('Bao bì/văn phòng phẩm','OUT','VARIABLE',true),
  ('Sửa chữa/bảo trì','OUT','VARIABLE',true), ('Chi khác','OUT','VARIABLE',true),
  ('Thu khác','IN','VARIABLE',true), ('Chủ shop rút tiền/bổ sung vốn','OUT','VARIABLE',false)
ON CONFLICT (name) DO NOTHING;

CREATE INDEX IF NOT EXISTS ix_cash_entries_status ON cash_entries(status) WHERE status = 'PENDING';

CREATE OR REPLACE VIEW v_cashbook AS
  SELECT p.created_at AS at, (CASE p.method WHEN 'CASH' THEN 'CASH' ELSE 'BANK' END)::cash_account AS account,
         (CASE WHEN p.amount >= 0 THEN 'IN' ELSE 'OUT' END)::cash_direction AS direction, abs(p.amount) AS amount,
         (CASE WHEN p.order_id IS NULL THEN 'DEBT_PAYMENT' ELSE 'SALE' END) AS source, p.id AS ref_id
  FROM payments p WHERE p.method <> 'DEBT'
  UNION ALL
  SELECT sp.created_at, (CASE sp.method WHEN 'CASH' THEN 'CASH' ELSE 'BANK' END)::cash_account, 'OUT'::cash_direction, sp.amount, 'SUPPLIER_PAYMENT', sp.id
  FROM supplier_payments sp
  UNION ALL
  SELECT (ce.entry_date::timestamp AT TIME ZONE 'Asia/Ho_Chi_Minh'), ce.account, ce.direction, ce.amount, 'CASH_ENTRY', ce.id
  FROM cash_entries ce WHERE ce.status = 'POSTED';

-- Lãi thực = lãi gộp theo lô + thu khác − chi phí (trả NCC KHÔNG tính: giá vốn đã nằm trong lãi gộp)
CREATE OR REPLACE VIEW v_net_profit_month AS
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
       COALESCE(g.gross_profit,0)::bigint AS gross_profit, COALESCE(c.other_income,0)::bigint AS other_income, COALESCE(c.opex,0)::bigint AS opex,
       (COALESCE(g.gross_profit,0) + COALESCE(c.other_income,0) - COALESCE(c.opex,0))::bigint AS net_profit
FROM g FULL JOIN c ON c.month = g.month;

-- +goose Down
-- Không hoàn tác (giữ dữ liệu sổ quỹ).
SELECT 1;
