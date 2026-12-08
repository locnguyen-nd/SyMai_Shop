package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// CodeInsufficientStock: trả NCC vượt tồn lô (openapi 409).
const CodeInsufficientStock = "INSUFFICIENT_STOCK"

const maxReturnTotal = 100_000_000_000_000 // chặn tràn khi cộng tiền trả NCC

// SupplierReturnItemInput là 1 dòng trả hàng NCC theo lô.
type SupplierReturnItemInput struct {
	BatchID  int64  `json:"batch_id"`
	BaseQty  int64  `json:"base_qty"`
	UnitCost *int64 `json:"unit_cost"` // mặc định = giá vốn lô
}

// SupplierReturnInput là body POST /suppliers/returns.
type SupplierReturnInput struct {
	SupplierID int64                     `json:"supplier_id"`
	Reason     string                    `json:"reason"`
	Items      []SupplierReturnItemInput `json:"items"`
}

// SupplierReturnItem là dòng trong response.
type SupplierReturnItem struct {
	BatchID  int64 `json:"batch_id"`
	BaseQty  int64 `json:"base_qty"`
	UnitCost int64 `json:"unit_cost"`
}

// SupplierReturn là response (openapi SupplierReturn).
type SupplierReturn struct {
	ID           int64                `json:"id"`
	Code         string               `json:"code"`
	SupplierID   int64                `json:"supplier_id"`
	Status       string               `json:"status"`
	TotalAmount  int64                `json:"total_amount"`
	Reason       *string              `json:"reason"`
	CreatedAt    time.Time            `json:"created_at"`
	BalanceAfter int64                `json:"balance_after"`
	Items        []SupplierReturnItem `json:"items"`
}

// CreateSupplierReturn trả hàng NCC theo lô trong 1 TX. Thứ tự khóa: product_stock (id tăng dần) -> stock_batches
// (product_id, expiry_date NULLS LAST, id) -> suppliers. Trừ đúng lô (movement SUPPLIER_RETURN), ghi sổ cái RETURN (âm).
func (s *Service) CreateSupplierReturn(ctx context.Context, p auth.Principal, in SupplierReturnInput, ip *netip.Addr) (*SupplierReturn, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.SupplierID <= 0 {
		return nil, fieldErr("supplier_id", "required")
	}
	if len([]rune(in.Reason)) > 500 {
		return nil, fieldErr("reason", "too long (max 500)")
	}
	if len(in.Items) == 0 || len(in.Items) > 100 {
		return nil, fieldErr("items", "must have 1..100 items")
	}
	seen := map[int64]bool{}
	bids := make([]int64, len(in.Items))
	for i, it := range in.Items {
		f := func(n string) string { return fmt.Sprintf("items[%d].%s", i, n) }
		if it.BatchID <= 0 {
			return nil, fieldErr(f("batch_id"), "required")
		}
		if seen[it.BatchID] {
			return nil, fieldErr(f("batch_id"), "duplicate batch in the same return")
		}
		seen[it.BatchID] = true
		bids[i] = it.BatchID
		if it.BaseQty < 1 || it.BaseQty > math.MaxInt32 {
			return nil, fieldErr(f("base_qty"), "must be >= 1")
		}
		if it.UnitCost != nil && (*it.UnitCost < 0 || *it.UnitCost > maxUnitCost) {
			return nil, fieldErr(f("unit_cost"), "out of range")
		}
	}
	var reasonArg any
	if in.Reason != "" {
		reasonArg = in.Reason
	}

	var out *SupplierReturn
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		// 1. sản phẩm của các lô -> khóa product_stock tăng dần
		rows, err := tx.Query(ctx, `SELECT DISTINCT product_id FROM stock_batches WHERE id = ANY($1)`, bids)
		if err != nil {
			return err
		}
		var pids []int64
		for rows.Next() {
			var pid int64
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				return err
			}
			pids = append(pids, pid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if err := lockProductStock(ctx, tx, pids); err != nil {
			return err
		}
		// 2. khóa lô theo thứ tự chuẩn
		type batch struct {
			productID, qty, cost int64
		}
		have := map[int64]batch{}
		var order []int64 // thứ tự khóa
		rows, err = tx.Query(ctx,
			`SELECT id, product_id, qty_on_hand, unit_cost FROM stock_batches WHERE id = ANY($1)
			  ORDER BY product_id, expiry_date NULLS LAST, id FOR UPDATE`, bids)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var b batch
			if err := rows.Scan(&id, &b.productID, &b.qty, &b.cost); err != nil {
				rows.Close()
				return err
			}
			have[id] = b
			order = append(order, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		// 3. nhà cung cấp
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM suppliers WHERE id=$1 FOR UPDATE`, in.SupplierID).Scan(&one); err != nil {
			return notFoundOr(err, "supplier")
		}
		// 4. kiểm tồn + tổng tiền
		var short []map[string]any
		var total int64
		byBatch := map[int64]SupplierReturnItemInput{}
		for _, it := range in.Items {
			byBatch[it.BatchID] = it
		}
		costs := map[int64]int64{}
		for i, it := range in.Items {
			b, ok := have[it.BatchID]
			if !ok {
				return fieldErr(fmt.Sprintf("items[%d].batch_id", i), "batch not found")
			}
			if it.BaseQty > b.qty {
				short = append(short, map[string]any{"batch_id": it.BatchID, "requested": it.BaseQty, "available": b.qty})
				continue
			}
			c := b.cost
			if it.UnitCost != nil {
				c = *it.UnitCost
			}
			costs[it.BatchID] = c
			if c > 0 && it.BaseQty > (maxReturnTotal-total)/c {
				return fieldErr("items", "total amount too large")
			}
			total += it.BaseQty * c
		}
		if len(short) > 0 {
			e := httpx.Conflict(CodeInsufficientStock, "Không đủ tồn trong lô để trả", "return quantity exceeds batch stock")
			e.Meta = map[string]any{"lines": short}
			return e
		}
		// 5. phiếu
		code, err := nextCode(ctx, tx, "supplier_returns", "TN", s.now())
		if err != nil {
			return err
		}
		out = &SupplierReturn{SupplierID: in.SupplierID, Status: "COMPLETED", TotalAmount: total, Items: make([]SupplierReturnItem, 0, len(in.Items))}
		if err := tx.QueryRow(ctx,
			`INSERT INTO supplier_returns (code, supplier_id, status, total_amount, reason, created_by, completed_at)
			 VALUES ($1,$2,'COMPLETED',$3,$4,$5, now()) RETURNING id, code, reason, created_at`,
			code, in.SupplierID, total, reasonArg, p.UserID).Scan(&out.ID, &out.Code, &out.Reason, &out.CreatedAt); err != nil {
			return err
		}
		out.CreatedAt = out.CreatedAt.UTC()
		perProduct := map[int64]int64{}
		for _, id := range order { // trừ theo thứ tự đã khóa
			it := byBatch[id]
			b := have[id]
			c := costs[id]
			if _, err := tx.Exec(ctx, `INSERT INTO supplier_return_items (return_id, batch_id, base_qty, unit_cost) VALUES ($1,$2,$3,$4)`,
				out.ID, id, it.BaseQty, c); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE stock_batches SET qty_on_hand = qty_on_hand - $2 WHERE id = $1`, id, it.BaseQty); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO stock_movements (batch_id, product_id, type, qty_delta, ref_type, ref_id, created_by)
				 VALUES ($1,$2,'SUPPLIER_RETURN',$3,'supplier_return',$4,$5)`, id, b.productID, -it.BaseQty, out.ID, p.UserID); err != nil {
				return err
			}
			perProduct[b.productID] += it.BaseQty
			out.Items = append(out.Items, SupplierReturnItem{BatchID: id, BaseQty: it.BaseQty, UnitCost: c})
		}
		for _, pid := range uniqSorted(pids) {
			if _, err := tx.Exec(ctx,
				`UPDATE product_stock SET qty_on_hand = qty_on_hand - $3, updated_at = now() WHERE product_id=$1 AND warehouse_id=$2`,
				pid, warehouseID, perProduct[pid]); err != nil {
				return err
			}
		}
		// 6. sổ cái công nợ NCC (RETURN, âm)
		if total > 0 {
			if _, err := tx.Exec(ctx,
				`INSERT INTO supplier_debt_ledger (supplier_id, type, amount, return_id, note, created_by) VALUES ($1,'RETURN',$2,$3,$4,$5)`,
				in.SupplierID, -total, out.ID, reasonArg, p.UserID); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0)::bigint FROM supplier_debt_ledger WHERE supplier_id=$1`, in.SupplierID).Scan(&out.BalanceAfter); err != nil {
			return err
		}
		after, _ := json.Marshal(map[string]any{"supplier_id": in.SupplierID, "code": out.Code, "total_amount": total, "lines": len(in.Items)})
		var ipArg any
		if ip != nil {
			ipArg = ip.String()
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,'supplier.return','supplier_return',$2,$3::jsonb,$4::inet)`,
			p.UserID, out.ID, string(after), ipArg)
		return err
	})
	return out, err
}

// CreateSupplierReturn: POST /suppliers/returns (OWNER, Idempotency-Key).
func (h *Handler) CreateSupplierReturn(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in SupplierReturnInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var ip *netip.Addr
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		x := a.Addr()
		ip = &x
	}
	ret, err := h.Svc.CreateSupplierReturn(r.Context(), p, in, ip)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, ret)
	return nil
}

// mountSupplierReturns gắn /suppliers/returns ở gốc /v1 (không nằm dưới /inventory).
func (h *Handler) mountSupplierReturns(r chi.Router, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner))
		if h.Idem != nil {
			g.Use(h.idemPerUser("supplier.return"))
		}
		g.Post("/suppliers/returns", httpx.Handle(h.CreateSupplierReturn))
	})
}
