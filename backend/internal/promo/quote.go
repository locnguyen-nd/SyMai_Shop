package promo

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// QuoteItemIn là một dòng body quote.
type QuoteItemIn struct {
	UnitID int64 `json:"unit_id"`
	Qty    int64 `json:"qty"`
}

// QuoteIn là body POST /store/cart/quote và /pos/quote.
type QuoteIn struct {
	Items []QuoteItemIn `json:"items"`
}

// QuoteLine là dòng trong response quote.
type QuoteLine struct {
	UnitID      int64  `json:"unit_id"`
	Qty         int64  `json:"qty"`
	UnitPrice   int64  `json:"unit_price"`
	LineTotal   int64  `json:"line_total"`
	PromotionID *int64 `json:"promotion_id"`
}

// QuoteGift là dòng quà trong response quote.
type QuoteGift struct {
	PromotionID   int64   `json:"promotion_id"`
	PromotionName string  `json:"promotion_name"`
	ProductID     int64   `json:"product_id"`
	ProductName   string  `json:"product_name"`
	UnitID        int64   `json:"unit_id"`
	UnitName      string  `json:"unit_name"`
	Qty           int64   `json:"qty"`
	ImageURL      *string `json:"image_url"`
}

// Quote là response quote (spec mục 12).
type Quote struct {
	Lines          []QuoteLine `json:"lines"`
	Gifts          []QuoteGift `json:"gifts"`
	Hints          []Hint      `json:"hints"`
	Warnings       []Warning   `json:"warnings"`
	Subtotal       int64       `json:"subtotal"`
	DiscountAmount int64       `json:"discount_amount"`
	Total          int64       `json:"total"`
}

// ValidateQuoteIn kiểm hình dạng body (1..50 dòng, qty 1..99999) và gộp dòng trùng unit.
func ValidateQuoteIn(in *QuoteIn) ([]QuoteItemIn, error) {
	if len(in.Items) < 1 || len(in.Items) > 50 {
		return nil, httpx.Validation(httpx.FieldError{Field: "items", Message: "1..50 items required"})
	}
	pos := map[int64]int{}
	var out []QuoteItemIn
	for i, it := range in.Items {
		if it.UnitID <= 0 {
			return nil, httpx.Validation(httpx.FieldError{Field: "items[" + strconv.Itoa(i) + "].unit_id", Message: "required"})
		}
		if it.Qty < 1 || it.Qty > 99999 {
			return nil, httpx.Validation(httpx.FieldError{Field: "items[" + strconv.Itoa(i) + "].qty", Message: "must be 1..99999"})
		}
		if j, dup := pos[it.UnitID]; dup {
			out[j].Qty += it.Qty
			continue
		}
		pos[it.UnitID] = len(out)
		out = append(out, it)
	}
	return out, nil
}

// BuildQuote ghép response từ các dòng đã định giá và kết quả engine. imageURL đổi ImageKey thành URL (nil -> null).
func BuildQuote(lines []QuoteLine, res *Result, imageURL func(key string) string) Quote {
	q := Quote{Lines: lines, Gifts: []QuoteGift{}, Hints: []Hint{}, Warnings: []Warning{}}
	if q.Lines == nil {
		q.Lines = []QuoteLine{}
	}
	for _, l := range lines {
		q.Subtotal += l.LineTotal
	}
	q.Total = q.Subtotal
	if res == nil {
		return q
	}
	for _, g := range res.Gifts {
		qg := QuoteGift{PromotionID: g.PromotionID, PromotionName: g.PromotionName, ProductID: g.ProductID, ProductName: g.ProductName,
			UnitID: g.UnitID, UnitName: g.UnitName, Qty: g.Qty}
		if g.ImageKey != "" && imageURL != nil {
			u := imageURL(g.ImageKey)
			qg.ImageURL = &u
		}
		q.Gifts = append(q.Gifts, qg)
	}
	if res.Hints != nil {
		q.Hints = res.Hints
	}
	if res.Warnings != nil {
		q.Warnings = res.Warnings
	}
	return q
}

// PosQuote tính quote POS: giá = product_units.price, kênh POS (không trừ hàng giữ chỗ), bỏ SP is_gift_only.
func PosQuote(ctx context.Context, q Querier, items []QuoteItemIn, imageBase string) (*Quote, error) {
	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.UnitID
	}
	rows, err := q.Query(ctx,
		`SELECT u.id, u.price FROM product_units u JOIN products p ON p.id = u.product_id
		  WHERE u.id = ANY($1) AND u.is_sellable AND p.is_active AND NOT p.is_gift_only`, ids)
	if err != nil {
		return nil, err
	}
	price := map[int64]int64{}
	for rows.Next() {
		var id, pr int64
		if err := rows.Scan(&id, &pr); err != nil {
			rows.Close()
			return nil, err
		}
		price[id] = pr
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lines := make([]QuoteLine, 0, len(items))
	cart := make([]CartLine, 0, len(items))
	for i, it := range items {
		p, ok := price[it.UnitID]
		if !ok {
			return nil, httpx.Validation(httpx.FieldError{Field: "items[" + strconv.Itoa(i) + "].unit_id", Message: "unit not found or not sellable"})
		}
		lines = append(lines, QuoteLine{UnitID: it.UnitID, Qty: it.Qty, UnitPrice: p, LineTotal: it.Qty * p})
		cart = append(cart, CartLine{UnitID: it.UnitID, Qty: it.Qty, UnitPrice: p})
	}
	res, err := Apply(ctx, q, "POS", cart, IgnoreReserved())
	if err != nil {
		return nil, err
	}
	out := BuildQuote(lines, res, func(k string) string { return strings.TrimRight(imageBase, "/") + "/" + k })
	return &out, nil
}

// Mount gắn /pos/quote (OWNER/STAFF) và /admin/gift-promotions (OWNER) vào router /v1.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		g.With(auth.RequireRole(auth.RoleOwner, auth.RoleStaff)).Post("/pos/quote", httpx.Handle(svc.hPosQuote))
		g.Group(func(o chi.Router) {
			o.Use(auth.RequireRole(auth.RoleOwner))
			o.Get("/admin/gift-promotions", httpx.Handle(svc.hList))
			o.Post("/admin/gift-promotions", httpx.Handle(svc.hCreate))
			o.Get("/admin/gift-promotions/{id}", httpx.Handle(svc.hGet))
			o.Put("/admin/gift-promotions/{id}", httpx.Handle(svc.hPut))
			o.Delete("/admin/gift-promotions/{id}", httpx.Handle(svc.hDelete))
			o.Post("/admin/gift-promotions/{id}/pause", httpx.Handle(svc.hPause))
			o.Post("/admin/gift-promotions/{id}/resume", httpx.Handle(svc.hResume))
			o.Get("/admin/gift-promotions/{id}/stats", httpx.Handle(svc.hStats))
		})
	})
}

func (s *Service) hPosQuote(w http.ResponseWriter, r *http.Request) error {
	var in QuoteIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	items, err := ValidateQuoteIn(&in)
	if err != nil {
		return err
	}
	q, err := PosQuote(r.Context(), s.pool, items, os.Getenv("R2_PUBLIC_BASE_URL"))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, q)
	return nil
}
