package inventory

import (
	"context"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// Batch khớp openapi Batch; unit_cost chỉ có với OWNER.
type Batch struct {
	ID          int64   `json:"id"`
	ProductID   int64   `json:"product_id"`
	ProductName string  `json:"product_name"`
	BatchCode   string  `json:"batch_code"`
	ExpiryDate  *string `json:"expiry_date"`
	QtyOnHand   int64   `json:"qty_on_hand"`
	UnitCost    *int64  `json:"unit_cost,omitempty"`
	IsBlocked   bool    `json:"is_blocked"`
}

// NearExpiryBatch là Batch kèm bucket và số ngày còn lại.
type NearExpiryBatch struct {
	Batch
	Bucket   string `json:"bucket"`
	DaysLeft int    `json:"days_left"`
}

// LowStock là sản phẩm dưới tồn tối thiểu.
type LowStock struct {
	ProductID        int64  `json:"product_id"`
	Name             string `json:"name"`
	AvailableBaseQty int64  `json:"available_base_qty"`
	MinStock         int64  `json:"min_stock"`
	OnOrderBaseQty   int64  `json:"on_order_base_qty"` // đang đặt NCC: Σ(base_qty − received) của đơn SENT/PARTIAL (BR-22)
}

// Alerts là kết quả GET /inventory/alerts.
type Alerts struct {
	LowStock   []LowStock        `json:"low_stock"`
	NearExpiry []NearExpiryBatch `json:"near_expiry"`
}

// BatchFilter lọc GET /inventory/batches.
type BatchFilter struct {
	ProductID    *int64
	ExpiryBefore *time.Time
	IncludeEmpty bool

	// AfterID/Limit: phân trang cursor (id lô cuối trang trước). Limit=0 → không phân trang, tối đa maxBatchRows.
	AfterID int64
	Limit   int
}

const maxBatchRows = 1000

// ListBatches liệt kê lô (mặc định chỉ lô còn tồn), sắp theo product_id, HSD (NULL cuối), id.
func (s *Service) ListBatches(ctx context.Context, role auth.Role, f BatchFilter) ([]Batch, error) {
	fetch := maxBatchRows
	if f.Limit > 0 {
		fetch = f.Limit + 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT b.id, b.product_id, p.name, b.batch_code, b.expiry_date, b.qty_on_hand, b.unit_cost, b.is_blocked
		   FROM stock_batches b JOIN products p ON p.id = b.product_id
		  WHERE ($1::bigint IS NULL OR b.product_id = $1)
		    AND ($2::date IS NULL OR (b.expiry_date IS NOT NULL AND b.expiry_date < $2))
		    AND ($3 OR b.qty_on_hand > 0)
		    AND ($5::bigint = 0 OR (b.product_id, (b.expiry_date IS NULL), COALESCE(b.expiry_date, 'infinity'::date), b.id) >
		        (SELECT a.product_id, (a.expiry_date IS NULL), COALESCE(a.expiry_date, 'infinity'::date), a.id FROM stock_batches a WHERE a.id = $5))
		  ORDER BY b.product_id, b.expiry_date NULLS LAST, b.id
		  LIMIT $4`, f.ProductID, f.ExpiryBefore, f.IncludeEmpty, fetch, f.AfterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Batch{}
	for rows.Next() {
		var b Batch
		var exp *time.Time
		var cost int64
		if err := rows.Scan(&b.ID, &b.ProductID, &b.ProductName, &b.BatchCode, &exp, &b.QtyOnHand, &cost, &b.IsBlocked); err != nil {
			return nil, err
		}
		b.ExpiryDate = fmtDate(exp)
		if canSeeCost(role) {
			b.UnitCost = &cost
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetAlerts trả low_stock (available = on_hand - reserved <= min_stock) và near_expiry theo ngày giờ VN:
// EXPIRED: HSD < hôm nay; LT_90: HSD < hôm nay+90; LT_180: HSD < hôm nay+180 (khớp view v_near_expiry).
func (s *Service) GetAlerts(ctx context.Context, role auth.Role) (*Alerts, error) {
	out := &Alerts{LowStock: []LowStock{}, NearExpiry: []NearExpiryBatch{}}

	rows, err := s.pool.Query(ctx,
		`SELECT p.id, p.name, COALESCE(SUM(s.qty_on_hand - s.qty_reserved), 0)::bigint AS available, p.min_stock,
		        COALESCE((SELECT SUM(i.base_qty - i.received_base_qty) FROM purchase_order_items i JOIN purchase_orders o ON o.id = i.po_id
		                   WHERE i.product_id = p.id AND o.status IN ('SENT','PARTIAL')), 0)::bigint AS on_order
		   FROM products p LEFT JOIN product_stock s ON s.product_id = p.id
		  WHERE p.is_active
		  GROUP BY p.id, p.name, p.min_stock
		 HAVING COALESCE(SUM(s.qty_on_hand - s.qty_reserved), 0) <= p.min_stock
		  ORDER BY COALESCE(SUM(s.qty_on_hand - s.qty_reserved), 0) - p.min_stock, p.id
		  LIMIT $1`, maxBatchRows)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l LowStock
		if err := rows.Scan(&l.ProductID, &l.Name, &l.AvailableBaseQty, &l.MinStock, &l.OnOrderBaseQty); err != nil {
			rows.Close()
			return nil, err
		}
		out.LowStock = append(out.LowStock, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	today := s.Today()
	rows, err = s.pool.Query(ctx,
		`SELECT b.id, b.product_id, p.name, b.batch_code, b.expiry_date, b.qty_on_hand, b.unit_cost, b.is_blocked,
		        (b.expiry_date - $1::date) AS days_left
		   FROM stock_batches b JOIN products p ON p.id = b.product_id
		  WHERE b.qty_on_hand > 0 AND b.expiry_date IS NOT NULL AND b.expiry_date < $1::date + 180
		  ORDER BY b.expiry_date, b.id
		  LIMIT $2`, today, maxBatchRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n NearExpiryBatch
		var exp *time.Time
		var cost int64
		if err := rows.Scan(&n.ID, &n.ProductID, &n.ProductName, &n.BatchCode, &exp, &n.QtyOnHand, &cost, &n.IsBlocked, &n.DaysLeft); err != nil {
			return nil, err
		}
		n.ExpiryDate = fmtDate(exp)
		switch {
		case n.DaysLeft < 0:
			n.Bucket = "EXPIRED"
		case n.DaysLeft < 90:
			n.Bucket = "LT_90"
		default:
			n.Bucket = "LT_180"
		}
		if canSeeCost(role) {
			n.UnitCost = &cost
		}
		out.NearExpiry = append(out.NearExpiry, n)
	}
	return out, rows.Err()
}
