package inventory

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// StockShortage là một sản phẩm thiếu hàng (đơn vị gốc).
type StockShortage struct {
	ProductID int64
	Requested int64
	Available int64
}

// InsufficientStockError: không đủ tồn bán được (đã bỏ lô hết hạn/bị khóa) cho một hay nhiều sản phẩm.
type InsufficientStockError struct {
	ProductID int64
	Requested int64 // đơn vị gốc
	Available int64 // đơn vị gốc, chỉ tính lô còn hạn và không bị khóa
	// All liệt kê MỌI sản phẩm thiếu (phần tử đầu trùng ProductID/Requested/Available ở trên).
	All []StockShortage
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("inventory: insufficient stock for product %d: requested %d, available %d", e.ProductID, e.Requested, e.Available)
}

// FEFORequest là một dòng cần xuất (đơn vị gốc). Key do người gọi đặt (vd chỉ số dòng đơn) để nhận lại allocation.
type FEFORequest struct {
	Key       int
	ProductID int64
	BaseQty   int64
}

// Allocation là phần của một dòng được lấy từ một lô.
type Allocation struct {
	BatchID    int64
	BatchCode  string
	ExpiryDate *time.Time
	BaseQty    int64
	UnitCost   int64 // giá vốn / đơn vị gốc của lô
}

// LockProducts khóa product_stock theo product_id tăng dần (điểm khóa chính). Người gọi cần khóa khác
// (vd khách hàng) thì gọi hàm này trước để giữ đúng thứ tự khóa toàn hệ thống.
func LockProducts(ctx context.Context, tx pgx.Tx, productIDs []int64) error {
	return lockProductStock(ctx, tx, productIDs)
}

type fefoBatch struct {
	Allocation
	remain int64 // còn lại trong lô sau các allocation đã cấp
	taken  int64
}

// DeductFEFO trừ kho theo FEFO (BR-02) trong TX của người gọi: khóa product_stock tăng dần, rồi khóa các lô của
// từng sản phẩm theo (expiry_date NULLS LAST, received_at, id). Lô hết hạn (expiry < today) hoặc is_blocked bị bỏ qua.
// Một dòng có thể tách nhiều lô; nhiều dòng cùng sản phẩm lấy tuần tự theo thứ tự reqs.
// Mỗi lô bị đổi tồn có đúng 1 stock_movements (type SALE, qty_delta âm) gắn (refType, refID), và product_stock
// được đồng bộ = Σ lô. Không đủ hàng -> *InsufficientStockError (người gọi rollback). Kết quả theo thứ tự reqs.
func DeductFEFO(ctx context.Context, tx pgx.Tx, today time.Time, reqs []FEFORequest, refType string, refID, userID int64) ([][]Allocation, error) {
	out := make([][]Allocation, len(reqs))
	if len(reqs) == 0 {
		return out, nil
	}
	byProduct := map[int64][]int{}
	var pids []int64
	for i, r := range reqs {
		if r.BaseQty <= 0 {
			return nil, fmt.Errorf("inventory: DeductFEFO base qty must be > 0 (product %d)", r.ProductID)
		}
		if _, ok := byProduct[r.ProductID]; !ok {
			pids = append(pids, r.ProductID)
		}
		byProduct[r.ProductID] = append(byProduct[r.ProductID], i)
	}
	sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
	if err := lockProductStock(ctx, tx, pids); err != nil {
		return nil, err
	}

	// Khóa mọi lô bán được của các sản phẩm trong 1 truy vấn, thứ tự khóa = thứ tự ORDER BY.
	rows, err := tx.Query(ctx,
		`SELECT id, product_id, batch_code, expiry_date, unit_cost, qty_on_hand
		   FROM stock_batches
		  WHERE warehouse_id = $1 AND product_id = ANY($2) AND qty_on_hand > 0 AND NOT is_blocked
		    AND (expiry_date IS NULL OR expiry_date >= $3)
		  ORDER BY product_id, expiry_date NULLS LAST, received_at, id
		    FOR UPDATE`, warehouseID, pids, today)
	if err != nil {
		return nil, err
	}
	batches := map[int64][]*fefoBatch{}
	for rows.Next() {
		var pid int64
		var b fefoBatch
		var qty int32
		if err := rows.Scan(&b.BatchID, &pid, &b.BatchCode, &b.ExpiryDate, &b.UnitCost, &qty); err != nil {
			rows.Close()
			return nil, err
		}
		b.remain = int64(qty)
		batches[pid] = append(batches[pid], &b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Kiểm đủ hàng cho MỌI sản phẩm trước khi cấp phát, để báo đủ các dòng thiếu một lần.
	var short []StockShortage
	for _, pid := range pids {
		var avail, need int64
		for _, b := range batches[pid] {
			avail += b.remain
		}
		for _, i := range byProduct[pid] {
			need += reqs[i].BaseQty
		}
		if need > avail {
			short = append(short, StockShortage{ProductID: pid, Requested: need, Available: avail})
		}
	}
	if len(short) > 0 {
		return nil, &InsufficientStockError{ProductID: short[0].ProductID, Requested: short[0].Requested, Available: short[0].Available, All: short}
	}

	touched := map[int64]*fefoBatch{}
	var touchedOrder []int64
	for _, pid := range pids {
		list := batches[pid]
		for _, i := range byProduct[pid] {
			left := reqs[i].BaseQty
			for _, b := range list {
				if left == 0 {
					break
				}
				if b.remain == 0 {
					continue
				}
				take := min(left, b.remain)
				b.remain -= take
				b.taken += take
				left -= take
				a := b.Allocation
				a.BaseQty = take
				out[i] = append(out[i], a)
				if _, ok := touched[b.BatchID]; !ok {
					touched[b.BatchID] = b
					touchedOrder = append(touchedOrder, b.BatchID)
				}
			}
		}
	}

	bids := make([]int64, 0, len(touchedOrder))
	bpids := make([]int64, 0, len(touchedOrder))
	bq := make([]int32, 0, len(touchedOrder))
	// movements cần product_id của lô: dựng từ batches
	pidOf := map[int64]int64{}
	for pid, list := range batches {
		for _, b := range list {
			pidOf[b.BatchID] = pid
		}
	}
	for _, id := range touchedOrder {
		bids = append(bids, id)
		bpids = append(bpids, pidOf[id])
		bq = append(bq, int32(touched[id].taken))
	}
	if _, err := tx.Exec(ctx,
		`UPDATE stock_batches b SET qty_on_hand = b.qty_on_hand - d.q
		   FROM unnest($1::bigint[], $2::int[]) AS d(id, q) WHERE b.id = d.id`, bids, bq); err != nil {
		return nil, err
	}
	var uid *int64
	if userID > 0 {
		uid = &userID
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by)
		 SELECT d.id, d.pid, 'SALE', -d.q, $4, $5, $6 FROM unnest($1::bigint[], $2::bigint[], $3::int[]) AS d(id, pid, q)`,
		bids, bpids, bq, refType, refID, uid); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE product_stock s SET updated_at = now(),
		        qty_on_hand = COALESCE((SELECT SUM(b.qty_on_hand) FROM stock_batches b WHERE b.product_id = s.product_id AND b.warehouse_id = s.warehouse_id), 0)
		  WHERE s.warehouse_id = $2 AND s.product_id = ANY($1)`, pids, warehouseID); err != nil {
		return nil, err
	}
	return out, nil
}
