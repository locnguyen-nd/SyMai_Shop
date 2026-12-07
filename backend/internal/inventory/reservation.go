package inventory

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Lý do giải phóng giữ chỗ (stock_reservations.release_reason).
const (
	ReleaseFulfilled = "FULFILLED"
	ReleaseCancelled = "CANCELLED"
	ReleaseExpired   = "EXPIRED"
)

// ReleaseReservations giải phóng mọi giữ chỗ còn hiệu lực của một đơn trong TX của người gọi:
// khóa product_stock theo product_id tăng dần, đánh dấu released_at/release_reason và trừ qty_reserved
// (không âm). Không đụng qty_on_hand / stock_batches. Trả số dòng giữ chỗ đã giải phóng.
// Người gọi nên đã khóa dòng orders (thứ tự khóa: orders -> product_stock -> stock_batches).
func ReleaseReservations(ctx context.Context, tx pgx.Tx, orderID int64, reason string) (int, error) {
	rows, err := tx.Query(ctx,
		`SELECT product_id FROM stock_reservations WHERE order_id = $1 AND released_at IS NULL ORDER BY product_id`, orderID)
	if err != nil {
		return 0, err
	}
	var pids []int64
	for rows.Next() {
		var p int64
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return 0, err
		}
		pids = append(pids, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(pids) == 0 {
		return 0, nil
	}
	if err := lockProductStock(ctx, tx, pids); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE product_stock s SET qty_reserved = GREATEST(s.qty_reserved - r.q, 0), updated_at = now()
		   FROM (SELECT product_id, SUM(base_qty)::int AS q FROM stock_reservations
		          WHERE order_id = $1 AND released_at IS NULL GROUP BY product_id) r
		  WHERE s.product_id = r.product_id AND s.warehouse_id = $2`, orderID, warehouseID); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx,
		`UPDATE stock_reservations SET released_at = now(), release_reason = $2 WHERE order_id = $1 AND released_at IS NULL`,
		orderID, reason)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
