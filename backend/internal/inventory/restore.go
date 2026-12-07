package inventory

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// RestoreLine là số lượng (đơn vị gốc) hoàn về đúng một lô đã xuất.
type RestoreLine struct {
	BatchID   int64
	ProductID int64
	BaseQty   int64
}

// RestoreToBatches hoàn kho vào đúng lô gốc khi khách trả hàng (BR-07) trong TX của người gọi.
// Khóa product_stock tăng dần, rồi các lô theo (product_id, expiry_date NULLS LAST, id). Mỗi lô có đúng 1
// stock_movements type RETURN (ref_type=refType). Lô đã hết hạn (expiry < today) nhận hàng nhưng bị đặt is_blocked
// (không bao giờ trở lại bán được); lô đang bị khóa giữ nguyên khóa. product_stock đồng bộ = Σ lô.
// Các dòng cùng lô được gộp trước khi ghi.
func RestoreToBatches(ctx context.Context, tx pgx.Tx, today time.Time, lines []RestoreLine, refType string, refID, userID int64) error {
	agg := map[int64]RestoreLine{}
	for _, l := range lines {
		if l.BaseQty <= 0 {
			continue
		}
		a := agg[l.BatchID]
		a.BatchID, a.ProductID = l.BatchID, l.ProductID
		a.BaseQty += l.BaseQty
		agg[l.BatchID] = a
	}
	if len(agg) == 0 {
		return nil
	}
	pidSet := map[int64]struct{}{}
	ids := make([]int64, 0, len(agg))
	for id, l := range agg {
		ids = append(ids, id)
		pidSet[l.ProductID] = struct{}{}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	pids := make([]int64, 0, len(pidSet))
	for p := range pidSet {
		pids = append(pids, p)
	}
	if err := lockProductStock(ctx, tx, pids); err != nil {
		return err
	}
	// khóa lô theo thứ tự chuẩn (product_id, expiry_date, id)
	rows, err := tx.Query(ctx,
		`SELECT id FROM stock_batches WHERE id = ANY($1) ORDER BY product_id, expiry_date NULLS LAST, id FOR UPDATE`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	bq := make([]int32, len(ids))
	bp := make([]int64, len(ids))
	for i, id := range ids {
		bq[i], bp[i] = int32(agg[id].BaseQty), agg[id].ProductID
	}
	if _, err := tx.Exec(ctx,
		`UPDATE stock_batches b SET qty_on_hand = b.qty_on_hand + d.q,
		        is_blocked = b.is_blocked OR (b.expiry_date IS NOT NULL AND b.expiry_date < $3)
		   FROM unnest($1::bigint[], $2::int[]) AS d(id, q) WHERE b.id = d.id`, ids, bq, today); err != nil {
		return err
	}
	var uid *int64
	if userID > 0 {
		uid = &userID
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by)
		 SELECT d.id, d.pid, 'RETURN', d.q, $4, $5, $6 FROM unnest($1::bigint[], $2::bigint[], $3::int[]) AS d(id, pid, q)`,
		ids, bp, bq, refType, refID, uid); err != nil {
		return err
	}
	_, err = tx.Exec(ctx,
		`UPDATE product_stock s SET updated_at = now(),
		        qty_on_hand = COALESCE((SELECT SUM(b.qty_on_hand) FROM stock_batches b WHERE b.product_id = s.product_id AND b.warehouse_id = s.warehouse_id), 0)
		  WHERE s.warehouse_id = $2 AND s.product_id = ANY($1)`, pids, warehouseID)
	return err
}
