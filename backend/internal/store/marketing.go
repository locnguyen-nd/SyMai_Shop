package store

// B-12 (phần công khai): nội dung marketing cho storefront — /store/home, /store/promotions, /store/posts, /store/pages.
// Chỉ đọc; cache CDN 60s (CacheShort). Markdown render bằng renderer tối giản, escape toàn bộ HTML thô (an toàn XSS).

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

func (s *Service) mediaURL(key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u := s.cfg.PublicBaseURL + "/" + *key
	return &u
}

// ---------------------------------------------------------------- banners

// Banner là openapi Banner (công khai).
type Banner struct {
	ID        int64      `json:"id"`
	Title     string     `json:"title"`
	Subtitle  *string    `json:"subtitle"`
	ImageURL  string     `json:"image_url"`
	LinkURL   *string    `json:"link_url"`
	Placement string     `json:"placement"`
	StartsAt  *time.Time `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
}

func (s *Service) liveBanners(ctx context.Context, placements []string, now time.Time) ([]Banner, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, title, subtitle, image_key, link_url, placement::text, starts_at, ends_at
	    FROM banners WHERE is_active AND placement::text = ANY($1)
	     AND (starts_at IS NULL OR starts_at <= $2) AND (ends_at IS NULL OR ends_at > $2)
	   ORDER BY sort_order, id LIMIT 20`, placements, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Banner{}
	for rows.Next() {
		var b Banner
		var key string
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &key, &b.LinkURL, &b.Placement, &b.StartsAt, &b.EndsAt); err != nil {
			return nil, err
		}
		b.ImageURL = s.cfg.PublicBaseURL + "/" + key
		out = append(out, b)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- promotions

// PromoGift là quà tặng kèm.
type PromoGift struct {
	UnitID int64  `json:"unit_id"`
	Name   string `json:"name"`
	Qty    int64  `json:"qty"`
}

// PromoItem là dòng sản phẩm áp dụng của chương trình.
type PromoItem struct {
	UnitID      int64      `json:"unit_id"`
	ProductSlug string     `json:"product_slug"`
	ProductName string     `json:"product_name"`
	UnitName    string     `json:"unit_name"`
	Price       int64      `json:"price"`
	SalePrice   *int64     `json:"sale_price"`
	QtyLimit    *int64     `json:"qty_limit"`
	SoldQty     int64      `json:"sold_qty"`
	Gift        *PromoGift `json:"gift"`
}

// Promotion là openapi Promotion (công khai).
type Promotion struct {
	ID          int64       `json:"id"`
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Type        string      `json:"type"`
	Description *string     `json:"description"`
	CoverURL    *string     `json:"cover_url"`
	StartsAt    time.Time   `json:"starts_at"`
	EndsAt      time.Time   `json:"ends_at"`
	ServerNow   time.Time   `json:"server_now"`
	Items       []PromoItem `json:"items"`
}

// VoucherPublic là openapi VoucherPublic.
type VoucherPublic struct {
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	Value       int64     `json:"value"`
	MaxDiscount *int64    `json:"max_discount"`
	MinOrder    int64     `json:"min_order"`
	Remaining   *int64    `json:"remaining"`
	EndsAt      time.Time `json:"ends_at"`
}

// livePromotions trả chương trình đang chạy trên kênh WEB (lọc thêm theo slug/type nếu có), kèm dòng sản phẩm.
func (s *Service) livePromotions(ctx context.Context, now time.Time, typ, slug string, withItems bool) ([]Promotion, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, slug, name, type::text, description, cover_key, starts_at, ends_at
	    FROM promotions
	   WHERE is_active AND starts_at <= $1 AND ends_at > $1 AND 'WEB' = ANY(channels::text[])
	     AND ($2 = '' OR type::text = $2) AND ($3 = '' OR slug = $3)
	   ORDER BY priority DESC, ends_at, id LIMIT 50`, now, typ, slug)
	if err != nil {
		return nil, err
	}
	var out []Promotion
	idx := map[int64]int{}
	var ids []int64
	for rows.Next() {
		var p Promotion
		var cover *string
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Type, &p.Description, &cover, &p.StartsAt, &p.EndsAt); err != nil {
			rows.Close()
			return nil, err
		}
		p.CoverURL = s.mediaURL(cover)
		p.StartsAt, p.EndsAt, p.ServerNow = p.StartsAt.UTC(), p.EndsAt.UTC(), now.UTC()
		p.Items = []PromoItem{}
		idx[p.ID] = len(out)
		ids = append(ids, p.ID)
		out = append(out, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !withItems || len(ids) == 0 {
		return out, nil
	}
	irows, err := s.pool.Query(ctx, `SELECT pi.promotion_id, pi.unit_id, p.slug, p.name, u.name, COALESCE(u.web_price, u.price),
	        pi.sale_price, pi.qty_limit, pi.sold_qty, gu.id, gp.name, pi.gift_qty
	   FROM promotion_items pi
	   JOIN product_units u ON u.id = pi.unit_id
	   JOIN products p ON p.id = u.product_id AND p.is_active AND p.is_web_visible
	   LEFT JOIN product_units gu ON gu.id = pi.gift_unit_id
	   LEFT JOIN products gp ON gp.id = gu.product_id
	  WHERE pi.promotion_id = ANY($1) ORDER BY pi.id`, ids)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var pid int64
		var it PromoItem
		var giftUnit *int64
		var giftName *string
		var ql, sq, gq *int32
		if err := irows.Scan(&pid, &it.UnitID, &it.ProductSlug, &it.ProductName, &it.UnitName, &it.Price, &it.SalePrice, &ql, &sq, &giftUnit, &giftName, &gq); err != nil {
			return nil, err
		}
		if ql != nil {
			v := int64(*ql)
			it.QtyLimit = &v
		}
		if sq != nil {
			it.SoldQty = int64(*sq)
		}
		if giftUnit != nil && giftName != nil && gq != nil {
			it.Gift = &PromoGift{UnitID: *giftUnit, Name: *giftName, Qty: int64(*gq)}
		}
		if i, ok := idx[pid]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, irows.Err()
}

func (s *Service) publicVouchers(ctx context.Context, now time.Time) ([]VoucherPublic, error) {
	rows, err := s.pool.Query(ctx, `SELECT code::text, name, kind::text, value, max_discount, min_order,
	        CASE WHEN usage_limit IS NULL THEN NULL ELSE GREATEST(usage_limit - used_count, 0)::bigint END, ends_at
	   FROM vouchers
	  WHERE is_active AND is_public AND kind <> 'FREESHIP' AND starts_at <= $1 AND ends_at > $1
	    AND 'WEB' = ANY(channels::text[]) AND (usage_limit IS NULL OR used_count < usage_limit)
	  ORDER BY ends_at, id LIMIT 50`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VoucherPublic{}
	for rows.Next() {
		var v VoucherPublic
		if err := rows.Scan(&v.Code, &v.Name, &v.Kind, &v.Value, &v.MaxDiscount, &v.MinOrder, &v.Remaining, &v.EndsAt); err != nil {
			return nil, err
		}
		v.EndsAt = v.EndsAt.UTC()
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) handlePromotions(w http.ResponseWriter, r *http.Request) error {
	typ := r.URL.Query().Get("type")
	switch typ {
	case "", "ITEM_PRICE", "FLASH_SALE", "GIFT", "BUNDLE":
	default:
		return fieldErr("type", "must be ITEM_PRICE, FLASH_SALE, GIFT or BUNDLE")
	}
	now := s.now()
	ps, err := s.livePromotions(r.Context(), now, typ, "", true)
	if err != nil {
		return err
	}
	if ps == nil {
		ps = []Promotion{}
	}
	vs, err := s.publicVouchers(r.Context(), now)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"promotions": ps, "vouchers": vs, "server_now": now.UTC()})
	return nil
}

func (s *Service) handlePromotion(w http.ResponseWriter, r *http.Request) error {
	slug := chi.URLParam(r, "slug")
	ps, err := s.livePromotions(r.Context(), s.now(), "", slug, true)
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		return httpx.NotFound("promotion not found")
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, ps[0])
	return nil
}

// ---------------------------------------------------------------- posts

// PostSummary là openapi PostSummary.
type PostSummary struct {
	Slug           string       `json:"slug"`
	Title          string       `json:"title"`
	Excerpt        *string      `json:"excerpt"`
	CoverURL       *string      `json:"cover_url"`
	Category       *PostCatInfo `json:"category"`
	ReadingMinutes int          `json:"reading_minutes"`
	PublishedAt    time.Time    `json:"published_at"`
}

// PostCatInfo là danh mục bài viết.
type PostCatInfo struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

const postCols = `p.slug, p.title, p.excerpt, p.cover_key, c.slug, c.name, COALESCE(p.reading_minutes, 0), p.published_at`

const postLive = `p.status = 'PUBLISHED' AND p.published_at <= $1`

func (s *Service) scanPost(row pgx.Row, extra ...any) (PostSummary, error) {
	var ps PostSummary
	var cover, cslug, cname *string
	var mins int16
	dest := append([]any{&ps.Slug, &ps.Title, &ps.Excerpt, &cover, &cslug, &cname, &mins, &ps.PublishedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return ps, err
	}
	ps.CoverURL = s.mediaURL(cover)
	ps.ReadingMinutes = int(mins)
	ps.PublishedAt = ps.PublishedAt.UTC()
	if cslug != nil && cname != nil {
		ps.Category = &PostCatInfo{Slug: *cslug, Name: *cname}
	}
	return ps, nil
}

func (s *Service) latestPosts(ctx context.Context, now time.Time, n int) ([]PostSummary, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+postCols+` FROM posts p LEFT JOIN post_categories c ON c.id = p.category_id
	   WHERE `+postLive+` ORDER BY p.published_at DESC, p.id DESC LIMIT $2`, now, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PostSummary{}
	for rows.Next() {
		ps, err := s.scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ps)
	}
	return out, rows.Err()
}

func (s *Service) handlePosts(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	limit := 12
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 50 {
			return fieldErr("limit", "must be 1..50")
		}
		limit = n
	}
	now := s.now()
	args := []any{now}
	conds := []string{postLive}
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), -1))
	}
	if v := q.Get("category"); v != "" {
		add("c.slug = ?", v)
	}
	if v := q.Get("age"); v != "" {
		add("(?::age_range = ANY(p.age_ranges) OR 'ALL' = ANY(p.age_ranges))", v)
	}
	for _, t := range strings.Fields(q.Get("q")) {
		add("p.search_text LIKE '%' || f_unaccent(?) || '%' ESCAPE '\\'", escapeLike(t))
	}
	if cur := q.Get("cursor"); cur != "" {
		parts := strings.SplitN(cur, "_", 2)
		us, err1 := strconv.ParseInt(parts[0], 10, 64)
		var id int64
		var err2 error
		if len(parts) == 2 {
			id, err2 = strconv.ParseInt(parts[1], 10, 64)
		} else {
			err2 = errors.New("bad cursor")
		}
		if err1 != nil || err2 != nil {
			return fieldErr("cursor", "invalid cursor")
		}
		args = append(args, time.UnixMicro(us).UTC(), id)
		conds = append(conds, fmt.Sprintf("(p.published_at, p.id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	args = append(args, limit+1)
	rows, err := s.pool.Query(r.Context(), `SELECT `+postCols+`, p.id FROM posts p LEFT JOIN post_categories c ON c.id = p.category_id
	   WHERE `+strings.Join(conds, " AND ")+` ORDER BY p.published_at DESC, p.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []PostSummary{}
	var ids []int64
	for rows.Next() {
		var id int64
		ps, err := s.scanPost(rows, &id)
		if err != nil {
			return err
		}
		items = append(items, ps)
		ids = append(ids, id)
		if len(items) == limit+1 {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		c := fmt.Sprintf("%d_%d", last.PublishedAt.UnixMicro(), ids[limit-1])
		next = &c
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	return nil
}

// TOCItem là mục lục bài viết.
type TOCItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func (s *Service) handlePost(w http.ResponseWriter, r *http.Request) error {
	now := s.now()
	var id int64
	var body string
	var seoTitle, seoDesc *string
	ps, err := s.scanPost(s.pool.QueryRow(r.Context(), `SELECT `+postCols+`, p.id, p.body_md, p.seo_title, p.seo_description
	   FROM posts p LEFT JOIN post_categories c ON c.id = p.category_id WHERE p.slug = $2 AND `+postLive, now, chi.URLParam(r, "slug")),
		&id, &body, &seoTitle, &seoDesc)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("post not found")
	}
	if err != nil {
		return err
	}
	htmlOut, toc := renderMarkdown(body)
	prows, err := s.pool.Query(r.Context(), `SELECT pp.product_id FROM post_products pp JOIN products p ON p.id = pp.product_id
	    WHERE pp.post_id = $1 AND p.is_active AND p.is_web_visible ORDER BY pp.sort_order, pp.product_id`, id)
	if err != nil {
		return err
	}
	var pids []int64
	for prows.Next() {
		var pid int64
		if err := prows.Scan(&pid); err != nil {
			prows.Close()
			return err
		}
		pids = append(pids, pid)
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return err
	}
	products, err := s.productsByIDs(r.Context(), pids, now)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"slug": ps.Slug, "title": ps.Title, "excerpt": ps.Excerpt, "cover_url": ps.CoverURL, "category": ps.Category,
		"reading_minutes": ps.ReadingMinutes, "published_at": ps.PublishedAt,
		"html": htmlOut, "toc": toc, "products": products, "seo_title": seoTitle, "seo_description": seoDesc,
	})
	return nil
}

// productsByIDs trả StoreProduct theo đúng thứ tự ids (bỏ SP không có đơn vị bán web).
func (s *Service) productsByIDs(ctx context.Context, ids []int64, now time.Time) ([]StoreProduct, error) {
	out := []StoreProduct{}
	if len(ids) == 0 {
		return out, nil
	}
	bs, err := s.loadBundles(ctx, s.pool, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if b := bs[id]; b != nil && len(b.units) > 0 {
			out = append(out, s.toProduct(b, now))
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- pages

func (s *Service) handlePage(w http.ResponseWriter, r *http.Request) error {
	var title, body string
	var updated time.Time
	slug := chi.URLParam(r, "slug")
	err := s.pool.QueryRow(r.Context(), `SELECT title, body_md, updated_at FROM pages WHERE slug=$1`, slug).Scan(&title, &body, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("page not found")
	}
	if err != nil {
		return err
	}
	h, _ := renderMarkdown(body)
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slug": slug, "title": title, "html": h, "updated_at": updated.UTC()})
	return nil
}

// ---------------------------------------------------------------- home

func (s *Service) handleHome(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	now := s.now()
	hero, err := s.liveBanners(ctx, []string{"HOME_HERO"}, now)
	if err != nil {
		return err
	}
	strip, err := s.liveBanners(ctx, []string{"HOME_STRIP"}, now)
	if err != nil {
		return err
	}
	cat, err := s.liveBanners(ctx, []string{"CATEGORY"}, now)
	if err != nil {
		return err
	}
	var flash *Promotion
	if fs, err := s.livePromotions(ctx, now, "FLASH_SALE", "", true); err != nil {
		return err
	} else if len(fs) > 0 {
		flash = &fs[0]
	}
	comboIDs, err := s.idList(ctx, `SELECT p.id FROM promotions pr
	    JOIN promotion_items pi ON pi.promotion_id = pr.id JOIN product_units u ON u.id = pi.unit_id JOIN products p ON p.id = u.product_id
	   WHERE pr.is_active AND pr.type = 'BUNDLE' AND pr.starts_at <= $1 AND pr.ends_at > $1 AND 'WEB' = ANY(pr.channels::text[])
	     AND p.is_active AND p.is_web_visible
	   GROUP BY p.id ORDER BY max(pr.priority) DESC, p.id LIMIT 8`, now)
	if err != nil {
		return err
	}
	bestIDs, err := s.idList(ctx, `SELECT p.id FROM products p JOIN product_stats st ON st.product_id = p.id
	   WHERE p.is_active AND p.is_web_visible AND st.qty_30d > 0 AND $1::timestamptz IS NOT NULL
	     AND EXISTS (SELECT 1 FROM product_units u WHERE u.product_id = p.id AND u.is_web_visible AND u.is_sellable)
	   ORDER BY st.qty_30d DESC, p.id LIMIT 8`, now)
	if err != nil {
		return err
	}
	combos, err := s.productsByIDs(ctx, comboIDs, now)
	if err != nil {
		return err
	}
	best, err := s.productsByIDs(ctx, bestIDs, now)
	if err != nil {
		return err
	}
	posts, err := s.latestPosts(ctx, now, 6)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", CacheShort)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"hero_banners": hero, "strip_banners": strip, "category_banners": cat, "flash_sale": flash, "combos": combos,
		"best_sellers": best, "latest_posts": posts, "server_now": now.UTC(),
	})
	return nil
}

func (s *Service) idList(ctx context.Context, sql string, args ...any) ([]int64, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ---------------------------------------------------------------- markdown (tối giản, an toàn)

var (
	reBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reItalic = regexp.MustCompile(`\*([^*]+)\*`)
	reLink   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+|/[^)\s]*)\)`)
	reOL     = regexp.MustCompile(`^\d+\.\s+(.*)$`)
	reSlug   = regexp.MustCompile(`[^a-z0-9]+`)
)

func inline(s string) string {
	s = html.EscapeString(s)
	s = reBold.ReplaceAllString(s, "<strong>$1</strong>")
	s = reItalic.ReplaceAllString(s, "<em>$1</em>")
	return reLink.ReplaceAllString(s, `<a href="$2" rel="noopener nofollow">$1</a>`)
}

func headingID(text string, used map[string]int) string {
	id := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(removeAccents(text)), "-"), "-")
	if id == "" {
		id = "muc"
	}
	used[id]++
	if used[id] > 1 {
		id = fmt.Sprintf("%s-%d", id, used[id])
	}
	return id
}

var viMap = strings.NewReplacer(
	"à", "a", "á", "a", "ạ", "a", "ả", "a", "ã", "a", "â", "a", "ầ", "a", "ấ", "a", "ậ", "a", "ẩ", "a", "ẫ", "a", "ă", "a", "ằ", "a", "ắ", "a", "ặ", "a", "ẳ", "a", "ẵ", "a",
	"è", "e", "é", "e", "ẹ", "e", "ẻ", "e", "ẽ", "e", "ê", "e", "ề", "e", "ế", "e", "ệ", "e", "ể", "e", "ễ", "e",
	"ì", "i", "í", "i", "ị", "i", "ỉ", "i", "ĩ", "i",
	"ò", "o", "ó", "o", "ọ", "o", "ỏ", "o", "õ", "o", "ô", "o", "ồ", "o", "ố", "o", "ộ", "o", "ổ", "o", "ỗ", "o", "ơ", "o", "ờ", "o", "ớ", "o", "ợ", "o", "ở", "o", "ỡ", "o",
	"ù", "u", "ú", "u", "ụ", "u", "ủ", "u", "ũ", "u", "ư", "u", "ừ", "u", "ứ", "u", "ự", "u", "ử", "u", "ữ", "u",
	"ỳ", "y", "ý", "y", "ỵ", "y", "ỷ", "y", "ỹ", "y", "đ", "d")

func removeAccents(s string) string { return viMap.Replace(s) }

// renderMarkdown hỗ trợ: # ## ### tiêu đề, đoạn văn, danh sách -/*/1., **đậm**, *nghiêng*, [link](http(s)|/path).
// Mọi HTML thô bị escape. Trả HTML và mục lục (h2/h3).
func renderMarkdown(md string) (string, []TOCItem) {
	var b strings.Builder
	toc := []TOCItem{}
	used := map[string]int{}
	var para []string
	list := "" // "", "ul", "ol"
	flushPara := func() {
		if len(para) > 0 {
			b.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
	}
	closeList := func() {
		if list != "" {
			b.WriteString("</" + list + ">\n")
			list = ""
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		trim := strings.TrimSpace(line)
		switch {
		case trim == "":
			flushPara()
			closeList()
		case strings.HasPrefix(trim, "#"):
			flushPara()
			closeList()
			lvl := 0
			for lvl < len(trim) && trim[lvl] == '#' {
				lvl++
			}
			text := strings.TrimSpace(trim[lvl:])
			if lvl > 3 || text == "" {
				para = append(para, trim)
				continue
			}
			id := headingID(text, used)
			if lvl >= 2 {
				toc = append(toc, TOCItem{ID: id, Text: text})
			}
			fmt.Fprintf(&b, "<h%d id=%q>%s</h%d>\n", lvl, id, inline(text), lvl)
		case strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* "):
			flushPara()
			if list != "ul" {
				closeList()
				b.WriteString("<ul>\n")
				list = "ul"
			}
			b.WriteString("<li>" + inline(strings.TrimSpace(trim[2:])) + "</li>\n")
		case reOL.MatchString(trim):
			flushPara()
			if list != "ol" {
				closeList()
				b.WriteString("<ol>\n")
				list = "ol"
			}
			b.WriteString("<li>" + inline(reOL.FindStringSubmatch(trim)[1]) + "</li>\n")
		default:
			closeList()
			para = append(para, trim)
		}
	}
	flushPara()
	closeList()
	return b.String(), toc
}
