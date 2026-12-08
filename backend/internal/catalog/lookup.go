package catalog

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// SellableUnit theo openapi SellableUnit.
type SellableUnit struct {
	UnitID           int64   `json:"unit_id"`
	ProductID        int64   `json:"product_id"`
	ProductName      string  `json:"product_name"`
	UnitName         string  `json:"unit_name"`
	Factor           int     `json:"factor"`
	Price            int64   `json:"price"`
	AvailableBaseQty int     `json:"available_base_qty"`
	NearestExpiry    *string `json:"nearest_expiry"`
	ImageURL         *string `json:"image_url"`
}

// LookupStore tra cứu sản phẩm cho POS.
type LookupStore struct {
	pool *pgxpool.Pool
	r2   R2Config
}

// NewLookupStore tạo LookupStore.
func NewLookupStore(pool *pgxpool.Pool, r2 R2Config) *LookupStore {
	return &LookupStore{pool: pool, r2: r2}
}

// MountLookup gắn GET /pos/lookup (mọi role đã đăng nhập).
func MountLookup(v1 chi.Router, pool *pgxpool.Pool, tokens *auth.TokenManager, r2 R2Config) {
	h := &LookupHandler{Store: NewLookupStore(pool, r2)}
	v1.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tokens))
		g.Get("/pos/lookup", httpx.Handle(h.Lookup))
	})
}

// LookupHandler là HTTP handler của /pos/lookup.
type LookupHandler struct{ Store *LookupStore }

// Lookup: ?barcode= (PK lookup) hoặc ?q= (tìm không dấu).
func (h *LookupHandler) Lookup(w http.ResponseWriter, r *http.Request) error {
	qs := r.URL.Query()
	var items []SellableUnit
	switch {
	case strings.TrimSpace(qs.Get("barcode")) != "":
		u, err := h.Store.ByBarcode(r.Context(), strings.TrimSpace(qs.Get("barcode")))
		if err != nil {
			return err
		}
		items = []SellableUnit{*u}
	case qs.Has("q"):
		var err error
		if items, err = h.Store.Search(r.Context(), qs.Get("q")); err != nil {
			return err
		}
	default:
		return httpx.Validation(httpx.FieldError{Field: "q", Message: "barcode or q is required"})
	}
	if items == nil {
		items = []SellableUnit{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// lookupSelect: cột + join dùng chung. Tồn khả dụng = on_hand − reserved (tổng các kho);
// nearest_expiry = lô FEFO đầu tiên còn bán được và còn hạn (ngày theo Asia/Ho_Chi_Minh).
const lookupSelect = `
SELECT u.id, p.id, p.name, u.name, u.factor, u.price,
       coalesce(ps.avail, 0)::int,
       ne.expiry_date,
       p.images->0->>'key'
FROM products p
JOIN product_units u ON u.product_id = p.id
LEFT JOIN product_stats st ON st.product_id = p.id
LEFT JOIN LATERAL (
    SELECT sum(qty_on_hand - qty_reserved) AS avail FROM product_stock WHERE product_id = p.id
) ps ON true
LEFT JOIN LATERAL (
    SELECT b.expiry_date FROM stock_batches b
    WHERE b.product_id = p.id AND b.qty_on_hand > 0 AND NOT b.is_blocked
      AND b.expiry_date >= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date
    ORDER BY b.expiry_date, b.received_at LIMIT 1
) ne ON true`

// Giới hạn đầu vào tìm kiếm (B-03 review): chặn q dài làm regex/similarity tốn CPU.
const (
	maxQueryRunes = 40
	searchTimeout = 2 * time.Second
)

// searchSQL: $1 = query thô (đã cắt ≤ 40 ký tự). Chuẩn hóa + sinh token ngay trong SQL; mọi ký tự
// ngoài [a-z0-9] bị loại nên regex luôn an toàn. Token "mej" → \mm\w*e\w*j; tối đa 5 token.
//
// Hai tầng: (1) cand chọn đúng 20 ứng viên theo xếp hạng — còn tồn (available > 0) → khớp nguyên cụm →
// bán chạy 30 ngày (product_stats.qty_30d) → similarity → id; chỉ cần tổng tồn (tra theo product_id);
// (2) tầng ngoài mới LATERAL tìm lô FEFO gần nhất cho 20 dòng đó rồi giữ nguyên thứ tự xếp hạng.
const searchSQL = `
WITH q AS (SELECT btrim(f_unaccent($1::text)) AS n),
tk AS (
    SELECT coalesce(array_agg('\m' || substr(t, 1, 1) || regexp_replace(substr(t, 2), '(.)', '\\w*\1', 'g')), '{}'::text[]) AS a
    FROM (
        SELECT t FROM q, regexp_split_to_table(regexp_replace(q.n, '[^a-z0-9]+', ' ', 'g'), ' ') AS t
        WHERE t <> '' LIMIT 5
    ) x
),
cand AS (
    SELECT u.id AS uid, p.id AS pid, coalesce(ps.avail, 0)::int AS avail,
           (coalesce(ps.avail, 0) > 0) AS in_stock,
           (strpos(p.search_text, q.n) > 0) AS exact,
           coalesce(st.qty_30d, 0) AS sold,
           similarity(p.search_text, q.n) AS sim
    FROM q, tk, products p
    JOIN product_units u ON u.product_id = p.id
    LEFT JOIN product_stats st ON st.product_id = p.id
    LEFT JOIN LATERAL (
        SELECT sum(qty_on_hand - qty_reserved) AS avail FROM product_stock WHERE product_id = p.id
    ) ps ON true
    WHERE cardinality(tk.a) > 0 AND p.is_active AND u.is_base AND u.is_sellable AND NOT p.is_gift_only
      AND p.search_text ~ ALL (tk.a)
    ORDER BY in_stock DESC, exact DESC, sold DESC, sim DESC, p.id
    LIMIT 20
)
SELECT u.id, p.id, p.name, u.name, u.factor, u.price, c.avail, ne.expiry_date, p.images->0->>'key'
FROM cand c
JOIN products p ON p.id = c.pid
JOIN product_units u ON u.id = c.uid
LEFT JOIN LATERAL (
    SELECT b.expiry_date FROM stock_batches b
    WHERE b.product_id = p.id AND b.qty_on_hand > 0 AND NOT b.is_blocked
      AND b.expiry_date >= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date
    ORDER BY b.expiry_date, b.received_at LIMIT 1
) ne ON true
ORDER BY c.in_stock DESC, c.exact DESC, c.sold DESC, c.sim DESC, p.id`

const barcodeSQL = lookupSelect + `
JOIN barcodes b ON b.unit_id = u.id
WHERE b.code = $1 AND p.is_active AND u.is_sellable AND NOT p.is_gift_only`

func (s *LookupStore) scan(rows pgx.Rows) ([]SellableUnit, error) {
	defer rows.Close()
	var out []SellableUnit
	for rows.Next() {
		var (
			it  SellableUnit
			exp *time.Time
			key *string
		)
		if err := rows.Scan(&it.UnitID, &it.ProductID, &it.ProductName, &it.UnitName, &it.Factor, &it.Price,
			&it.AvailableBaseQty, &exp, &key); err != nil {
			return nil, err
		}
		if exp != nil {
			d := exp.Format("2006-01-02")
			it.NearestExpiry = &d
		}
		if key != nil && *key != "" {
			u := s.r2.PublicBaseURL + "/" + *key
			it.ImageURL = &u
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Search tìm theo tên/SKU không dấu, tối đa 20 kết quả.
func (s *LookupStore) Search(ctx context.Context, q string) ([]SellableUnit, error) {
	if r := []rune(q); len(r) > maxQueryRunes {
		q = string(r[:maxQueryRunes])
	}
	ctx, cancel := context.WithTimeout(ctx, searchTimeout) // server hủy truy vấn khi quá hạn
	defer cancel()
	rows, err := s.pool.Query(ctx, searchSQL, q)
	if err != nil {
		return nil, err
	}
	return s.scan(rows)
}

// ByBarcode trả đúng đơn vị gắn với mã vạch; 404 nếu không có/không bán được.
func (s *LookupStore) ByBarcode(ctx context.Context, code string) (*SellableUnit, error) {
	rows, err := s.pool.Query(ctx, barcodeSQL, code)
	if err != nil {
		return nil, err
	}
	items, err := s.scan(rows)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, httpx.NotFound("barcode not found")
	}
	return &items[0], nil
}
