package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
	giftpromo "github.com/symaishop/symaishop/internal/promo"
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ---- DTO (openapi StoreProduct / StoreAvailabilityItem) ----

// LabelPublic là nhãn hiển thị (S-01).
type LabelPublic struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IconKey     string  `json:"icon_key"`
	ColorKey    string  `json:"color_key"`
}

// FlashInfo mô tả flash sale đang chạy.
type FlashInfo struct {
	EndsAt    time.Time `json:"ends_at"`
	SoldQty   int64     `json:"sold_qty"`
	QtyLimit  int64     `json:"qty_limit"`
	ServerNow time.Time `json:"server_now"`
}

// StoreUnit là đơn vị bán trong StoreProduct.
type StoreUnit struct {
	UnitID         int64  `json:"unit_id"`
	Name           string `json:"name"`
	Price          int64  `json:"price"`
	CompareAtPrice *int64 `json:"compare_at_price"`
	InStock        bool   `json:"in_stock"`
}

// StoreProduct là openapi StoreProduct.
type StoreProduct struct {
	Slug               string        `json:"slug"`
	Name               string        `json:"name"`
	Brand              string        `json:"brand"`
	SizeLabel          *string       `json:"size_label"`
	AgeRanges          []string      `json:"age_ranges"`
	Tags               []string      `json:"tags"`
	Image              string        `json:"image"`
	Images             []string      `json:"images"`
	Description        *string       `json:"description"`
	Units              []StoreUnit   `json:"units"`
	FarExpiryLabel     *string       `json:"far_expiry_label"` // deprecated
	NearestExpiryMonth *string       `json:"nearest_expiry_month"`
	SKU                string        `json:"sku"`
	GTIN               *string       `json:"gtin"`
	UpdatedAt          time.Time     `json:"updated_at"`
	Labels             []LabelPublic `json:"labels"`
	Flash              *FlashInfo    `json:"flash"`
	// GiftPromos: KM "mua X tặng Y" đang chạy mà SP này là điều kiện mua (TASK-P-01); [] nếu không có.
	GiftPromos []giftpromo.PublicPromo `json:"gift_promos"`
}

// AvailUnit là đơn vị trong StoreAvailabilityItem.
type AvailUnit struct {
	UnitID         int64  `json:"unit_id"`
	Price          int64  `json:"price"`
	CompareAtPrice *int64 `json:"compare_at_price"`
	InStock        bool   `json:"in_stock"`
}

// AvailabilityItem là openapi StoreAvailabilityItem.
type AvailabilityItem struct {
	Slug               string        `json:"slug"`
	Units              []AvailUnit   `json:"units"`
	Flash              *FlashInfo    `json:"flash"`
	Labels             []LabelPublic `json:"labels"`
	NearestExpiryMonth *string       `json:"nearest_expiry_month"`
	FarExpiryLabel     *string       `json:"far_expiry_label"` // deprecated
	UpdatedAt          time.Time     `json:"updated_at"`
}

// ---- nạp dữ liệu theo lô (không N+1) ----

type prodRow struct {
	id        int64
	sku, name string
	slug      string
	brand     *string
	size      *string
	age, tags []string
	images    []byte
	desc      *string
	updatedAt time.Time
}

type unitRow struct {
	id, productID, factor, price int64
	name                         string
	webPrice, compareAt          *int64
}

type promo struct {
	itemID, unitID, promoID int64
	typ                     string
	price                   int64
	limit                   *int64
	sold                    int64
	perOrder                *int64
	priority                int64
	endsAt                  time.Time
}

type bundle struct {
	p        prodRow
	units    []unitRow
	sellable int64
	nearest  *time.Time
	promos   map[int64][]promo
	labels   []LabelPublic
	gtin     *string
	gifts    []giftpromo.PublicPromo
}

func (u unitRow) base() int64 {
	if u.webPrice != nil {
		return *u.webPrice
	}
	return u.price
}

func (p promo) eligible(qty int64) bool {
	if p.limit != nil && p.sold+qty > *p.limit {
		return false
	}
	return p.perOrder == nil || qty <= *p.perOrder
}

func better(cur *promo, p *promo) bool {
	return cur == nil || p.priority > cur.priority || (p.priority == cur.priority && p.price < cur.price)
}

// pickPrice áp BR-10: flash còn quota > KM ITEM_PRICE/BUNDLE (priority cao nhất) > web_price > price.
func pickPrice(u unitRow, ps []promo, qty int64) (int64, *promo) {
	var flash, other *promo
	for i := range ps {
		p := &ps[i]
		if p.typ == "FLASH_SALE" {
			if p.eligible(qty) && better(flash, p) {
				flash = p
			}
		} else if better(other, p) {
			other = p
		}
	}
	switch {
	case flash != nil:
		return flash.price, flash
	case other != nil:
		return other.price, other
	}
	return u.base(), nil
}

func (u unitRow) compare(price int64, p *promo) *int64 {
	if p != nil && price < u.base() {
		b := u.base()
		return &b
	}
	return u.compareAt
}

const stockSQL = `
SELECT i.id,
       COALESCE((SELECT sum(b.qty_on_hand) FROM stock_batches b
                  WHERE b.product_id = i.id AND NOT b.is_blocked
                    AND (b.expiry_date IS NULL OR b.expiry_date >= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date)), 0)
     - COALESCE((SELECT sum(s.qty_reserved) FROM product_stock s WHERE s.product_id = i.id), 0),
       (SELECT min(b.expiry_date) FROM stock_batches b
         WHERE b.product_id = i.id AND NOT b.is_blocked AND b.qty_on_hand > 0
           AND b.expiry_date >= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date)
  FROM unnest($1::bigint[]) AS i(id)`

// loadBundles nạp SP + đơn vị + tồn + KM + nhãn cho ids bằng số truy vấn cố định. Kết quả theo map id.
func (s *Service) loadBundles(ctx context.Context, q querier, ids []int64) (map[int64]*bundle, error) {
	out := map[int64]*bundle{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx,
		`SELECT p.id, p.sku, p.name, p.slug, br.name, p.size_label, p.age_ranges::text[], p.tags, p.images, p.description, p.updated_at
		   FROM products p LEFT JOIN brands br ON br.id = p.brand_id
		  WHERE p.id = ANY($1) AND p.is_active AND p.is_web_visible AND NOT p.is_gift_only`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var p prodRow
		if err := rows.Scan(&p.id, &p.sku, &p.name, &p.slug, &p.brand, &p.size, &p.age, &p.tags, &p.images, &p.desc, &p.updatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		out[p.id] = &bundle{p: p, promos: map[int64][]promo{}}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	live := make([]int64, 0, len(out))
	for id := range out {
		live = append(live, id)
	}
	if len(live) == 0 {
		return out, nil
	}

	var unitIDs []int64
	rows, err = q.Query(ctx,
		`SELECT id, product_id, name, factor, price, web_price, compare_at_price FROM product_units
		  WHERE product_id = ANY($1) AND is_web_visible AND is_sellable ORDER BY product_id, sort_order, factor, id`, live)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var u unitRow
		var f int32
		if err := rows.Scan(&u.id, &u.productID, &u.name, &f, &u.price, &u.webPrice, &u.compareAt); err != nil {
			rows.Close()
			return nil, err
		}
		u.factor = int64(f)
		out[u.productID].units = append(out[u.productID].units, u)
		unitIDs = append(unitIDs, u.id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = q.Query(ctx, stockSQL, live)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var sellable int64
		var nearest *time.Time
		if err := rows.Scan(&id, &sellable, &nearest); err != nil {
			rows.Close()
			return nil, err
		}
		out[id].sellable, out[id].nearest = sellable, nearest
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	ps, err := loadPromos(ctx, q, unitIDs, false)
	if err != nil {
		return nil, err
	}
	for _, b := range out {
		for _, u := range b.units {
			b.promos[u.id] = ps[u.id]
		}
	}

	gp, err := giftpromo.ForUnits(ctx, q, unitIDs, func(k string) string { return s.cfg.PublicBaseURL + "/" + k })
	if err != nil {
		return nil, err
	}
	for _, b := range out {
		seen := map[int64]bool{}
		for _, u := range b.units {
			for _, pp := range gp[u.id] {
				if !seen[pp.PromotionID] {
					seen[pp.PromotionID] = true
					b.gifts = append(b.gifts, pp)
				}
			}
		}
	}

	rows, err = q.Query(ctx,
		`SELECT DISTINCT ON (u.product_id) u.product_id, bc.code
		   FROM barcodes bc JOIN product_units u ON u.id = bc.unit_id
		  WHERE u.product_id = ANY($1) AND u.is_base ORDER BY u.product_id, bc.code`, live)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			rows.Close()
			return nil, err
		}
		c := code
		out[id].gtin = &c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// nhãn (S-01): bảng chưa có -> mảng rỗng
	var has bool
	if err := q.QueryRow(ctx, `SELECT to_regclass('product_labels') IS NOT NULL AND to_regclass('product_label_links') IS NOT NULL`).Scan(&has); err != nil {
		return nil, err
	}
	if has {
		rows, err = q.Query(ctx,
			`SELECT l.product_id, pl.code, pl.name, pl.description, pl.icon_key, pl.color_key
			   FROM product_label_links l JOIN product_labels pl ON pl.id = l.label_id
			  WHERE l.product_id = ANY($1) AND pl.is_active ORDER BY l.product_id, pl.sort_order, pl.id`, live)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			var l LabelPublic
			if err := rows.Scan(&id, &l.Code, &l.Name, &l.Description, &l.IconKey, &l.ColorKey); err != nil {
				rows.Close()
				return nil, err
			}
			out[id].labels = append(out[id].labels, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// loadPromos trả KM WEB đang chạy theo unit; lock=true khóa promotion_items (FOR UPDATE, theo id tăng dần).
func loadPromos(ctx context.Context, q querier, unitIDs []int64, lock bool) (map[int64][]promo, error) {
	out := map[int64][]promo{}
	if len(unitIDs) == 0 {
		return out, nil
	}
	sql := `SELECT pi.id, pi.unit_id, pr.id, pr.type::text, pi.sale_price, pi.qty_limit, pi.sold_qty, pi.per_order_limit, pr.priority, pr.ends_at
	          FROM promotion_items pi JOIN promotions pr ON pr.id = pi.promotion_id
	         WHERE pi.unit_id = ANY($1) AND pr.is_active AND 'WEB' = ANY(pr.channels)
	           AND pr.starts_at <= now() AND pr.ends_at > now()
	           AND pr.type IN ('FLASH_SALE','ITEM_PRICE','BUNDLE') AND pi.sale_price IS NOT NULL
	         ORDER BY pi.id`
	if lock {
		sql += " FOR UPDATE OF pi"
	}
	rows, err := q.Query(ctx, sql, unitIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p promo
		var lim, per *int32
		var sold, prio int32
		if err := rows.Scan(&p.itemID, &p.unitID, &p.promoID, &p.typ, &p.price, &lim, &sold, &per, &prio, &p.endsAt); err != nil {
			return nil, err
		}
		p.sold, p.priority = int64(sold), int64(prio)
		if lim != nil {
			v := int64(*lim)
			p.limit = &v
		}
		if per != nil {
			v := int64(*per)
			p.perOrder = &v
		}
		out[p.unitID] = append(out[p.unitID], p)
	}
	return out, rows.Err()
}

func (b *bundle) flash(now time.Time) *FlashInfo {
	var best *promo
	for _, u := range b.units {
		ps := b.promos[u.id]
		for i := range ps {
			if ps[i].typ == "FLASH_SALE" && ps[i].eligible(1) && better(best, &ps[i]) {
				best = &ps[i]
			}
		}
	}
	if best == nil {
		return nil
	}
	f := &FlashInfo{EndsAt: best.endsAt.UTC(), SoldQty: best.sold, ServerNow: now.UTC()}
	if best.limit != nil {
		f.QtyLimit = *best.limit
	}
	return f
}

func (b *bundle) expiry() (month, far *string) {
	if b.nearest == nil {
		return nil, nil
	}
	m := b.nearest.Format("2006-01")
	month = &m
	if b.nearest.After(time.Now().AddDate(0, 12, -1)) {
		l := fmt.Sprintf("Date xa T%02d/%d", int(b.nearest.Month()), b.nearest.Year())
		far = &l
	}
	return month, far
}

func (b *bundle) labelsOut() []LabelPublic {
	if b.labels == nil {
		return []LabelPublic{}
	}
	return b.labels
}

func (s *Service) toProduct(b *bundle, now time.Time) StoreProduct {
	images := s.decodeImages(b.p.images)
	p := StoreProduct{
		Slug: b.p.slug, Name: b.p.name, SizeLabel: b.p.size, AgeRanges: nz(b.p.age), Tags: nz(b.p.tags),
		Images: images, Description: b.p.desc, SKU: b.p.sku, GTIN: b.gtin, UpdatedAt: b.p.updatedAt.UTC(),
		Labels: b.labelsOut(), Flash: b.flash(now), Units: []StoreUnit{}, GiftPromos: b.gifts,
	}
	if p.GiftPromos == nil {
		p.GiftPromos = []giftpromo.PublicPromo{}
	}
	if b.p.brand != nil {
		p.Brand = *b.p.brand
	}
	if len(images) > 0 {
		p.Image = images[0]
	}
	p.NearestExpiryMonth, p.FarExpiryLabel = b.expiry()
	for _, u := range b.units {
		price, pr := pickPrice(u, b.promos[u.id], 1)
		p.Units = append(p.Units, StoreUnit{UnitID: u.id, Name: u.name, Price: price, CompareAtPrice: u.compare(price, pr), InStock: b.sellable >= u.factor})
	}
	return p
}

func (s *Service) toAvailability(b *bundle, now time.Time) AvailabilityItem {
	it := AvailabilityItem{Slug: b.p.slug, Units: []AvailUnit{}, Flash: b.flash(now), Labels: b.labelsOut(), UpdatedAt: b.p.updatedAt.UTC()}
	it.NearestExpiryMonth, it.FarExpiryLabel = b.expiry()
	for _, u := range b.units {
		price, pr := pickPrice(u, b.promos[u.id], 1)
		it.Units = append(it.Units, AvailUnit{UnitID: u.id, Price: price, CompareAtPrice: u.compare(price, pr), InStock: b.sellable >= u.factor})
	}
	return it
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *Service) decodeImages(raw []byte) []string {
	var imgs []struct {
		Key string `json:"key"`
	}
	out := []string{}
	if len(raw) == 0 || json.Unmarshal(raw, &imgs) != nil {
		return out
	}
	for _, i := range imgs {
		out = append(out, s.cfg.PublicBaseURL+"/"+i.Key)
	}
	return out
}

// ---- handlers ----

func (s *Service) handleProduct(w http.ResponseWriter, r *http.Request) error {
	var id int64
	err := s.pool.QueryRow(r.Context(), `SELECT id FROM products WHERE slug = $1 AND is_active AND is_web_visible AND NOT is_gift_only`, chi.URLParam(r, "slug")).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("product not found")
		}
		return err
	}
	bs, err := s.loadBundles(r.Context(), s.pool, []int64{id})
	if err != nil {
		return err
	}
	b := bs[id]
	if b == nil || len(b.units) == 0 {
		return httpx.NotFound("product not found")
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, s.toProduct(b, s.now()))
	return nil
}

const maxAvailSlugs = 50

func (s *Service) handleAvailability(w http.ResponseWriter, r *http.Request) error {
	var slugs []string
	seen := map[string]bool{}
	for _, sl := range strings.Split(r.URL.Query().Get("slugs"), ",") {
		if sl = strings.TrimSpace(sl); sl != "" && !seen[sl] {
			seen[sl] = true
			slugs = append(slugs, sl)
		}
	}
	if len(slugs) == 0 {
		return fieldErr("slugs", "required, comma separated")
	}
	if len(slugs) > maxAvailSlugs {
		return fieldErr("slugs", fmt.Sprintf("at most %d slugs", maxAvailSlugs))
	}
	rows, err := s.pool.Query(r.Context(), `SELECT id, slug FROM products WHERE slug = ANY($1) AND is_active AND is_web_visible AND NOT is_gift_only`, slugs)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		var sl string
		if err := rows.Scan(&id, &sl); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	bs, err := s.loadBundles(r.Context(), s.pool, ids)
	if err != nil {
		return err
	}
	now := s.now()
	items := make([]AvailabilityItem, 0, len(ids))
	for _, sl := range slugs { // giữ thứ tự yêu cầu
		for _, b := range bs {
			if b.p.slug == sl && len(b.units) > 0 {
				items = append(items, s.toAvailability(b, now))
				break
			}
		}
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "server_now": now.UTC()})
	return nil
}

type catalogFilter struct {
	q             string
	brands, cats  []string
	age           string
	sizes         []string
	pmin, pmax    *int64
	sort          string
	offset, limit int
}

const minPriceExpr = `(SELECT min(COALESCE(u.web_price, u.price)) FROM product_units u WHERE u.product_id = p.id AND u.is_web_visible AND u.is_sellable)`

func splitCSV(s string, lower bool) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			if lower {
				v = strings.ToLower(v)
			}
			out = append(out, v)
		}
	}
	return out
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// where dựng điều kiện; bỏ lọc brand/size khi tính facet tương ứng.
func (f *catalogFilter) where(skipBrand, skipSize bool) (string, []any) {
	var args []any
	arg := func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }
	conds := []string{
		"p.is_active", "p.is_web_visible", "NOT p.is_gift_only",
		"EXISTS (SELECT 1 FROM product_units u WHERE u.product_id = p.id AND u.is_web_visible AND u.is_sellable)",
	}
	for _, t := range strings.Fields(f.q) {
		conds = append(conds, "p.search_text LIKE '%' || f_unaccent("+arg(escapeLike(t))+") || '%' ESCAPE '\\'")
	}
	if !skipBrand && len(f.brands) > 0 {
		conds = append(conds, "p.brand_id IN (SELECT id FROM brands WHERE slug = ANY("+arg(f.brands)+"))")
	}
	if len(f.cats) > 0 {
		a := arg(f.cats)
		conds = append(conds, "p.category_id IN (SELECT id FROM categories WHERE slug = ANY("+a+") OR parent_id IN (SELECT id FROM categories WHERE slug = ANY("+a+")))")
	}
	if f.age != "" {
		conds = append(conds, "("+arg(f.age)+"::age_range = ANY(p.age_ranges) OR 'ALL' = ANY(p.age_ranges))")
	}
	if !skipSize && len(f.sizes) > 0 {
		conds = append(conds, "lower(p.size_label) = ANY("+arg(f.sizes)+")")
	}
	if f.pmin != nil {
		conds = append(conds, minPriceExpr+" >= "+arg(*f.pmin))
	}
	if f.pmax != nil {
		conds = append(conds, minPriceExpr+" <= "+arg(*f.pmax))
	}
	return strings.Join(conds, " AND "), args
}

func parseFilter(r *http.Request) (*catalogFilter, error) {
	q := r.URL.Query()
	f := &catalogFilter{q: strings.TrimSpace(q.Get("q")), brands: splitCSV(q.Get("brand"), false), cats: splitCSV(q.Get("category"), false),
		age: q.Get("age"), sizes: splitCSV(q.Get("size"), true), sort: q.Get("sort"), limit: 50}
	if len(f.q) > 100 {
		return nil, fieldErr("q", "too long")
	}
	switch f.age {
	case "", "0_6M", "6_12M", "1_3Y", "3Y_PLUS":
	default:
		return nil, fieldErr("age", "must be one of 0_6M, 6_12M, 1_3Y, 3Y_PLUS")
	}
	switch f.sort {
	case "":
		f.sort = "popular"
	case "popular", "price_asc", "price_desc", "newest":
	default:
		return nil, fieldErr("sort", "must be one of popular, price_asc, price_desc, newest")
	}
	for name, dst := range map[string]**int64{"price_min": &f.pmin, "price_max": &f.pmax} {
		if v := q.Get(name); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				return nil, fieldErr(name, "must be a non-negative integer")
			}
			*dst = &n
		}
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return nil, fieldErr("limit", "must be 1..200")
		}
		f.limit = n
	}
	if c := q.Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		n, err2 := strconv.Atoi(string(raw))
		if err != nil || err2 != nil || n < 0 {
			return nil, fieldErr("cursor", "invalid")
		}
		f.offset = n
	}
	return f, nil
}

func (s *Service) handleCatalog(w http.ResponseWriter, r *http.Request) error {
	f, err := parseFilter(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	cond, args := f.where(false, false)
	order := map[string]string{
		"popular":    "COALESCE(ps.qty_30d, 0) DESC, p.id DESC",
		"price_asc":  minPriceExpr + " ASC, p.id DESC",
		"price_desc": minPriceExpr + " DESC, p.id DESC",
		"newest":     "p.created_at DESC, p.id DESC",
	}[f.sort]
	args = append(args, f.limit+1, f.offset)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(
		`SELECT p.id FROM products p LEFT JOIN product_stats ps ON ps.product_id = p.id WHERE %s ORDER BY %s LIMIT $%d OFFSET $%d`,
		cond, order, len(args)-1, len(args)), args...)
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
	var next *string
	if len(ids) > f.limit {
		ids = ids[:f.limit]
		c := base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(f.offset + f.limit)))
		next = &c
	}
	bs, err := s.loadBundles(ctx, s.pool, ids)
	if err != nil {
		return err
	}
	now := s.now()
	items := make([]StoreProduct, 0, len(ids))
	for _, id := range ids {
		if b := bs[id]; b != nil && len(b.units) > 0 {
			items = append(items, s.toProduct(b, now))
		}
	}

	type brandFacet struct {
		Slug  string `json:"slug"`
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	brands := []brandFacet{}
	bc, bargs := f.where(true, false)
	rows, err = s.pool.Query(ctx, `SELECT b.slug, b.name, count(*) FROM products p JOIN brands b ON b.id = p.brand_id WHERE `+bc+
		` GROUP BY b.id ORDER BY count(*) DESC, b.name`, bargs...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var x brandFacet
		var n int64
		if err := rows.Scan(&x.Slug, &x.Name, &n); err != nil {
			rows.Close()
			return err
		}
		x.Count = int(n)
		brands = append(brands, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sizes := []string{}
	sc, sargs := f.where(false, true)
	rows, err = s.pool.Query(ctx, `SELECT DISTINCT p.size_label FROM products p WHERE p.size_label IS NOT NULL AND `+sc+` ORDER BY p.size_label`, sargs...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sz string
		if err := rows.Scan(&sz); err != nil {
			rows.Close()
			return err
		}
		sizes = append(sizes, sz)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items, "facets": map[string]any{"brands": brands, "sizes": sizes}, "next_cursor": next,
	})
	return nil
}
