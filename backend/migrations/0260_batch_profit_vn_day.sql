-- +goose Up
-- B-11 (L-01): v_batch_profit.day theo ngày Việt Nam (UTC+7) thay vì múi giờ session DB, để báo cáo lãi theo ngày
-- khớp /reports/sales. Cột và kiểu giữ nguyên nên v_net_profit_month (0210) vẫn dùng được. Chạy lại an toàn.
CREATE OR REPLACE VIEW v_batch_profit AS
SELECT (o.completed_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date AS day, o.channel, b.id AS batch_id, b.batch_code, b.expiry_date,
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

-- +goose Down
-- Không hoàn tác (giữ nguyên định nghĩa mới).
SELECT 1;
