package marketing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mã lỗi nghiệp vụ.
const (
	CodePromotionOverlap = "PROMOTION_OVERLAP"
	CodePromotionInUse   = "PROMOTION_IN_USE"
)

var promoTypes = map[string]bool{"ITEM_PRICE": true, "FLASH_SALE": true, "GIFT": true, "BUNDLE": true}

type promoItemIn struct {
	UnitID        int64  `json:"unit_id"`
	SalePrice     *int64 `json:"sale_price"`
	QtyLimit      *int64 `json:"qty_limit"`
	PerOrderLimit *int64 `json:"per_order_limit"`
	GiftUnitID    *int64 `json:"gift_unit_id"`
	GiftQty       *int64 `json:"gift_qty"`
}

type promoIn struct {
	Slug        *string       `json:"slug"`
	Name        *string       `json:"name"`
	Type        *string       `json:"type"`
	Description *string       `json:"description"`
	CoverKey    *string       `json:"cover_key"`
	Channels    []string      `json:"channels"`
	StartsAt    *time.Time    `json:"starts_at"`
	EndsAt      *time.Time    `json:"ends_at"`
	Priority    *int          `json:"priority"`
	IsActive    *bool         `json:"is_active"`
	Items       []promoItemIn `json:"items"`
}

// PromoItemOut là dòng của chương trình.
type PromoItemOut struct {
	UnitID        int64    `json:"unit_id"`
	ProductName   string   `json:"product_name"`
	UnitName      string   `json:"unit_name"`
	Price         int64    `json:"price"`
	SalePrice     *int64   `json:"sale_price"`
	QtyLimit      *int64   `json:"qty_limit"`
	SoldQty       int64    `json:"sold_qty"`
	PerOrderLimit *int64   `json:"per_order_limit"`
	Gift          *GiftOut `json:"gift"`
}

// GiftOut là quà tặng kèm.
type GiftOut struct {
	UnitID int64  `json:"unit_id"`
	Name   string `json:"name"`
	Qty    int64  `json:"qty"`
}

// PromotionOut là response admin.
type PromotionOut struct {
	ID          int64          `json:"id"`
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	Description *string        `json:"description"`
	CoverKey    *string        `json:"cover_key"`
	CoverURL    *string        `json:"cover_url"`
	Channels    []string       `json:"channels"`
	StartsAt    time.Time      `json:"starts_at"`
	EndsAt      time.Time      `json:"ends_at"`
	Priority    int            `json:"priority"`
	IsActive    bool           `json:"is_active"`
	Status      string         `json:"status"` // SCHEDULED | ACTIVE | ENDED | DISABLED
	HasOrders   bool           `json:"has_orders"`
	Items       []PromoItemOut `json:"items"`
	Warnings    []Warning      `json:"warnings,omitempty"`
}

// Warning là cảnh báo không chặn (vd giá sale thấp hơn giá vốn).
type Warning struct {
	Code    string `json:"code"`
	UnitID  int64  `json:"unit_id"`
	Message string `json:"message"`
}

func (in *promoIn) validate(fixedType string) error {
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" || len([]rune(*in.Name)) > 150 {
		return bad("name", "required, max 150 characters")
	}
	n := strings.TrimSpace(*in.Name)
	in.Name = &n
	if fixedType != "" {
		in.Type = &fixedType
	}
	if in.Type == nil || !promoTypes[*in.Type] {
		return bad("type", "must be ITEM_PRICE, FLASH_SALE, GIFT or BUNDLE")
	}
	if in.StartsAt == nil || in.EndsAt == nil {
		return bad("starts_at", "starts_at and ends_at are required")
	}
	if !in.EndsAt.After(*in.StartsAt) {
		return bad("ends_at", "must be after starts_at")
	}
	if len(in.Channels) == 0 {
		in.Channels = []string{"WEB", "POS"}
	}
	seen := map[string]bool{}
	for _, c := range in.Channels {
		if (c != "WEB" && c != "POS") || seen[c] {
			return bad("channels", "values must be unique WEB or POS")
		}
		seen[c] = true
	}
	in.Description = trimPtr(in.Description)
	in.CoverKey = trimPtr(in.CoverKey)
	if in.Slug != nil {
		sl := strings.TrimSpace(*in.Slug)
		if sl == "" {
			in.Slug = nil
		} else if sl != catalog.Slugify(sl) || len(sl) > 100 {
			return bad("slug", "lowercase letters, digits and dashes only")
		} else {
			in.Slug = &sl
		}
	}
	if len(in.Items) == 0 || len(in.Items) > 100 {
		return bad("items", "1..100 items required")
	}
	units := map[int64]bool{}
	for i, it := range in.Items {
		f := fmt.Sprintf("items[%d]", i)
		if it.UnitID <= 0 || units[it.UnitID] {
			return bad(f+".unit_id", "required and unique")
		}
		units[it.UnitID] = true
		if it.QtyLimit != nil && *it.QtyLimit <= 0 {
			return bad(f+".qty_limit", "must be > 0")
		}
		if it.PerOrderLimit != nil && *it.PerOrderLimit <= 0 {
			return bad(f+".per_order_limit", "must be > 0")
		}
		switch *in.Type {
		case "GIFT":
			if it.GiftUnitID == nil || *it.GiftUnitID <= 0 || it.GiftQty == nil || *it.GiftQty <= 0 {
				return bad(f+".gift_unit_id", "gift_unit_id and gift_qty are required for GIFT")
			}
		default:
			if it.SalePrice == nil || *it.SalePrice < 0 || *it.SalePrice > 100_000_000_000 {
				return bad(f+".sale_price", "required, >= 0")
			}
			if *in.Type == "FLASH_SALE" && it.QtyLimit == nil {
				return bad(f+".qty_limit", "required for FLASH_SALE")
			}
		}
	}
	return nil
}

const promoSelect = `SELECT id, slug, name, type::text, description, cover_key, channels::text[], starts_at, ends_at, priority, is_active,
	EXISTS (SELECT 1 FROM order_items oi WHERE oi.promotion_id = promotions.id) FROM promotions`

func (s *Service) scanPromo(row pgx.Row, now time.Time) (PromotionOut, error) {
	var p PromotionOut
	err := row.Scan(&p.ID, &p.Slug, &p.Name, &p.Type, &p.Description, &p.CoverKey, &p.Channels, &p.StartsAt, &p.EndsAt, &p.Priority, &p.IsActive, &p.HasOrders)
	if err != nil {
		return p, err
	}
	p.CoverURL = s.media(p.CoverKey)
	p.StartsAt, p.EndsAt = p.StartsAt.UTC(), p.EndsAt.UTC()
	switch {
	case !p.IsActive:
		p.Status = "DISABLED"
	case now.Before(p.StartsAt):
		p.Status = "SCHEDULED"
	case now.Before(p.EndsAt):
		p.Status = "ACTIVE"
	default:
		p.Status = "ENDED"
	}
	p.Items = []PromoItemOut{}
	return p, nil
}

type dbq interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func loadItems(ctx context.Context, q dbq, ids []int64) (map[int64][]PromoItemOut, error) {
	rows, err := q.Query(ctx, `SELECT pi.promotion_id, pi.unit_id, p.name, u.name, COALESCE(u.web_price, u.price), pi.sale_price, pi.qty_limit, pi.sold_qty,
	        pi.per_order_limit, gu.id, gp.name || ' (' || gu.name || ')', pi.gift_qty
	   FROM promotion_items pi
	   JOIN product_units u ON u.id = pi.unit_id JOIN products p ON p.id = u.product_id
	   LEFT JOIN product_units gu ON gu.id = pi.gift_unit_id LEFT JOIN products gp ON gp.id = gu.product_id
	  WHERE pi.promotion_id = ANY($1) ORDER BY pi.promotion_id, pi.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]PromoItemOut{}
	for rows.Next() {
		var pid int64
		var it PromoItemOut
		var ql, pol, gq *int32
		var sold int32
		var gid *int64
		var gname *string
		if err := rows.Scan(&pid, &it.UnitID, &it.ProductName, &it.UnitName, &it.Price, &it.SalePrice, &ql, &sold, &pol, &gid, &gname, &gq); err != nil {
			return nil, err
		}
		it.SoldQty = int64(sold)
		if ql != nil {
			v := int64(*ql)
			it.QtyLimit = &v
		}
		if pol != nil {
			v := int64(*pol)
			it.PerOrderLimit = &v
		}
		if gid != nil && gname != nil && gq != nil {
			it.Gift = &GiftOut{UnitID: *gid, Name: *gname, Qty: int64(*gq)}
		}
		out[pid] = append(out[pid], it)
	}
	return out, rows.Err()
}

func (s *Service) loadPromos(ctx context.Context, q dbq, where string, args ...any) ([]PromotionOut, error) {
	rows, err := q.Query(ctx, promoSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	now := s.Now().UTC()
	var out []PromotionOut
	var ids []int64
	for rows.Next() {
		p, err := s.scanPromo(rows, now)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, p)
		ids = append(ids, p.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return out, err
	}
	items, err := loadItems(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if it := items[out[i].ID]; it != nil {
			out[i].Items = it
		}
	}
	return out, nil
}

func (s *Service) listByType(w http.ResponseWriter, r *http.Request, fixed string) error {
	typ := fixed
	if typ == "" {
		typ = r.URL.Query().Get("type")
	}
	status := strings.ToUpper(r.URL.Query().Get("status"))
	limit, offset := listLimit(r)
	ps, err := s.loadPromos(r.Context(), s.pool, `WHERE ($1 = '' OR type::text = $1) ORDER BY starts_at DESC, id DESC LIMIT $2 OFFSET $3`, typ, limit, offset)
	if err != nil {
		return err
	}
	if ps == nil {
		ps = []PromotionOut{}
	}
	if status != "" {
		f := ps[:0]
		for _, p := range ps {
			if p.Status == status {
				f = append(f, p)
			}
		}
		ps = f
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": ps})
	return nil
}

func (s *Service) getByID(ctx context.Context, q dbq, id int64, fixed string) (*PromotionOut, error) {
	ps, err := s.loadPromos(ctx, q, `WHERE id = $1 AND ($2 = '' OR type::text = $2)`, id, fixed)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, httpx.NotFound("promotion not found")
	}
	return &ps[0], nil
}

func (s *Service) listPromotions(w http.ResponseWriter, r *http.Request) error {
	return s.listByType(w, r, "")
}

func (s *Service) getPromotion(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, err := s.getByID(r.Context(), s.pool, id, "")
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (s *Service) createPromotion(w http.ResponseWriter, r *http.Request) error {
	return s.savePromo(w, r, 0, "")
}

func (s *Service) putPromotion(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	return s.savePromo(w, r, id, "")
}

func (s *Service) deletePromotion(w http.ResponseWriter, r *http.Request) error {
	return s.removePromo(w, r, "")
}

// savePromo tạo (id=0) hoặc cập nhật CTKM. fixed != "" ép type (flash sale).
func (s *Service) savePromo(w http.ResponseWriter, r *http.Request, id int64, fixed string) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in promoIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	return s.savePromoIn(w, r, p.UserID, id, fixed, &in)
}

func (s *Service) savePromoIn(w http.ResponseWriter, r *http.Request, uid, id int64, fixed string, in *promoIn) error {
	if err := in.validate(fixed); err != nil {
		return err
	}
	ctx := r.Context()
	var out *PromotionOut
	var warns []Warning
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		// tuần tự hóa việc ghi CTKM để kiểm tra trùng thời gian không bị race
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('promotions.write', 0))`); err != nil {
			return err
		}
		if err := checkUnits(ctx, tx, in); err != nil {
			return err
		}
		active := true
		if in.IsActive != nil {
			active = *in.IsActive
		}
		prio := 0
		if in.Priority != nil {
			prio = *in.Priority
		}
		if id == 0 {
			slug, err := uniqueSlug(ctx, tx, in)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx,
				`INSERT INTO promotions (slug, name, type, description, cover_key, channels, starts_at, ends_at, priority, is_active, created_by)
				 VALUES ($1,$2,$3::promotion_type,$4,$5,$6::text[]::order_channel[],$7,$8,$9,$10,$11) RETURNING id`,
				slug, *in.Name, *in.Type, in.Description, in.CoverKey, in.Channels, *in.StartsAt, *in.EndsAt, prio, active, uid).Scan(&id); err != nil {
				return err
			}
			if err := insertItems(ctx, tx, id, in.Items); err != nil {
				return err
			}
		} else {
			if err := s.updatePromo(ctx, tx, id, fixed, in, prio, active); err != nil {
				return err
			}
		}
		if active {
			if err := checkOverlap(ctx, tx, id, in); err != nil {
				return err
			}
		}
		warns = costWarnings(ctx, tx, in)
		var err error
		if out, err = s.getByID(ctx, tx, id, ""); err != nil {
			return err
		}
		return audit(ctx, tx, r, uid, "promotion.save", "promotion", id, map[string]any{"type": out.Type, "name": out.Name, "items": len(out.Items)})
	})
	if err != nil {
		return err
	}
	out.Warnings = warns
	status := http.StatusOK
	if r.Method == http.MethodPost {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, out)
	return nil
}

func checkUnits(ctx context.Context, tx pgx.Tx, in *promoIn) error {
	ids := make([]int64, 0, len(in.Items)*2)
	for _, it := range in.Items {
		ids = append(ids, it.UnitID)
		if it.GiftUnitID != nil {
			ids = append(ids, *it.GiftUnitID)
		}
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(DISTINCT id) FROM product_units WHERE id = ANY($1)`, ids).Scan(&n); err != nil {
		return err
	}
	distinct := map[int64]bool{}
	for _, id := range ids {
		distinct[id] = true
	}
	if n != len(distinct) {
		return bad("items", "unit_id or gift_unit_id not found")
	}
	return nil
}

func uniqueSlug(ctx context.Context, tx pgx.Tx, in *promoIn) (string, error) {
	if in.Slug != nil {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM promotions WHERE slug=$1`, *in.Slug).Scan(&n); err != nil {
			return "", err
		}
		if n > 0 {
			return "", conflict("SLUG_EXISTS", "slug already used")
		}
		return *in.Slug, nil
	}
	base := catalog.Slugify(*in.Name)
	if base == "" {
		base = "khuyen-mai"
	}
	slug := base
	for i := 2; ; i++ {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM promotions WHERE slug=$1`, slug).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return slug, nil
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
}

func insertItems(ctx context.Context, tx pgx.Tx, pid int64, items []promoItemIn) error {
	for _, it := range items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO promotion_items (promotion_id, unit_id, sale_price, qty_limit, per_order_limit, gift_unit_id, gift_qty) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			pid, it.UnitID, it.SalePrice, it.QtyLimit, it.PerOrderLimit, it.GiftUnitID, it.GiftQty); err != nil {
			return err
		}
	}
	return nil
}

func sameInt(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// updatePromo: CTKM chưa có đơn → sửa tự do; đã có đơn → khóa type/giá/đơn vị/quà/starts_at (409 PROMOTION_IN_USE),
// chỉ cho đổi mô tả, ảnh, ends_at (gia hạn/kết thúc sớm), bật/tắt, giới hạn suất (không thấp hơn sold_qty).
func (s *Service) updatePromo(ctx context.Context, tx pgx.Tx, id int64, fixed string, in *promoIn, prio int, active bool) error {
	var typ string
	var starts time.Time
	err := tx.QueryRow(ctx, `SELECT type::text, starts_at FROM promotions WHERE id=$1 AND ($2='' OR type::text=$2) FOR UPDATE`, id, fixed).Scan(&typ, &starts)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("promotion not found")
	}
	if err != nil {
		return err
	}
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_items WHERE promotion_id = $1)`, id).Scan(&used); err != nil {
		return err
	}
	if !used {
		if _, err := tx.Exec(ctx, `DELETE FROM promotion_items WHERE promotion_id=$1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE promotions SET name=$2, type=$3::promotion_type, description=$4, cover_key=$5, channels=$6::text[]::order_channel[], starts_at=$7, ends_at=$8, priority=$9, is_active=$10 WHERE id=$1`,
			id, *in.Name, *in.Type, in.Description, in.CoverKey, in.Channels, *in.StartsAt, *in.EndsAt, prio, active); err != nil {
			return err
		}
		return insertItems(ctx, tx, id, in.Items)
	}
	locked := func(d string) error { return conflict(CodePromotionInUse, "promotion already has orders: "+d) }
	if typ != *in.Type {
		return locked("type cannot change")
	}
	if !in.StartsAt.Equal(starts) {
		return locked("starts_at cannot change")
	}
	rows, err := tx.Query(ctx, `SELECT unit_id, sale_price, gift_unit_id, gift_qty::bigint FROM promotion_items WHERE promotion_id=$1 ORDER BY unit_id`, id)
	if err != nil {
		return err
	}
	type cur struct {
		unit      int64
		price     *int64
		gift, qty *int64
	}
	var curs []cur
	for rows.Next() {
		var c cur
		if err := rows.Scan(&c.unit, &c.price, &c.gift, &c.qty); err != nil {
			rows.Close()
			return err
		}
		curs = append(curs, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ins := append([]promoItemIn(nil), in.Items...)
	sort.Slice(ins, func(i, j int) bool { return ins[i].UnitID < ins[j].UnitID })
	if len(ins) != len(curs) {
		return locked("items (unit/price) cannot change")
	}
	for i, c := range curs {
		n := ins[i]
		if c.unit != n.UnitID || !sameInt(c.price, n.SalePrice) || !sameInt(c.gift, n.GiftUnitID) || !sameInt(c.qty, n.GiftQty) {
			return locked("items (unit/price) cannot change")
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE promotions SET name=$2, description=$3, cover_key=$4, channels=$5::text[]::order_channel[], ends_at=$6, priority=$7, is_active=$8 WHERE id=$1`,
		id, *in.Name, in.Description, in.CoverKey, in.Channels, *in.EndsAt, prio, active); err != nil {
		return err
	}
	for _, n := range ins {
		if _, err := tx.Exec(ctx, `UPDATE promotion_items SET qty_limit=$3, per_order_limit=$4 WHERE promotion_id=$1 AND unit_id=$2`, id, n.UnitID, n.QtyLimit, n.PerOrderLimit); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23514" {
				return locked("qty_limit cannot be lower than sold_qty")
			}
			return err
		}
	}
	return nil
}

// checkOverlap: 409 nếu CTKM đang bật khác có cùng unit + cùng priority + khoảng thời gian giao nhau.
func checkOverlap(ctx context.Context, tx pgx.Tx, id int64, in *promoIn) error {
	units := make([]int64, 0, len(in.Items))
	for _, it := range in.Items {
		units = append(units, it.UnitID)
	}
	var prio int
	if err := tx.QueryRow(ctx, `SELECT priority FROM promotions WHERE id=$1`, id).Scan(&prio); err != nil {
		return err
	}
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT pi.unit_id, p.id, p.name FROM promotions p JOIN promotion_items pi ON pi.promotion_id = p.id
		  WHERE p.id <> $1 AND p.is_active AND p.priority = $2 AND pi.unit_id = ANY($3)
		    AND p.starts_at < $5 AND p.ends_at > $4 ORDER BY pi.unit_id, p.id`, id, prio, units, *in.StartsAt, *in.EndsAt)
	if err != nil {
		return err
	}
	defer rows.Close()
	var us, ps []int64
	for rows.Next() {
		var u, pid int64
		var name string
		if err := rows.Scan(&u, &pid, &name); err != nil {
			return err
		}
		us, ps = append(us, u), append(ps, pid)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(us) > 0 {
		e := conflict(CodePromotionOverlap, "another promotion with the same priority already covers these units in this period")
		e.Meta = map[string]any{"unit_ids": us, "promotion_ids": ps}
		return e
	}
	return nil
}

// costWarnings: cảnh báo không chặn khi giá sale thấp hơn giá vốn của lô FEFO kế tiếp (quy đổi theo đơn vị bán).
func costWarnings(ctx context.Context, tx pgx.Tx, in *promoIn) []Warning {
	var out []Warning
	for _, it := range in.Items {
		if it.SalePrice == nil {
			continue
		}
		var cost int64
		err := tx.QueryRow(ctx,
			`SELECT b.unit_cost * u.factor FROM product_units u
			   JOIN stock_batches b ON b.product_id = u.product_id AND b.qty_on_hand > 0 AND NOT b.is_blocked
			  WHERE u.id = $1 ORDER BY b.expiry_date NULLS LAST, b.id LIMIT 1`, it.UnitID).Scan(&cost)
		if err == nil && *it.SalePrice < cost {
			out = append(out, Warning{Code: "BELOW_COST", UnitID: it.UnitID,
				Message: fmt.Sprintf("sale_price %d is lower than current batch cost %d", *it.SalePrice, cost)})
		}
	}
	return out
}

// removePromo: chưa có đơn → xóa; đã có đơn → kết thúc ngay (ends_at = now).
func (s *Service) removePromo(w http.ResponseWriter, r *http.Request, fixed string) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM promotions WHERE id=$1 AND ($2='' OR type::text=$2) FOR UPDATE`, id, fixed).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("promotion not found")
		}
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_items WHERE promotion_id = $1)`, id).Scan(&used); err != nil {
			return err
		}
		action := "promotion.delete"
		if used {
			action = "promotion.end"
			if _, err := tx.Exec(ctx, `UPDATE promotions SET ends_at = LEAST(ends_at, GREATEST($2::timestamptz, starts_at + interval '1 second')) WHERE id = $1`, id, s.Now().UTC()); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `DELETE FROM promotions WHERE id=$1`, id); err != nil {
			return err
		}
		return audit(ctx, tx, r, p.UserID, action, "promotion", id, map[string]any{"had_orders": used})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
