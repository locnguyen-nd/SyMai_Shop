package inventory

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

var suggestZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// Suggester phục vụ GET /inventory/receipt-suggestions (O-07).
type Suggester struct {
	pool *pgxpool.Pool
	Now  func() time.Time
}

// NewSuggester tạo Suggester.
func NewSuggester(pool *pgxpool.Pool) *Suggester { return &Suggester{pool: pool, Now: time.Now} }

// MountSuggestions gắn route cho OWNER+STAFF.
func MountSuggestions(r chi.Router, s *Suggester, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.Get("/inventory/receipt-suggestions", httpx.Handle(s.handle))
	})
}

// Suggestion là response. found=false khi SP chưa từng nhập (các trường còn lại null).
type Suggestion struct {
	Found            bool       `json:"found"`
	UnitID           *int64     `json:"unit_id"`
	Qty              *int64     `json:"qty"`
	UnitCost         *int64     `json:"unit_cost"`
	BatchCode        *string    `json:"batch_code"`
	SuggestedExpiry  *string    `json:"suggested_expiry"`
	LastReceivedAt   *time.Time `json:"last_received_at"`
	SupplierID       *int64     `json:"supplier_id"`
	SameSupplier     bool       `json:"same_supplier"`
	PriceChanged     bool       `json:"price_changed"`
	PriceVariancePct *float64   `json:"price_variance_pct"`
}

func qInt(r *http.Request, name string, required bool) (*int64, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		if required {
			return nil, httpx.Validation(httpx.FieldError{Field: name, Message: "required"})
		}
		return nil, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 || (required && n == 0) {
		return nil, httpx.Validation(httpx.FieldError{Field: name, Message: "must be a positive integer"})
	}
	return &n, nil
}

// batchCodeConvention: giữ NOLOT nếu lần trước không theo dõi lô; còn lại "L"+yyMMdd của ngày nhập.
func batchCodeConvention(last string, today time.Time) string {
	if last == "" || last == "NOLOT" {
		return "NOLOT"
	}
	return "L" + today.Format("060102")
}

func (s *Suggester) handle(w http.ResponseWriter, r *http.Request) error {
	pid, err := qInt(r, "product_id", true)
	if err != nil {
		return err
	}
	sid, err := qInt(r, "supplier_id", false)
	if err != nil {
		return err
	}
	newCost, err := qInt(r, "unit_cost", false) // tùy chọn: giá nhập đang gõ, để so lệch
	if err != nil {
		return err
	}
	var (
		out        Suggestion
		unit, qty  int64
		cost       int64
		batch      string
		shelf      *int32
		supplier   *int64
		completed  time.Time
		sameSupply bool
	)
	err = s.pool.QueryRow(r.Context(),
		`SELECT unit_id, qty, unit_cost, batch_code, shelf_days, supplier_id, completed_at,
		        (supplier_id IS NOT DISTINCT FROM $2::bigint) AND $2::bigint IS NOT NULL
		   FROM v_last_receipt_item WHERE product_id = $1
		  ORDER BY (supplier_id IS NOT DISTINCT FROM $2::bigint) DESC, completed_at DESC LIMIT 1`, *pid, sid).
		Scan(&unit, &qty, &cost, &batch, &shelf, &supplier, &completed, &sameSupply)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusOK, out)
		return nil
	}
	if err != nil {
		return err
	}
	today := s.Now().In(suggestZone)
	out = Suggestion{Found: true, UnitID: &unit, Qty: &qty, UnitCost: &cost, SupplierID: supplier, SameSupplier: sameSupply}
	bc := batchCodeConvention(batch, today)
	out.BatchCode = &bc
	if shelf != nil && *shelf > 0 {
		d := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(*shelf)).Format("2006-01-02")
		out.SuggestedExpiry = &d
	}
	lr := completed.UTC()
	out.LastReceivedAt = &lr
	if newCost != nil && cost > 0 {
		pct := float64(*newCost-cost) * 100 / float64(cost)
		out.PriceVariancePct = &pct
		thr := float64(auth.SettingInt(r.Context(), s.pool, "receipt_price_variance_pct"))
		out.PriceChanged = pct > thr || pct < -thr
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
