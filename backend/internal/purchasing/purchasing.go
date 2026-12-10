// Package purchasing: đặt hàng NCC từ danh sách sắp hết, gửi đơn, nhận hàng thành phiếu nhập nháp (B-27, O-15, BR-22).
//
// Tiến độ nhận hàng (received_base_qty, PARTIAL/RECEIVED) được cập nhật ở inventory.CompleteReceipt cùng TX hoàn tất phiếu.
package purchasing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	maxItems   = 200
	maxQty     = 1_000_000
	maxCost    = 10_000_000_000
	dateFmt    = "2006-01-02"
	defaultCvr = 14
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// Service truy cập DB.
type Service struct {
	pool *pgxpool.Pool
	Now  func() time.Time
}

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, Now: time.Now} }

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

// Mount: xem/nhận hàng cho OWNER+STAFF; tạo/sửa/gửi/hủy chỉ OWNER.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		both := auth.RequireRole(auth.RoleOwner, auth.RoleStaff)
		owner := auth.RequireRole(auth.RoleOwner)
		g.With(both).Get("/purchase-orders", httpx.Handle(svc.hList))
		g.With(both).Get("/purchase-orders/{id}", httpx.Handle(svc.hGet))
		g.With(both).Post("/purchase-orders/{id}/receive", httpx.Handle(svc.hReceive))
		g.With(owner).Post("/purchase-orders", httpx.Handle(svc.hCreate))
		g.With(owner).Post("/purchase-orders/from-low-stock", httpx.Handle(svc.hFromLowStock))
		g.With(owner).Patch("/purchase-orders/{id}", httpx.Handle(svc.hPatch))
		g.With(owner).Post("/purchase-orders/{id}/send", httpx.Handle(svc.hSend))
		g.With(owner).Post("/purchase-orders/{id}/cancel", httpx.Handle(svc.hCancel))
	})
}

func principal(r *http.Request) (auth.Principal, error) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return p, httpx.Unauthorized("authentication required")
	}
	return p, nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func (s *Service) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// nextCode sinh mã chứng từ <prefix><yyMMdd><NNNN> an toàn đồng thời (advisory lock theo prefix+ngày).
func nextCode(ctx context.Context, tx pgx.Tx, table, prefix string, now time.Time) (string, error) {
	day := prefix + now.In(vnZone).Format("060102")
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "code:"+day); err != nil {
		return "", err
	}
	var n int
	q := fmt.Sprintf(`SELECT COALESCE(MAX(substring(code from %d)::int), 0) + 1 FROM %s WHERE code LIKE $1 AND code ~ $2`, len(day)+1, table)
	if err := tx.QueryRow(ctx, q, day+"%", "^"+day+`\d+$`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", day, n), nil
}

// ---------------------------------------------------------------- model

// Item là dòng đơn đặt hàng.
type Item struct {
	ID              int64  `json:"id"`
	ProductID       int64  `json:"product_id"`
	ProductName     string `json:"product_name"`
	UnitID          int64  `json:"unit_id"`
	UnitName        string `json:"unit_name"`
	Qty             int64  `json:"qty"`
	BaseQty         int64  `json:"base_qty"`
	EstUnitCost     *int64 `json:"est_unit_cost,omitempty"` // STAFF không thấy
	ReceivedBaseQty int64  `json:"received_base_qty"`
}

// Order là đơn đặt hàng NCC.
type Order struct {
	ID           int64      `json:"id"`
	Code         string     `json:"code"`
	SupplierID   int64      `json:"supplier_id"`
	SupplierName string     `json:"supplier_name"`
	Status       string     `json:"status"`
	ExpectedDate *string    `json:"expected_date"`
	Note         *string    `json:"note"`
	SentAt       *time.Time `json:"sent_at"`
	CreatedAt    time.Time  `json:"created_at"`
	Items        []Item     `json:"items"`
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func loadOrder(ctx context.Context, q queryer, id int64, role auth.Role) (*Order, error) {
	var o Order
	var exp *time.Time
	err := q.QueryRow(ctx, `SELECT o.id, o.code, o.supplier_id, s.name, o.status::text, o.expected_date, o.note, o.sent_at, o.created_at
	    FROM purchase_orders o JOIN suppliers s ON s.id = o.supplier_id WHERE o.id=$1`, id).
		Scan(&o.ID, &o.Code, &o.SupplierID, &o.SupplierName, &o.Status, &exp, &o.Note, &o.SentAt, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("purchase order not found")
	}
	if err != nil {
		return nil, err
	}
	if exp != nil {
		d := exp.Format(dateFmt)
		o.ExpectedDate = &d
	}
	rows, err := q.Query(ctx, `SELECT i.id, i.product_id, p.name, i.unit_id, u.name, i.qty, i.base_qty, i.est_unit_cost, i.received_base_qty
	    FROM purchase_order_items i JOIN products p ON p.id = i.product_id JOIN product_units u ON u.id = i.unit_id
	   WHERE i.po_id=$1 ORDER BY i.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	o.Items = []Item{}
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ID, &it.ProductID, &it.ProductName, &it.UnitID, &it.UnitName, &it.Qty, &it.BaseQty, &it.EstUnitCost, &it.ReceivedBaseQty); err != nil {
			return nil, err
		}
		if role != auth.RoleOwner {
			it.EstUnitCost = nil
		}
		o.Items = append(o.Items, it)
	}
	return &o, rows.Err()
}

// ---------------------------------------------------------------- input

type itemIn struct {
	ProductID   int64  `json:"product_id"`
	UnitID      int64  `json:"unit_id"`
	Qty         int64  `json:"qty"`
	EstUnitCost *int64 `json:"est_unit_cost"`
}

type orderIn struct {
	SupplierID   *int64    `json:"supplier_id"`
	ExpectedDate *string   `json:"expected_date"`
	Note         *string   `json:"note"`
	Items        *[]itemIn `json:"items"`
}

func parseExpected(v *string) (any, error) {
	if v == nil || *v == "" {
		return nil, nil
	}
	t, err := time.Parse(dateFmt, *v)
	if err != nil {
		return nil, bad("expected_date", "must be YYYY-MM-DD")
	}
	return t, nil
}

func cleanNote(v *string) (any, error) {
	if v == nil {
		return nil, nil
	}
	n := strings.TrimSpace(*v)
	if len(n) > 1000 {
		return nil, bad("note", "too long (max 1000)")
	}
	if n == "" {
		return nil, nil
	}
	return n, nil
}

type resolved struct {
	productID, unitID, qty, base int64
	cost                         *int64
}

func resolveItems(ctx context.Context, tx pgx.Tx, in []itemIn) ([]resolved, error) {
	if len(in) == 0 || len(in) > maxItems {
		return nil, bad("items", fmt.Sprintf("must have 1..%d items", maxItems))
	}
	out := make([]resolved, len(in))
	for i, it := range in {
		f := func(n string) string { return fmt.Sprintf("items[%d].%s", i, n) }
		if it.Qty < 1 || it.Qty > maxQty {
			return nil, bad(f("qty"), fmt.Sprintf("must be 1..%d", maxQty))
		}
		if it.EstUnitCost != nil && (*it.EstUnitCost < 0 || *it.EstUnitCost > maxCost) {
			return nil, bad(f("est_unit_cost"), "out of range")
		}
		var factor int64
		var active bool
		err := tx.QueryRow(ctx, `SELECT u.factor, p.is_active FROM product_units u JOIN products p ON p.id = u.product_id WHERE u.id=$1 AND u.product_id=$2`,
			it.UnitID, it.ProductID).Scan(&factor, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, bad(f("unit_id"), "unit not found for product")
		}
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, bad(f("product_id"), "product inactive")
		}
		out[i] = resolved{it.ProductID, it.UnitID, it.Qty, it.Qty * factor, it.EstUnitCost}
	}
	return out, nil
}

func insertItems(ctx context.Context, tx pgx.Tx, poID int64, items []resolved) error {
	for _, it := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_order_items (po_id, product_id, unit_id, qty, base_qty, est_unit_cost) VALUES ($1,$2,$3,$4,$5,$6)`,
			poID, it.productID, it.unitID, it.qty, it.base, it.cost); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) createDraft(ctx context.Context, tx pgx.Tx, p auth.Principal, supplierID int64, expected, note any, items []resolved) (int64, error) {
	var one int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM suppliers WHERE id=$1`, supplierID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, bad("supplier_id", "supplier not found")
		}
		return 0, err
	}
	code, err := nextCode(ctx, tx, "purchase_orders", "DH", s.Now())
	if err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO purchase_orders (code, supplier_id, expected_date, note, created_by) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		code, supplierID, expected, note, p.UserID).Scan(&id); err != nil {
		return 0, err
	}
	return id, insertItems(ctx, tx, id, items)
}

// ---------------------------------------------------------------- handlers

func (s *Service) hList(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var status any
	if v := r.URL.Query().Get("status"); v != "" {
		switch v {
		case "DRAFT", "SENT", "PARTIAL", "RECEIVED", "CANCELLED":
			status = v
		default:
			return bad("status", "invalid status")
		}
	}
	// limit/cursor tùy chọn (cursor = id đơn cuối trang trước); không gửi → mảng tối đa 200 đơn như cũ.
	pg, err := httpx.ParsePage(r.URL.Query(), 200, 200)
	if err != nil {
		return err
	}
	fetch := 200
	if pg.Paged {
		fetch = pg.Limit + 1
	}
	rows, err := s.pool.Query(r.Context(), `SELECT id FROM purchase_orders WHERE ($1::text IS NULL OR status::text = $1) AND ($2::bigint = 0 OR id < $2) ORDER BY id DESC LIMIT $3`, status, pg.After, fetch)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	keep, next := len(ids), (*string)(nil)
	if pg.Paged {
		keep, next = pg.Trim(len(ids), func(i int) int64 { return ids[i] })
		ids = ids[:keep]
	}
	out := make([]*Order, 0, len(ids))
	for _, id := range ids {
		o, err := loadOrder(r.Context(), s.pool, id, p.Role)
		if err != nil {
			return err
		}
		out = append(out, o)
	}
	if pg.Paged {
		httpx.WritePage(w, out, next)
		return nil
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) hGet(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	o, err := loadOrder(r.Context(), s.pool, id, p.Role)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}

func (s *Service) hCreate(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in orderIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.SupplierID == nil {
		return bad("supplier_id", "required")
	}
	if in.Items == nil {
		return bad("items", "required")
	}
	expected, err := parseExpected(in.ExpectedDate)
	if err != nil {
		return err
	}
	note, err := cleanNote(in.Note)
	if err != nil {
		return err
	}
	var o *Order
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		items, err := resolveItems(r.Context(), tx, *in.Items)
		if err != nil {
			return err
		}
		id, err := s.createDraft(r.Context(), tx, p, *in.SupplierID, expected, note, items)
		if err != nil {
			return err
		}
		o, err = loadOrder(r.Context(), tx, id, p.Role)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, o)
	return nil
}

// Unassigned là SP cần đặt nhưng chưa từng nhập (chưa biết NCC): chủ shop chọn tay.
type Unassigned struct {
	ProductID        int64  `json:"product_id"`
	Name             string `json:"name"`
	SuggestedBaseQty int64  `json:"suggested_base_qty"`
}

// hFromLowStock (BR-22): SL gợi ý = ceil(bán30/30 × cover) − tồn khả dụng − đang đặt, làm tròn lên theo ĐV nhập lần trước.
func (s *Service) hFromLowStock(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in struct {
		ProductIDs []int64 `json:"product_ids"`
		CoverDays  int     `json:"cover_days"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	if in.CoverDays == 0 {
		in.CoverDays = defaultCvr
	}
	if in.CoverDays < 1 || in.CoverDays > 180 {
		return bad("cover_days", "must be 1..180")
	}
	if len(in.ProductIDs) > 500 {
		return bad("product_ids", "too many")
	}
	var ids any
	if len(in.ProductIDs) > 0 {
		ids = in.ProductIDs
	}
	type sug struct {
		pid, supplier, unit, factor, base, cost int64
		name                                    string
	}
	var bySupplier = map[int64][]sug{}
	var order []int64
	out := struct {
		Orders     []*Order     `json:"orders"`
		Unassigned []Unassigned `json:"unassigned"`
	}{Orders: []*Order{}, Unassigned: []Unassigned{}}

	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT p.id, p.name,
			       GREATEST(COALESCE(sum(s.qty_on_hand - s.qty_reserved),0),0)::bigint AS avail,
			       p.min_stock, COALESCE(st.qty_30d,0)::bigint,
			       COALESCE((SELECT sum(i.base_qty - i.received_base_qty) FROM purchase_order_items i JOIN purchase_orders o ON o.id=i.po_id
			                  WHERE i.product_id=p.id AND o.status IN ('SENT','PARTIAL')),0)::bigint AS on_order,
			       COALESCE(lr.supplier_id,0), COALESCE(lr.unit_id,0), COALESCE(lr.factor,0)::bigint, COALESCE(lr.unit_cost,0)::bigint
			  FROM products p
			  LEFT JOIN product_stock s ON s.product_id = p.id
			  LEFT JOIN product_stats st ON st.product_id = p.id
			  LEFT JOIN LATERAL (
			        SELECT r.supplier_id, i.unit_id, i.unit_cost, u.factor
			          FROM goods_receipt_items i
			          JOIN goods_receipts r ON r.id = i.receipt_id AND r.status = 'COMPLETED' AND r.supplier_id IS NOT NULL
			          JOIN product_units u ON u.id = i.unit_id
			         WHERE i.product_id = p.id ORDER BY r.completed_at DESC, i.id DESC LIMIT 1) lr ON true
			 WHERE p.is_active AND ($1::bigint[] IS NULL OR p.id = ANY($1))
			 GROUP BY p.id, p.name, p.min_stock, st.qty_30d, lr.supplier_id, lr.unit_id, lr.unit_cost, lr.factor
			HAVING $1::bigint[] IS NOT NULL OR COALESCE(sum(s.qty_on_hand - s.qty_reserved),0) <= p.min_stock
			 ORDER BY p.id`, ids)
		if err != nil {
			return err
		}
		for rows.Next() {
			var pid, avail, minStock, q30, onOrder int64
			var name string
			var x sug
			if err := rows.Scan(&pid, &name, &avail, &minStock, &q30, &onOrder, &x.supplier, &x.unit, &x.factor, &x.cost); err != nil {
				rows.Close()
				return err
			}
			need := (q30*int64(in.CoverDays)+29)/30 - avail - onOrder // ceil(q30/30 × cover) − tồn − đang đặt
			if need <= 0 {
				continue
			}
			x.pid, x.name = pid, name
			if x.supplier == 0 || x.factor <= 0 {
				out.Unassigned = append(out.Unassigned, Unassigned{ProductID: pid, Name: name, SuggestedBaseQty: need})
				continue
			}
			units := (need + x.factor - 1) / x.factor
			x.base = units * x.factor
			if _, ok := bySupplier[x.supplier]; !ok {
				order = append(order, x.supplier)
			}
			bySupplier[x.supplier] = append(bySupplier[x.supplier], x)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, sid := range order {
			var items []resolved
			for _, x := range bySupplier[sid] {
				c := x.cost
				items = append(items, resolved{x.pid, x.unit, x.base / x.factor, x.base, &c})
			}
			id, err := s.createDraft(r.Context(), tx, p, sid, nil, nil, items)
			if err != nil {
				return err
			}
			o, err := loadOrder(r.Context(), tx, id, p.Role)
			if err != nil {
				return err
			}
			out.Orders = append(out.Orders, o)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func lockOrder(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	var status string
	err := tx.QueryRow(ctx, `SELECT status::text FROM purchase_orders WHERE id=$1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.NotFound("purchase order not found")
	}
	return status, err
}

func conflict(detail string) error {
	return httpx.Conflict(httpx.CodeConflict, "Trạng thái đơn không cho phép", detail)
}

// hPatch: DRAFT sửa tự do; SENT/PARTIAL khóa NCC + dòng hàng, chỉ sửa ghi chú/ngày dự kiến.
func (s *Service) hPatch(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in orderIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	note, err := cleanNote(in.Note)
	if err != nil {
		return err
	}
	expected, err := parseExpected(in.ExpectedDate)
	if err != nil {
		return err
	}
	var o *Order
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		status, err := lockOrder(r.Context(), tx, id)
		if err != nil {
			return err
		}
		switch status {
		case "DRAFT":
			if in.SupplierID != nil {
				var one int
				if err := tx.QueryRow(r.Context(), `SELECT 1 FROM suppliers WHERE id=$1`, *in.SupplierID).Scan(&one); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return bad("supplier_id", "supplier not found")
					}
					return err
				}
				if _, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET supplier_id=$2 WHERE id=$1`, id, *in.SupplierID); err != nil {
					return err
				}
			}
			if in.Items != nil {
				items, err := resolveItems(r.Context(), tx, *in.Items)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(r.Context(), `DELETE FROM purchase_order_items WHERE po_id=$1`, id); err != nil {
					return err
				}
				if err := insertItems(r.Context(), tx, id, items); err != nil {
					return err
				}
			}
		case "SENT", "PARTIAL":
			if in.SupplierID != nil || in.Items != nil {
				return conflict("sent order: only note and expected_date can change")
			}
		default:
			return conflict("order is " + status)
		}
		if in.Note != nil {
			if _, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET note=$2 WHERE id=$1`, id, note); err != nil {
				return err
			}
		}
		if in.ExpectedDate != nil {
			if _, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET expected_date=$2 WHERE id=$1`, id, expected); err != nil {
				return err
			}
		}
		o, err = loadOrder(r.Context(), tx, id, p.Role)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}

func orderText(o *Order) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ĐƠN ĐẶT HÀNG %s\nGửi: %s\n", o.Code, o.SupplierName)
	if o.ExpectedDate != nil {
		fmt.Fprintf(&b, "Cần hàng trước: %s\n", *o.ExpectedDate)
	}
	b.WriteString("\n")
	for i, it := range o.Items {
		fmt.Fprintf(&b, "%d. %s — %d %s\n", i+1, it.ProductName, it.Qty, it.UnitName)
	}
	if o.Note != nil {
		fmt.Fprintf(&b, "\nGhi chú: %s\n", *o.Note)
	}
	b.WriteString("\nSỹ Mai Shop xin cảm ơn.")
	return b.String()
}

// hSend: DRAFT → SENT, trả văn bản dán Zalo. pdf_url để null tới khi có dịch vụ PDF; gọi lại khi đã SENT trả lại văn bản.
func (s *Service) hSend(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var o *Order
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		status, err := lockOrder(r.Context(), tx, id)
		if err != nil {
			return err
		}
		switch status {
		case "DRAFT":
			var n int
			if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM purchase_order_items WHERE po_id=$1`, id).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return bad("items", "order has no items")
			}
			if _, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET status='SENT', sent_at=now() WHERE id=$1`, id); err != nil {
				return err
			}
		case "SENT":
		default:
			return conflict("order is " + status)
		}
		o, err = loadOrder(r.Context(), tx, id, p.Role)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": o.Status, "text": orderText(o), "pdf_url": nil, "order": o})
	return nil
}

// hReceive tạo phiếu nhập DRAFT điền sẵn phần còn thiếu của đơn (po_id/po_item_id); lô/HSD/SL thực nhập ở phiếu nhập.
func (s *Service) hReceive(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var out map[string]any
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		status, err := lockOrder(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if status != "SENT" && status != "PARTIAL" {
			return conflict("only SENT or PARTIAL orders can be received (order is " + status + ")")
		}
		var supplierID int64
		var poCode string
		if err := tx.QueryRow(r.Context(), `SELECT supplier_id, code FROM purchase_orders WHERE id=$1`, id).Scan(&supplierID, &poCode); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `SELECT i.id, i.product_id, i.unit_id, u.factor, i.base_qty - i.received_base_qty, COALESCE(i.est_unit_cost,0)
		    FROM purchase_order_items i JOIN product_units u ON u.id = i.unit_id
		   WHERE i.po_id=$1 AND i.base_qty > i.received_base_qty ORDER BY i.id`, id)
		if err != nil {
			return err
		}
		type line struct{ itemID, pid, unit, factor, remain, cost int64 }
		var lines []line
		for rows.Next() {
			var l line
			if err := rows.Scan(&l.itemID, &l.pid, &l.unit, &l.factor, &l.remain, &l.cost); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(lines) == 0 {
			return conflict("nothing left to receive")
		}
		var total int64
		for _, l := range lines {
			total += ((l.remain + l.factor - 1) / l.factor) * l.cost
		}
		code, err := nextCode(r.Context(), tx, "goods_receipts", "PN", s.Now())
		if err != nil {
			return err
		}
		var rid int64
		if err := tx.QueryRow(r.Context(), `INSERT INTO goods_receipts (code, supplier_id, total_amount, note, created_by, po_id)
		    VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, code, supplierID, total, "Nhận hàng theo đơn "+poCode, p.UserID, id).Scan(&rid); err != nil {
			return err
		}
		items := []map[string]any{}
		for _, l := range lines {
			qty := (l.remain + l.factor - 1) / l.factor
			if _, err := tx.Exec(r.Context(), `INSERT INTO goods_receipt_items (receipt_id, product_id, unit_id, qty, base_qty, unit_cost, po_item_id)
			    VALUES ($1,$2,$3,$4,$5,$6,$7)`, rid, l.pid, l.unit, qty, qty*l.factor, l.cost, l.itemID); err != nil {
				return err
			}
			it := map[string]any{"product_id": l.pid, "unit_id": l.unit, "qty": qty, "base_qty": qty * l.factor, "po_item_id": l.itemID}
			if p.Role == auth.RoleOwner {
				it["unit_cost"] = l.cost
			}
			items = append(items, it)
		}
		out = map[string]any{"id": rid, "code": code, "status": "DRAFT", "po_id": id, "supplier_id": supplierID, "items": items}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

// hCancel: hủy khi chưa nhận (không có phiếu nhập COMPLETED); các phiếu nhập nháp gắn đơn bị hủy theo.
func (s *Service) hCancel(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var o *Order
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		status, err := lockOrder(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if status != "DRAFT" && status != "SENT" && status != "PARTIAL" {
			return conflict("order is " + status)
		}
		var done int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM goods_receipts WHERE po_id=$1 AND status='COMPLETED'`, id).Scan(&done); err != nil {
			return err
		}
		if done > 0 {
			return conflict("order already has completed receipts")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE goods_receipts SET status='CANCELLED' WHERE po_id=$1 AND status='DRAFT'`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE purchase_orders SET status='CANCELLED' WHERE id=$1`, id); err != nil {
			return err
		}
		o, err = loadOrder(r.Context(), tx, id, p.Role)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, o)
	return nil
}
