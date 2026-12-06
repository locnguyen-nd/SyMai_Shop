package inventory

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

var adjustKinds = map[string]bool{"STOCKTAKE": true, "DAMAGE": true, "EXPIRED": true, "OPENING": true, "OTHER": true}

// AdjustmentItemInput là 1 dòng điều chỉnh (openapi /inventory/adjustments).
type AdjustmentItemInput struct {
	BatchID    *int64  `json:"batch_id"` // nil = lô theo (product_id, batch_code, expiry_date); chưa có thì tạo mới khi complete
	ProductID  int64   `json:"product_id"`
	BatchCode  string  `json:"batch_code"`
	ExpiryDate *string `json:"expiry_date"`
	ActualQty  int64   `json:"actual_qty"`
	UnitCost   *int64  `json:"unit_cost"` // chỉ dùng khi tạo lô mới
}

// AdjustmentInput là body POST /inventory/adjustments.
type AdjustmentInput struct {
	Kind   string                `json:"kind"`
	Reason string                `json:"reason"`
	Items  []AdjustmentItemInput `json:"items"`
}

// AdjustmentItem là dòng điều chỉnh trả ra.
type AdjustmentItem struct {
	ID         int64   `json:"id"`
	BatchID    *int64  `json:"batch_id"`
	ProductID  int64   `json:"product_id"`
	BatchCode  *string `json:"batch_code"`
	ExpiryDate *string `json:"expiry_date"`
	SystemQty  int64   `json:"system_qty"`
	ActualQty  int64   `json:"actual_qty"`
	UnitCost   *int64  `json:"unit_cost"`
}

// Adjustment là phiếu điều chỉnh trả ra.
type Adjustment struct {
	ID          int64            `json:"id"`
	Code        string           `json:"code"`
	Kind        string           `json:"kind"`
	Status      string           `json:"status"`
	Reason      string           `json:"reason"`
	CreatedBy   int64            `json:"created_by"`
	ApprovedBy  *int64           `json:"approved_by"`
	CompletedAt *time.Time       `json:"completed_at"`
	CreatedAt   time.Time        `json:"created_at"`
	Items       []AdjustmentItem `json:"items"`
}

// CreateAdjustment tạo phiếu điều chỉnh DRAFT; chưa đổi tồn. system_qty là ảnh chụp lúc lập (tham khảo),
// lúc complete được tính lại dưới khóa.
func (s *Service) CreateAdjustment(ctx context.Context, p auth.Principal, in AdjustmentInput) (*Adjustment, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if !adjustKinds[in.Kind] {
		return nil, fieldErr("kind", "must be one of STOCKTAKE, DAMAGE, EXPIRED, OPENING, OTHER")
	}
	if in.Reason == "" {
		return nil, fieldErr("reason", "reason is required")
	}
	if len(in.Reason) > 500 {
		return nil, fieldErr("reason", "too long (max 500)")
	}
	if len(in.Items) == 0 || len(in.Items) > maxItems {
		return nil, fieldErr("items", fmt.Sprintf("must have 1..%d items", maxItems))
	}
	var out *Adjustment
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		type resolved struct {
			productID int64
			batchID   *int64
			code      *string
			exp       *time.Time
			system    int64
			cost      *int64
		}
		res := make([]resolved, len(in.Items))
		seen := map[int64]bool{}
		for i, it := range in.Items {
			f := func(n string) string { return fmt.Sprintf("items[%d].%s", i, n) }
			if it.ActualQty < 0 || it.ActualQty > math.MaxInt32 {
				return fieldErr(f("actual_qty"), "must be >= 0")
			}
			if it.UnitCost != nil && (*it.UnitCost < 0 || *it.UnitCost > maxUnitCost) {
				return fieldErr(f("unit_cost"), "out of range")
			}
			if it.BatchID != nil {
				if seen[*it.BatchID] {
					return fieldErr(f("batch_id"), "duplicate batch in the same adjustment")
				}
				seen[*it.BatchID] = true
				var pid, qty int64
				if err := tx.QueryRow(ctx, `SELECT product_id, qty_on_hand FROM stock_batches WHERE id=$1`, *it.BatchID).Scan(&pid, &qty); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return fieldErr(f("batch_id"), "batch not found")
					}
					return err
				}
				if it.ProductID != 0 && it.ProductID != pid {
					return fieldErr(f("product_id"), "does not match batch")
				}
				res[i] = resolved{productID: pid, batchID: it.BatchID, system: qty}
				continue
			}
			// lô theo khóa tự nhiên
			var track bool
			if err := tx.QueryRow(ctx, `SELECT track_expiry FROM products WHERE id=$1`, it.ProductID).Scan(&track); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fieldErr(f("product_id"), "product not found")
				}
				return err
			}
			code, err := normBatchCode(f("batch_code"), it.BatchCode)
			if err != nil {
				return err
			}
			exp, err := parseDate(f("expiry_date"), it.ExpiryDate)
			if err != nil {
				return err
			}
			// HSD quá khứ được phép ở điều chỉnh (kiểm kê thấy hàng đã hết hạn); chỉ bắt buộc có HSD.
			exp, err = checkExpiry(f("expiry_date"), track, exp, s.Today(), true)
			if err != nil {
				return err
			}
			var bid *int64
			var qty int64
			var id int64
			err = tx.QueryRow(ctx,
				`SELECT id, qty_on_hand FROM stock_batches
				  WHERE warehouse_id=$1 AND product_id=$2 AND batch_code=$3 AND expiry_date IS NOT DISTINCT FROM $4::date`,
				warehouseID, it.ProductID, code, exp).Scan(&id, &qty)
			switch {
			case err == nil:
				bid = &id
			case errors.Is(err, pgx.ErrNoRows):
				if it.ActualQty == 0 {
					return fieldErr(f("actual_qty"), "a new batch needs actual_qty > 0")
				}
			default:
				return err
			}
			if bid != nil {
				if seen[*bid] {
					return fieldErr(f("batch_code"), "duplicate batch in the same adjustment")
				}
				seen[*bid] = true
			}
			res[i] = resolved{productID: it.ProductID, batchID: bid, code: &code, exp: exp, system: qty, cost: it.UnitCost}
		}

		code, err := nextCode(ctx, tx, "stock_adjustments", "DC", s.now())
		if err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO stock_adjustments (code, kind, reason, created_by) VALUES ($1,$2,$3,$4) RETURNING id`,
			code, in.Kind, in.Reason, p.UserID).Scan(&id); err != nil {
			return err
		}
		for i, it := range in.Items {
			r := res[i]
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_adjustment_items (adjustment_id, batch_id, product_id, batch_code, expiry_date, system_qty, actual_qty, unit_cost)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				id, r.batchID, r.productID, r.code, r.exp, r.system, it.ActualQty, r.cost); err != nil {
				return err
			}
		}
		out, err = loadAdjustment(ctx, tx, id)
		return err
	})
	return out, err
}

// CompleteAdjustment đưa qty_on_hand từng lô về actual_qty (ghi movement ADJUST = delta), cập nhật product_stock.
// Idempotent: phiếu COMPLETED trả lại kết quả cũ; CANCELLED -> 409.
func (s *Service) CompleteAdjustment(ctx context.Context, p auth.Principal, id int64) (*Adjustment, error) {
	var out *Adjustment
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status::text FROM stock_adjustments WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
			return notFoundOr(err, "adjustment")
		}
		switch status {
		case "COMPLETED":
			a, err := loadAdjustment(ctx, tx, id)
			out = a
			return err
		case "CANCELLED":
			return httpx.Conflict(httpx.CodeConflict, "Phiếu đã hủy", "a cancelled adjustment cannot be completed")
		}
		rows, err := tx.Query(ctx,
			`SELECT i.id, i.batch_id, i.product_id, i.batch_code, COALESCE(b.expiry_date, i.expiry_date), i.actual_qty, i.unit_cost
			   FROM stock_adjustment_items i LEFT JOIN stock_batches b ON b.id = i.batch_id
			  WHERE i.adjustment_id=$1
			  ORDER BY i.product_id, COALESCE(b.expiry_date, i.expiry_date) NULLS LAST, i.id`, id)
		if err != nil {
			return err
		}
		type item struct {
			id, productID, actual int64
			batchID               *int64
			code                  *string
			exp                   *time.Time
			cost                  *int64
		}
		var items []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.id, &it.batchID, &it.productID, &it.code, &it.exp, &it.actual, &it.cost); err != nil {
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
			return fieldErr("items", "adjustment has no items")
		}
		pids := make([]int64, len(items))
		for i, it := range items {
			pids[i] = it.productID
		}
		if err := lockProductStock(ctx, tx, pids); err != nil {
			return err
		}

		perProduct := map[int64]int64{}
		for _, it := range items {
			var batchID, cur int64
			if it.batchID != nil {
				batchID = *it.batchID
				err = tx.QueryRow(ctx, `SELECT qty_on_hand FROM stock_batches WHERE id=$1 FOR UPDATE`, batchID).Scan(&cur)
			} else {
				code := noLot
				if it.code != nil {
					code = *it.code
				}
				err = tx.QueryRow(ctx,
					`SELECT id, qty_on_hand FROM stock_batches
					  WHERE warehouse_id=$1 AND product_id=$2 AND batch_code=$3 AND expiry_date IS NOT DISTINCT FROM $4::date FOR UPDATE`,
					warehouseID, it.productID, code, it.exp).Scan(&batchID, &cur)
				if errors.Is(err, pgx.ErrNoRows) {
					var cost int64
					if it.cost != nil {
						cost = *it.cost
					}
					err = tx.QueryRow(ctx,
						`INSERT INTO stock_batches (warehouse_id, product_id, batch_code, expiry_date, unit_cost, qty_received, qty_on_hand)
						 VALUES ($1,$2,$3,$4,$5,$6,0) RETURNING id`,
						warehouseID, it.productID, code, it.exp, cost, it.actual).Scan(&batchID)
					cur = 0
				}
			}
			if err != nil {
				return notFoundOr(err, "batch")
			}
			delta := it.actual - cur
			if delta != 0 {
				if _, err := tx.Exec(ctx, `UPDATE stock_batches SET qty_on_hand=$2 WHERE id=$1`, batchID, it.actual); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx,
					`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by)
					 VALUES ($1,$2,'ADJUST',$3,'adjustment',$4,$5)`, batchID, it.productID, delta, id, p.UserID); err != nil {
					return err
				}
				perProduct[it.productID] += delta
			}
			if _, err := tx.Exec(ctx,
				`UPDATE stock_adjustment_items SET batch_id=$2, system_qty=$3 WHERE id=$1`, it.id, batchID, cur); err != nil {
				return err
			}
		}
		for _, pid := range uniqSorted(pids) {
			if d := perProduct[pid]; d != 0 {
				if _, err := tx.Exec(ctx,
					`UPDATE product_stock SET qty_on_hand = qty_on_hand + $3, updated_at = now() WHERE product_id=$1 AND warehouse_id=$2`,
					pid, warehouseID, d); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE stock_adjustments SET status='COMPLETED', approved_by=$2, completed_at=now() WHERE id=$1`, id, p.UserID); err != nil {
			return err
		}
		out, err = loadAdjustment(ctx, tx, id)
		return err
	})
	return out, err
}

func loadAdjustment(ctx context.Context, q queryer, id int64) (*Adjustment, error) {
	var a Adjustment
	err := q.QueryRow(ctx,
		`SELECT id, code, kind, status::text, reason, created_by, approved_by, completed_at, created_at
		   FROM stock_adjustments WHERE id=$1`, id).
		Scan(&a.ID, &a.Code, &a.Kind, &a.Status, &a.Reason, &a.CreatedBy, &a.ApprovedBy, &a.CompletedAt, &a.CreatedAt)
	if err != nil {
		return nil, notFoundOr(err, "adjustment")
	}
	a.CreatedAt = a.CreatedAt.UTC()
	if a.CompletedAt != nil {
		t := a.CompletedAt.UTC()
		a.CompletedAt = &t
	}
	rows, err := q.Query(ctx,
		`SELECT id, batch_id, product_id, batch_code, expiry_date, system_qty, actual_qty, unit_cost
		   FROM stock_adjustment_items WHERE adjustment_id=$1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	a.Items = []AdjustmentItem{}
	for rows.Next() {
		var it AdjustmentItem
		var exp *time.Time
		if err := rows.Scan(&it.ID, &it.BatchID, &it.ProductID, &it.BatchCode, &exp, &it.SystemQty, &it.ActualQty, &it.UnitCost); err != nil {
			return nil, err
		}
		it.ExpiryDate = fmtDate(exp)
		a.Items = append(a.Items, it)
	}
	return &a, rows.Err()
}
