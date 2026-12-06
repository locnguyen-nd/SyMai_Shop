package catalog

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RefreshProductStats tính lại product_stats từ đơn COMPLETED trong 30 ngày gần nhất (đơn vị gốc).
// Idempotent: kết quả chỉ phụ thuộc dữ liệu đơn, chạy lại bao nhiêu lần cũng như nhau. Chạy trong 1 TX
// để tìm kiếm không thấy trạng thái nửa chừng. Trả số SP có doanh số trong cửa sổ.
func RefreshProductStats(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	tag, err := tx.Exec(ctx, `
INSERT INTO product_stats (product_id, qty_30d, orders_30d, last_sold_at, updated_at)
SELECT oi.product_id, sum(oi.qty * oi.factor)::int, count(DISTINCT o.id)::int,
       max(coalesce(o.completed_at, o.created_at)), now()
FROM order_items oi JOIN orders o ON o.id = oi.order_id
WHERE o.status = 'COMPLETED' AND coalesce(o.completed_at, o.created_at) >= now() - interval '30 days'
GROUP BY oi.product_id
ON CONFLICT (product_id) DO UPDATE
   SET qty_30d = EXCLUDED.qty_30d, orders_30d = EXCLUDED.orders_30d,
       last_sold_at = EXCLUDED.last_sold_at, updated_at = EXCLUDED.updated_at`)
	if err != nil {
		return 0, err
	}
	// SP không còn bán trong cửa sổ: về 0 (giữ last_sold_at cũ).
	if _, err := tx.Exec(ctx, `
UPDATE product_stats SET qty_30d = 0, orders_30d = 0, updated_at = now()
WHERE (qty_30d <> 0 OR orders_30d <> 0) AND product_id NOT IN (
  SELECT oi.product_id FROM order_items oi JOIN orders o ON o.id = oi.order_id
  WHERE o.status = 'COMPLETED' AND coalesce(o.completed_at, o.created_at) >= now() - interval '30 days')`); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}
