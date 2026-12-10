package inventory

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// ReceiptItemInput là 1 dòng phiếu nhập (openapi GoodsReceiptInput.items).
type ReceiptItemInput struct {
	UnitID     int64   `json:"unit_id"`
	Qty        int64   `json:"qty"`
	UnitCost   int64   `json:"unit_cost"` // giá nhập theo unit_id
	BatchCode  string  `json:"batch_code"`
	ExpiryDate *string `json:"expiry_date"`
}

// ReceiptInput là body POST /inventory/receipts.
type ReceiptInput struct {
	SupplierID      *int64             `json:"supplier_id"`
	Note            string             `json:"note"`
	PaidAmount      int64              `json:"paid_amount"`
	AllowPastExpiry bool               `json:"allow_past_expiry"` // chỉ OWNER
	Items           []ReceiptItemInput `json:"items"`
}

// ReceiptItem là dòng phiếu nhập trả ra.
type ReceiptItem struct {
	ID          int64   `json:"id"`
	ProductID   int64   `json:"product_id"`
	UnitID      int64   `json:"unit_id"`
	Qty         int64   `json:"qty"`
	BaseQty     int64   `json:"base_qty"`
	UnitCost    int64   `json:"unit_cost"`
	BatchCode   string  `json:"batch_code"`
	ExpiryDate  *string `json:"expiry_date"`
	BatchID     *int64  `json:"batch_id"`
	ProductName string  `json:"product_name"`
	ProductSKU  string  `json:"product_sku"`
	UnitName    string  `json:"unit_name"`
	POItemID    *int64  `json:"po_item_id"`
}

// Receipt là phiếu nhập trả ra.
type Receipt struct {
	ID           int64         `json:"id"`
	Code         string        `json:"code"`
	SupplierID   *int64        `json:"supplier_id"`
	Status       string        `json:"status"`
	TotalAmount  int64         `json:"total_amount"`
	PaidAmount   int64         `json:"paid_amount"`
	Note         *string       `json:"note"`
	CreatedBy    int64         `json:"created_by"`
	CompletedAt  *time.Time    `json:"completed_at"`
	CreatedAt    time.Time     `json:"created_at"`
	SupplierName *string       `json:"supplier_name"`
	POID         *int64        `json:"po_id"`
	ScanID       *int64        `json:"scan_id"`
	Items        []ReceiptItem `json:"items"`
}

type unitInfo struct {
	ProductID   int64
	Factor      int64
	TrackExpiry bool
}

// CreateReceipt tạo phiếu nhập DRAFT (chưa đụng tồn kho).
func (s *Service) CreateReceipt(ctx context.Context, p auth.Principal, in ReceiptInput) (*Receipt, error) {
	if len(in.Items) == 0 || len(in.Items) > maxItems {
		return nil, fieldErr("items", fmt.Sprintf("must have 1..%d items", maxItems))
	}
	if len(in.Note) > 1000 {
		return nil, fieldErr("note", "too long (max 1000)")
	}
	unitIDs := make([]int64, 0, len(in.Items))
	for _, it := range in.Items {
		unitIDs = append(unitIDs, it.UnitID)
	}
	var out *Receipt
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		units, err := loadUnits(ctx, tx, unitIDs)
		if err != nil {
			return err
		}
		today := s.Today()
		type row struct {
			unit    unitInfo
			baseQty int64
			code    string
			exp     *time.Time
		}
		rows := make([]row, len(in.Items))
		var total int64
		for i, it := range in.Items {
			f := func(n string) string { return fmt.Sprintf("items[%d].%s", i, n) }
			u, ok := units[it.UnitID]
			if !ok {
				return fieldErr(f("unit_id"), "unit not found")
			}
			if it.Qty < 1 || it.Qty > maxQty {
				return fieldErr(f("qty"), fmt.Sprintf("must be 1..%d", maxQty))
			}
			if it.UnitCost < 0 || it.UnitCost > maxUnitCost {
				return fieldErr(f("unit_cost"), "out of range")
			}
			base := it.Qty * u.Factor
			if base > math.MaxInt32 {
				return fieldErr(f("qty"), "base quantity too large")
			}
			code, err := normBatchCode(f("batch_code"), it.BatchCode)
			if err != nil {
				return err
			}
			exp, err := parseDate(f("expiry_date"), it.ExpiryDate)
			if err != nil {
				return err
			}
			exp, err = checkExpiry(f("expiry_date"), u.TrackExpiry, exp, today, in.AllowPastExpiry)
			if err != nil {
				return err
			}
			total += it.Qty * it.UnitCost
			rows[i] = row{u, base, code, exp}
		}
		if in.PaidAmount < 0 || in.PaidAmount > total {
			return fieldErr("paid_amount", "must be between 0 and total_amount")
		}
		if in.SupplierID != nil {
			var one int
			if err := tx.QueryRow(ctx, `SELECT 1 FROM suppliers WHERE id=$1`, *in.SupplierID).Scan(&one); err != nil {
				if err == pgx.ErrNoRows {
					return fieldErr("supplier_id", "supplier not found")
				}
				return err
			}
		}
		code, err := nextCode(ctx, tx, "goods_receipts", "PN", s.now())
		if err != nil {
			return err
		}
		var note *string
		if n := strings.TrimSpace(in.Note); n != "" {
			note = &n
		}
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO goods_receipts (code, supplier_id, total_amount, paid_amount, note, created_by)
			 VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			code, in.SupplierID, total, in.PaidAmount, note, p.UserID).Scan(&id); err != nil {
			return err
		}
		for i, it := range in.Items {
			r := rows[i]
			if _, err := tx.Exec(ctx,
				`INSERT INTO goods_receipt_items (receipt_id, product_id, unit_id, qty, base_qty, unit_cost, batch_code, expiry_date)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				id, r.unit.ProductID, it.UnitID, it.Qty, r.baseQty, it.UnitCost, r.code, r.exp); err != nil {
				return err
			}
		}
		out, err = loadReceipt(ctx, tx, id)
		return err
	})
	return out, err
}

// CompleteReceipt hoàn tất phiếu: tạo/cộng lô, ghi movement RECEIPT, cộng product_stock — 1 TX.
//
// Idempotent: phiếu đã COMPLETED trả lại kết quả cũ (200), không cộng lại; CANCELLED -> 409.
func (s *Service) CompleteReceipt(ctx context.Context, p auth.Principal, id int64, allowPast bool) (*Receipt, error) {
	var out *Receipt
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		var supplierID *int64
		var totalAmount, paidAmount int64
		if err := tx.QueryRow(ctx, `SELECT status::text, supplier_id, total_amount, paid_amount FROM goods_receipts WHERE id=$1 FOR UPDATE`, id).
			Scan(&status, &supplierID, &totalAmount, &paidAmount); err != nil {
			return notFoundOr(err, "receipt")
		}
		switch status {
		case "COMPLETED":
			r, err := loadReceipt(ctx, tx, id)
			out = r
			return err
		case "CANCELLED":
			return httpx.Conflict(httpx.CodeConflict, "Phiếu đã hủy", "a cancelled receipt cannot be completed")
		}

		// Dòng phiếu theo thứ tự khóa: product_id, HSD (NULL cuối), mã lô, id.
		rows, err := tx.Query(ctx,
			`SELECT i.id, i.product_id, i.qty, i.base_qty, i.unit_cost, i.batch_code, i.expiry_date, p.track_expiry
			   FROM goods_receipt_items i JOIN products p ON p.id = i.product_id
			  WHERE i.receipt_id=$1
			  ORDER BY i.product_id, i.expiry_date NULLS LAST, i.batch_code, i.id`, id)
		if err != nil {
			return err
		}
		type item struct {
			id, productID, qty, baseQty, unitCost int64
			code                                  string
			exp                                   *time.Time
			track                                 bool
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.productID, &it.qty, &it.baseQty, &it.unitCost, &it.code, &it.exp, &it.track); err != nil {
				rows.Close()
				return err
			}
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(items) == 0 {
			return fieldErr("items", "receipt has no items")
		}

		today := s.Today()
		pids := make([]int64, len(items))
		for i, it := range items {
			// Kiểm lại lúc complete: HSD có thể đã qua kể từ lúc lập phiếu, hoặc track_expiry đổi.
			exp, err := checkExpiry(fmt.Sprintf("items[%d].expiry_date", i), it.track, it.exp, today, allowPast)
			if err != nil {
				return err
			}
			items[i].exp = exp
			pids[i] = it.productID
		}
		if err := lockProductStock(ctx, tx, pids); err != nil {
			return err
		}

		perProduct := map[int64]int64{}
		for _, it := range items {
			var batchID, onHand, cost int64
			err := tx.QueryRow(ctx,
				`SELECT id, qty_on_hand, unit_cost FROM stock_batches
				  WHERE warehouse_id=$1 AND product_id=$2 AND batch_code=$3 AND expiry_date IS NOT DISTINCT FROM $4::date
				  FOR UPDATE`, warehouseID, it.productID, it.code, it.exp).Scan(&batchID, &onHand, &cost)
			// Giá vốn lô (đơn vị gốc), làm tròn half-up:
			//   lô mới: round(qty*unit_cost / base_qty); lô đã có: bình quân gia quyền theo tồn hiện tại.
			newValue := it.qty * it.unitCost
			switch err {
			case nil:
				avg := roundDiv(onHand*cost+newValue, onHand+it.baseQty)
				if _, err := tx.Exec(ctx,
					`UPDATE stock_batches SET qty_on_hand = qty_on_hand + $2, qty_received = qty_received + $2, unit_cost = $3 WHERE id=$1`,
					batchID, it.baseQty, avg); err != nil {
					return err
				}
			case pgx.ErrNoRows:
				if err := tx.QueryRow(ctx,
					`INSERT INTO stock_batches (warehouse_id, product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand, supplier_id)
					 VALUES ($1,$2,$3,$4,$5,$6,$6,$7) RETURNING id`,
					warehouseID, it.productID, it.code, it.exp, roundDiv(newValue, it.baseQty), it.baseQty, supplierID).Scan(&batchID); err != nil {
					return err
				}
			default:
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by)
				 VALUES ($1,$2,'RECEIPT',$3,'receipt',$4,$5)`, batchID, it.productID, it.baseQty, id, p.UserID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`UPDATE goods_receipt_items SET batch_id=$2, expiry_date=$3 WHERE id=$1`, it.id, batchID, it.exp); err != nil {
				return err
			}
			perProduct[it.productID] += it.baseQty
		}
		keys := make([]int64, 0, len(perProduct))
		for k := range perProduct {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
		for _, pid := range keys {
			if _, err := tx.Exec(ctx,
				`UPDATE product_stock SET qty_on_hand = qty_on_hand + $3, updated_at = now() WHERE product_id=$1 AND warehouse_id=$2`,
				pid, warehouseID, perProduct[pid]); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE goods_receipts SET status='COMPLETED', completed_at=now() WHERE id=$1`, id); err != nil {
			return err
		}
		// Công nợ NCC: phần chưa trả (total - paid) ghi sổ cái RECEIPT (dương = shop nợ thêm). Chỉ chạy 1 lần vì
		// phiếu COMPLETED đã return sớm ở trên.
		if supplierID != nil && totalAmount > paidAmount {
			if _, err := tx.Exec(ctx,
				`INSERT INTO supplier_debt_ledger (supplier_id, type, amount, receipt_id, created_by) VALUES ($1,'RECEIPT',$2,$3,$4)`,
				*supplierID, totalAmount-paidAmount, id, p.UserID); err != nil {
				return err
			}
		}
		if err := advancePurchaseOrder(ctx, tx, id); err != nil {
			return err
		}
		out, err = loadReceipt(ctx, tx, id)
		return err
	})
	return out, err
}

func loadUnits(ctx context.Context, q queryer, ids []int64) (map[int64]unitInfo, error) {
	rows, err := q.Query(ctx,
		`SELECT u.id, u.product_id, u.factor, p.track_expiry FROM product_units u JOIN products p ON p.id=u.product_id WHERE u.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]unitInfo{}
	for rows.Next() {
		var id int64
		var u unitInfo
		if err := rows.Scan(&id, &u.ProductID, &u.Factor, &u.TrackExpiry); err != nil {
			return nil, err
		}
		m[id] = u
	}
	return m, rows.Err()
}

func loadReceipt(ctx context.Context, q queryer, id int64) (*Receipt, error) {
	var r Receipt
	err := q.QueryRow(ctx,
		`SELECT g.id, g.code, g.supplier_id, g.status::text, g.total_amount, g.paid_amount, g.note, g.created_by, g.completed_at, g.created_at,
		        s.name, g.po_id, g.scan_id
		   FROM goods_receipts g LEFT JOIN suppliers s ON s.id = g.supplier_id WHERE g.id=$1`, id).
		Scan(&r.ID, &r.Code, &r.SupplierID, &r.Status, &r.TotalAmount, &r.PaidAmount, &r.Note, &r.CreatedBy, &r.CompletedAt, &r.CreatedAt,
			&r.SupplierName, &r.POID, &r.ScanID)
	if err != nil {
		return nil, notFoundOr(err, "receipt")
	}
	r.CreatedAt = r.CreatedAt.UTC()
	if r.CompletedAt != nil {
		t := r.CompletedAt.UTC()
		r.CompletedAt = &t
	}
	rows, err := q.Query(ctx,
		`SELECT i.id, i.product_id, i.unit_id, i.qty, i.base_qty, i.unit_cost, i.batch_code, i.expiry_date, i.batch_id,
		        p.name, p.sku, u.name, i.po_item_id
		   FROM goods_receipt_items i JOIN products p ON p.id = i.product_id JOIN product_units u ON u.id = i.unit_id
		  WHERE i.receipt_id=$1 ORDER BY i.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	r.Items = []ReceiptItem{}
	for rows.Next() {
		var it ReceiptItem
		var exp *time.Time
		if err := rows.Scan(&it.ID, &it.ProductID, &it.UnitID, &it.Qty, &it.BaseQty, &it.UnitCost, &it.BatchCode, &exp, &it.BatchID, &it.ProductName, &it.ProductSKU, &it.UnitName, &it.POItemID); err != nil {
			return nil, err
		}
		it.ExpiryDate = fmtDate(exp)
		r.Items = append(r.Items, it)
	}
	return &r, rows.Err()
}

// advancePurchaseOrder (B-27, BR-22): phiếu nhập gắn đơn đặt hàng (po_id) hoàn tất → cộng received_base_qty theo po_item_id,
// đơn chuyển PARTIAL (còn thiếu) hoặc RECEIVED (đủ). Khóa đơn FOR UPDATE; phiếu không gắn đơn thì bỏ qua.
func advancePurchaseOrder(ctx context.Context, tx pgx.Tx, receiptID int64) error {
	var poID *int64
	if err := tx.QueryRow(ctx, `SELECT po_id FROM goods_receipts WHERE id=$1`, receiptID).Scan(&poID); err != nil {
		return err
	}
	if poID == nil {
		return nil
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status::text FROM purchase_orders WHERE id=$1 FOR UPDATE`, *poID).Scan(&status); err != nil {
		return err
	}
	if status != "SENT" && status != "PARTIAL" {
		return nil
	}
	if _, err := tx.Exec(ctx,
		`UPDATE purchase_order_items poi SET received_base_qty = poi.received_base_qty + g.q
		   FROM (SELECT po_item_id, SUM(base_qty)::int AS q FROM goods_receipt_items
		          WHERE receipt_id=$1 AND po_item_id IS NOT NULL GROUP BY po_item_id) g
		  WHERE poi.id = g.po_item_id AND poi.po_id = $2`, receiptID, *poID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`UPDATE purchase_orders o SET status = CASE
		        WHEN (SELECT SUM(GREATEST(base_qty - received_base_qty, 0)) FROM purchase_order_items WHERE po_id=o.id) = 0 THEN 'RECEIVED'::po_status
		        ELSE 'PARTIAL'::po_status END
		  WHERE o.id=$1`, *poID)
	return err
}

// GetReceipt trả chi tiết phiếu nhập (header, NCC, po_id/scan_id, dòng kèm tên hàng/đơn vị/lô/HSD/giá).
func (s *Service) GetReceipt(ctx context.Context, id int64) (*Receipt, error) {
	return loadReceipt(ctx, s.pool, id)
}
