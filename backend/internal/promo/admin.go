package promo

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Service chứa nghiệp vụ admin /admin/gift-promotions và POS quote.
type Service struct{ pool *pgxpool.Pool }

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// CondOut là điều kiện mua trong GiftPromotion.
type CondOut struct {
	UnitID      int64  `json:"unit_id"`
	MinQty      int64  `json:"min_qty"`
	ProductName string `json:"product_name"`
	UnitName    string `json:"unit_name"`
}

// GiftOut là quà trong GiftPromotion.
type GiftOut struct {
	UnitID       int64  `json:"unit_id"`
	Qty          int64  `json:"qty"`
	ProductName  string `json:"product_name"`
	UnitName     string `json:"unit_name"`
	AvailableQty int64  `json:"available_qty"`
}

// GiftPromotion theo spec mục 12.
type GiftPromotion struct {
	ID             int64     `json:"id"`
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	Description    *string   `json:"description"`
	Channels       []string  `json:"channels"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	Priority       int       `json:"priority"`
	IsActive       bool      `json:"is_active"`
	MinOrderAmount int64     `json:"min_order_amount"`
	Repeatable     bool      `json:"repeatable"`
	MaxRepeat      int       `json:"max_repeat"`
	GiftQuota      *int      `json:"gift_quota"`
	GiftGiven      int       `json:"gift_given"`
	OnGiftOut      string    `json:"on_gift_out"`
	Stackable      bool      `json:"stackable"`
	BuyConditions  []CondOut `json:"buy_conditions"`
	Gifts          []GiftOut `json:"gifts"`
	Warnings       []string  `json:"warnings"`
}

// CondIn / GiftIn / Input là body POST/PUT.
type CondIn struct {
	UnitID int64 `json:"unit_id"`
	MinQty int64 `json:"min_qty"`
}

// GiftIn là một quà trong body.
type GiftIn struct {
	UnitID int64 `json:"unit_id"`
	Qty    int64 `json:"qty"`
}

// Input là body tạo/thay toàn bộ KM quà.
type Input struct {
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	Description    *string   `json:"description"`
	Channels       []string  `json:"channels"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	Priority       int       `json:"priority"`
	IsActive       *bool     `json:"is_active"`
	MinOrderAmount int64     `json:"min_order_amount"`
	Repeatable     bool      `json:"repeatable"`
	MaxRepeat      int       `json:"max_repeat"`
	GiftQuota      *int      `json:"gift_quota"`
	OnGiftOut      string    `json:"on_gift_out"`
	Stackable      bool      `json:"stackable"`
	BuyConditions  []CondIn  `json:"buy_conditions"`
	Gifts          []GiftIn  `json:"gifts"`
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func fieldErrs(errs []httpx.FieldError) error {
	if len(errs) == 0 {
		return nil
	}
	return httpx.Validation(errs...)
}

// normalize chuẩn hóa + kiểm hình dạng (không đụng DB).
func (in *Input) normalize() error {
	var errs []httpx.FieldError
	bad := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > 200 {
		bad("name", "required, max 200 characters")
	}
	in.Slug = strings.TrimSpace(in.Slug)
	if len(in.Slug) > 120 {
		bad("slug", "max 120 characters")
	}
	if in.StartsAt.IsZero() || in.EndsAt.IsZero() || !in.EndsAt.After(in.StartsAt) {
		bad("ends_at", "starts_at and ends_at required, ends_at must be after starts_at")
	}
	if len(in.Channels) == 0 {
		in.Channels = []string{"WEB", "POS"}
	}
	seenCh := map[string]bool{}
	for _, c := range in.Channels {
		if c != "WEB" && c != "POS" || seenCh[c] {
			bad("channels", "must be a unique subset of WEB, POS")
			break
		}
		seenCh[c] = true
	}
	if in.MinOrderAmount < 0 {
		bad("min_order_amount", "must be >= 0")
	}
	if in.MaxRepeat == 0 {
		in.MaxRepeat = 1
	}
	if in.MaxRepeat < 1 || in.MaxRepeat > 100 {
		bad("max_repeat", "must be 1..100")
	}
	if in.GiftQuota != nil && *in.GiftQuota < 0 {
		bad("gift_quota", "must be >= 0")
	}
	if in.OnGiftOut == "" {
		in.OnGiftOut = "SKIP"
	}
	if in.OnGiftOut != "SKIP" && in.OnGiftOut != "BLOCK" {
		bad("on_gift_out", "must be SKIP or BLOCK")
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		in.Description = &d
		if d == "" {
			in.Description = nil
		}
	}
	seen := map[int64]bool{}
	for i, c := range in.BuyConditions {
		f := fmt.Sprintf("buy_conditions[%d]", i)
		if c.UnitID <= 0 || seen[c.UnitID] {
			bad(f+".unit_id", "required and unique")
		}
		seen[c.UnitID] = true
		if c.MinQty < 1 || c.MinQty > 9999 {
			bad(f+".min_qty", "must be 1..9999")
		}
	}
	seen = map[int64]bool{}
	if len(in.Gifts) == 0 {
		bad("gifts", "at least 1 gift required")
	}
	for i, g := range in.Gifts {
		f := fmt.Sprintf("gifts[%d]", i)
		if g.UnitID <= 0 || seen[g.UnitID] {
			bad(f+".unit_id", "required and unique")
		}
		seen[g.UnitID] = true
		if g.Qty < 1 || g.Qty > 9999 {
			bad(f+".qty", "must be 1..9999")
		}
	}
	if len(in.BuyConditions) == 0 && in.MinOrderAmount == 0 {
		bad("buy_conditions", "need at least one buy condition or min_order_amount > 0")
	}
	return fieldErrs(errs)
}

// checkUnits kiểm đơn vị tồn tại và sản phẩm không bị promo_excluded (422 PROMO_EXCLUDED_PRODUCT).
func checkUnits(ctx context.Context, q Querier, in *Input) error {
	type ref struct {
		field string
		id    int64
		gift  bool
	}
	var refs []ref
	var ids []int64
	for i, c := range in.BuyConditions {
		refs = append(refs, ref{fmt.Sprintf("buy_conditions[%d].unit_id", i), c.UnitID, false})
		ids = append(ids, c.UnitID)
	}
	for i, g := range in.Gifts {
		refs = append(refs, ref{fmt.Sprintf("gifts[%d].unit_id", i), g.UnitID, true})
		ids = append(ids, g.UnitID)
	}
	rows, err := q.Query(ctx, `SELECT u.id, p.promo_excluded, p.is_active FROM product_units u JOIN products p ON p.id = u.product_id WHERE u.id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	type info struct{ excluded, active bool }
	have := map[int64]info{}
	for rows.Next() {
		var id int64
		var x info
		if err := rows.Scan(&id, &x.excluded, &x.active); err != nil {
			rows.Close()
			return err
		}
		have[id] = x
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []httpx.FieldError
	excluded := false
	for _, r := range refs {
		x, ok := have[r.id]
		switch {
		case !ok:
			errs = append(errs, httpx.FieldError{Field: r.field, Message: "unit not found"})
		case x.excluded:
			excluded = true
			errs = append(errs, httpx.FieldError{Field: r.field, Message: "product is excluded from promotions (promo_excluded)"})
		case r.gift && !x.active:
			errs = append(errs, httpx.FieldError{Field: r.field, Message: "gift product is inactive"})
		}
	}
	if len(errs) == 0 {
		return nil
	}
	e := httpx.Validation(errs...)
	if excluded {
		e.Code = CodePromoExcludedProd
		e.Title = "Sản phẩm bị loại khỏi khuyến mại (ND100)"
		e.Type = "https://api.symaishop.vn/errors/promo-excluded-product"
	}
	return e
}

func (s *Service) uniqueSlug(ctx context.Context, tx pgx.Tx, in *Input) error {
	base := catalog.Slugify(in.Slug)
	if base == "" {
		base = catalog.Slugify(in.Name)
	}
	if base == "" {
		base = "qua-tang"
	}
	for i := 1; i < 1000; i++ {
		cand := base
		if i > 1 {
			cand = fmt.Sprintf("%s-%d", base, i)
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM promotions WHERE slug = $1)`, cand).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			in.Slug = cand
			return nil
		}
	}
	return httpx.Conflict(httpx.CodeConflict, "Không tạo được slug", "slug space exhausted")
}

func writeChildren(ctx context.Context, tx pgx.Tx, id int64, in *Input) error {
	if _, err := tx.Exec(ctx, `DELETE FROM promotion_buy_conditions WHERE promotion_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM promotion_gifts WHERE promotion_id = $1`, id); err != nil {
		return err
	}
	for _, c := range in.BuyConditions {
		if _, err := tx.Exec(ctx, `INSERT INTO promotion_buy_conditions (promotion_id, unit_id, min_qty) VALUES ($1,$2,$3)`, id, c.UnitID, c.MinQty); err != nil {
			return err
		}
	}
	for _, g := range in.Gifts {
		if _, err := tx.Exec(ctx, `INSERT INTO promotion_gifts (promotion_id, unit_id, qty) VALUES ($1,$2,$3)`, id, g.UnitID, g.Qty); err != nil {
			return err
		}
	}
	return nil
}

// Create tạo KM quà (type GIFT).
func (s *Service) Create(ctx context.Context, userID int64, in Input) (*GiftPromotion, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	var id int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := checkUnits(ctx, tx, &in); err != nil {
			return err
		}
		if err := s.uniqueSlug(ctx, tx, &in); err != nil {
			return err
		}
		active := in.IsActive == nil || *in.IsActive
		if err := tx.QueryRow(ctx,
			`INSERT INTO promotions (slug, name, type, description, channels, starts_at, ends_at, priority, is_active, created_by,
			                         min_order_amount, repeatable, max_repeat, gift_quota, on_gift_out, stackable)
			 VALUES ($1,$2,'GIFT',$3,$4::text[]::order_channel[],$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
			in.Slug, in.Name, in.Description, in.Channels, in.StartsAt, in.EndsAt, in.Priority, active, userID,
			in.MinOrderAmount, in.Repeatable, in.MaxRepeat, in.GiftQuota, in.OnGiftOut, in.Stackable).Scan(&id); err != nil {
			return err
		}
		return writeChildren(ctx, tx, id, &in)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// Replace thay toàn bộ cấu hình KM (giữ gift_given).
func (s *Service) Replace(ctx context.Context, id int64, in Input) (*GiftPromotion, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var cur string
		var slug string
		var active bool
		if err := tx.QueryRow(ctx, `SELECT type::text, slug, is_active FROM promotions WHERE id = $1 FOR UPDATE`, id).Scan(&cur, &slug, &active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("promotion not found")
			}
			return err
		}
		if cur != "GIFT" {
			return httpx.NotFound("promotion not found")
		}
		if err := checkUnits(ctx, tx, &in); err != nil {
			return err
		}
		if in.Slug != "" && in.Slug != slug {
			var taken bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM promotions WHERE slug = $1 AND id <> $2)`, in.Slug, id).Scan(&taken); err != nil {
				return err
			}
			if taken {
				return httpx.Conflict(httpx.CodeConflict, "Slug đã tồn tại", "slug already used")
			}
			slug = in.Slug
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		if _, err := tx.Exec(ctx,
			`UPDATE promotions SET slug=$2, name=$3, description=$4, channels=$5::text[]::order_channel[], starts_at=$6, ends_at=$7, priority=$8, is_active=$9,
			        min_order_amount=$10, repeatable=$11, max_repeat=$12, gift_quota=$13, on_gift_out=$14, stackable=$15
			  WHERE id=$1`,
			id, slug, in.Name, in.Description, in.Channels, in.StartsAt, in.EndsAt, in.Priority, active,
			in.MinOrderAmount, in.Repeatable, in.MaxRepeat, in.GiftQuota, in.OnGiftOut, in.Stackable); err != nil {
			return err
		}
		return writeChildren(ctx, tx, id, &in)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// ListFilter lọc danh sách.
type ListFilter struct {
	Status string // ACTIVE | PAUSED | SCHEDULED | ENDED | ""
	Q      string
	Limit  int
	Cursor int64
}

// Get trả 1 KM.
func (s *Service) Get(ctx context.Context, id int64) (*GiftPromotion, error) {
	items, _, err := s.list(ctx, ListFilter{Limit: 1}, id)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, httpx.NotFound("promotion not found")
	}
	return &items[0], nil
}

// List trả danh sách (id giảm dần) và con trỏ.
func (s *Service) List(ctx context.Context, f ListFilter) ([]GiftPromotion, int64, error) {
	return s.list(ctx, f, 0)
}

func (s *Service) list(ctx context.Context, f ListFilter, onlyID int64) ([]GiftPromotion, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	where := []string{"p.type = 'GIFT'"}
	var args []any
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	if onlyID > 0 {
		where = append(where, "p.id = "+arg(onlyID))
	}
	if f.Cursor > 0 {
		where = append(where, "p.id < "+arg(f.Cursor))
	}
	switch f.Status {
	case "ACTIVE":
		where = append(where, "p.is_active AND p.starts_at <= now() AND p.ends_at > now()")
	case "PAUSED":
		where = append(where, "NOT p.is_active")
	case "SCHEDULED":
		where = append(where, "p.is_active AND p.starts_at > now()")
	case "ENDED":
		where = append(where, "p.ends_at <= now()")
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		a := arg("%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%")
		where = append(where, "(p.name ILIKE "+a+" OR p.slug ILIKE "+a+")")
	}
	rows, err := s.pool.Query(ctx,
		`SELECT p.id, p.slug, p.name, p.description, p.channels::text[], p.starts_at, p.ends_at, p.priority, p.is_active, p.min_order_amount,
		        p.repeatable, p.max_repeat, p.gift_quota, p.gift_given, p.on_gift_out, p.stackable
		   FROM promotions p WHERE `+strings.Join(where, " AND ")+` ORDER BY p.id DESC LIMIT `+arg(f.Limit+1), args...)
	if err != nil {
		return nil, 0, err
	}
	var out []GiftPromotion
	idx := map[int64]int{}
	for rows.Next() {
		var g GiftPromotion
		if err := rows.Scan(&g.ID, &g.Slug, &g.Name, &g.Description, &g.Channels, &g.StartsAt, &g.EndsAt, &g.Priority, &g.IsActive, &g.MinOrderAmount,
			&g.Repeatable, &g.MaxRepeat, &g.GiftQuota, &g.GiftGiven, &g.OnGiftOut, &g.Stackable); err != nil {
			rows.Close()
			return nil, 0, err
		}
		g.StartsAt, g.EndsAt = g.StartsAt.UTC(), g.EndsAt.UTC()
		g.BuyConditions, g.Gifts, g.Warnings = []CondOut{}, []GiftOut{}, []string{}
		out = append(out, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) > f.Limit {
		out = out[:f.Limit]
		next = out[len(out)-1].ID
	}
	if len(out) == 0 {
		return []GiftPromotion{}, 0, nil
	}
	ids := make([]int64, len(out))
	for i := range out {
		ids[i] = out[i].ID
		idx[out[i].ID] = i
	}
	buyValue := map[int64]int64{}
	crows, err := s.pool.Query(ctx,
		`SELECT c.promotion_id, c.unit_id, c.min_qty, p.name, u.name, u.price
		   FROM promotion_buy_conditions c JOIN product_units u ON u.id = c.unit_id JOIN products p ON p.id = u.product_id
		  WHERE c.promotion_id = ANY($1) ORDER BY c.id`, ids)
	if err != nil {
		return nil, 0, err
	}
	for crows.Next() {
		var pid, price int64
		var c CondOut
		var mq int32
		if err := crows.Scan(&pid, &c.UnitID, &mq, &c.ProductName, &c.UnitName, &price); err != nil {
			crows.Close()
			return nil, 0, err
		}
		c.MinQty = int64(mq)
		buyValue[pid] += c.MinQty * price
		out[idx[pid]].BuyConditions = append(out[idx[pid]].BuyConditions, c)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return nil, 0, err
	}
	giftValue := map[int64]int64{}
	grows, err := s.pool.Query(ctx,
		`SELECT g.promotion_id, g.unit_id, g.qty, p.name, u.name, u.price,
		        GREATEST(COALESCE((SELECT sum(b.qty_on_hand) FROM stock_batches b
		                            WHERE b.product_id = u.product_id AND NOT b.is_blocked
		                              AND (b.expiry_date IS NULL OR b.expiry_date >= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date)), 0)
		               - COALESCE((SELECT sum(s.qty_reserved) FROM product_stock s WHERE s.product_id = u.product_id), 0), 0) / u.factor
		   FROM promotion_gifts g JOIN product_units u ON u.id = g.unit_id JOIN products p ON p.id = u.product_id
		  WHERE g.promotion_id = ANY($1) ORDER BY g.id`, ids)
	if err != nil {
		return nil, 0, err
	}
	for grows.Next() {
		var pid, price, avail int64
		var g GiftOut
		var q int32
		if err := grows.Scan(&pid, &g.UnitID, &q, &g.ProductName, &g.UnitName, &price, &avail); err != nil {
			grows.Close()
			return nil, 0, err
		}
		g.Qty, g.AvailableQty = int64(q), avail
		giftValue[pid] += g.Qty * price
		out[idx[pid]].Gifts = append(out[idx[pid]].Gifts, g)
	}
	grows.Close()
	if err := grows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		g := &out[i]
		base := buyValue[g.ID]
		if base == 0 {
			base = g.MinOrderAmount
		}
		if base > 0 && giftValue[g.ID]*2 > base {
			g.Warnings = append(g.Warnings, WarnGiftValueOver50Pct)
		}
	}
	return out, next, nil
}

// SetActive tạm dừng/tiếp tục.
func (s *Service) SetActive(ctx context.Context, id int64, active bool) (*GiftPromotion, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE promotions SET is_active = $2 WHERE id = $1 AND type = 'GIFT'`, id, active)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, httpx.NotFound("promotion not found")
	}
	return s.Get(ctx, id)
}

// Delete xóa KM; đã có dòng quà thì 409 PROMOTION_IN_USE (chỉ được pause).
func (s *Service) Delete(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var typ string
		if err := tx.QueryRow(ctx, `SELECT type::text FROM promotions WHERE id = $1 FOR UPDATE`, id).Scan(&typ); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("promotion not found")
			}
			return err
		}
		if typ != "GIFT" {
			return httpx.NotFound("promotion not found")
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM order_items WHERE promotion_id = $1)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return httpx.Conflict(CodePromotionInUse, "Khuyến mãi đã có đơn dùng", "promotion has gift lines on orders; pause it instead")
		}
		_, err := tx.Exec(ctx, `DELETE FROM promotions WHERE id = $1`, id)
		return err
	})
}

// Stats là response /{id}/stats.
type Stats struct {
	GiftGiven   int   `json:"gift_given"`
	CostVND     int64 `json:"cost_vnd"`
	OrdersCount int64 `json:"orders_count"`
}

// Stats: gift_given, giá vốn quà đã xuất (trừ phần đã trả về kho), số đơn có quà (không tính đơn hủy).
func (s *Service) Stats(ctx context.Context, id int64) (*Stats, error) {
	var st Stats
	if err := s.pool.QueryRow(ctx, `SELECT gift_given FROM promotions WHERE id = $1 AND type = 'GIFT'`, id).Scan(&st.GiftGiven); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("promotion not found")
		}
		return nil, err
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM((b.base_qty - b.returned_qty)::bigint * b.unit_cost), 0)
		   FROM order_items oi JOIN order_item_batches b ON b.order_item_id = oi.id JOIN orders o ON o.id = oi.order_id
		  WHERE oi.promotion_id = $1 AND oi.is_gift AND o.status <> 'CANCELLED'`, id).Scan(&st.CostVND); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx,
		`SELECT count(DISTINCT oi.order_id) FROM order_items oi JOIN orders o ON o.id = oi.order_id
		  WHERE oi.promotion_id = $1 AND oi.is_gift AND o.status <> 'CANCELLED'`, id).Scan(&st.OrdersCount); err != nil {
		return nil, err
	}
	return &st, nil
}

// Release hoàn gift_given khi đơn bị hủy (gọi trong TX hủy, sau khi đã khóa product_stock). Số bộ quà k = qty dòng quà / qty cấu hình.
func Release(ctx context.Context, tx pgx.Tx, orderID int64) error {
	_, err := tx.Exec(ctx,
		`UPDATE promotions p SET gift_given = GREATEST(0, p.gift_given - x.k)
		   FROM (SELECT oi.promotion_id AS pid, max(oi.qty / pg.qty) AS k
		           FROM order_items oi JOIN promotion_gifts pg ON pg.promotion_id = oi.promotion_id AND pg.unit_id = oi.unit_id
		          WHERE oi.order_id = $1 AND oi.is_gift AND oi.promotion_id IS NOT NULL
		          GROUP BY oi.promotion_id ORDER BY oi.promotion_id) x
		  WHERE p.id = x.pid`, orderID)
	return err
}

// ---- HTTP ----

func (s *Service) hList(w http.ResponseWriter, r *http.Request) error {
	qs := r.URL.Query()
	f := ListFilter{Status: strings.ToUpper(qs.Get("status")), Q: qs.Get("q")}
	switch f.Status {
	case "", "ACTIVE", "PAUSED", "SCHEDULED", "ENDED":
	default:
		return httpx.Validation(httpx.FieldError{Field: "status", Message: "must be ACTIVE, PAUSED, SCHEDULED or ENDED"})
	}
	if v := qs.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return httpx.Validation(httpx.FieldError{Field: "limit", Message: "must be 1..200"})
		}
		f.Limit = n
	}
	if c := qs.Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		n, err2 := strconv.ParseInt(string(raw), 10, 64)
		if err != nil || err2 != nil || n <= 0 {
			return httpx.Validation(httpx.FieldError{Field: "cursor", Message: "invalid"})
		}
		f.Cursor = n
	}
	items, next, err := s.List(r.Context(), f)
	if err != nil {
		return err
	}
	var nc *string
	if next > 0 {
		c := base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(next, 10)))
		nc = &c
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nc})
	return nil
}

func (s *Service) hCreate(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	g, err := s.Create(r.Context(), p.UserID, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, g)
	return nil
}

func (s *Service) hGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	g, err := s.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, g)
	return nil
}

func (s *Service) hPut(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	g, err := s.Replace(r.Context(), id, in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, g)
	return nil
}

func (s *Service) hDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	if err := s.Delete(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) hPause(w http.ResponseWriter, r *http.Request) error  { return s.hActive(w, r, false) }
func (s *Service) hResume(w http.ResponseWriter, r *http.Request) error { return s.hActive(w, r, true) }

func (s *Service) hActive(w http.ResponseWriter, r *http.Request, active bool) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	g, err := s.SetActive(r.Context(), id, active)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, g)
	return nil
}

func (s *Service) hStats(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	st, err := s.Stats(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, st)
	return nil
}
