package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Store truy cập DB cho catalog (SQL tham số hóa, pgx v5).
type Store struct {
	pool *pgxpool.Pool
	r2   R2Config
}

// NewStore tạo Store.
func NewStore(pool *pgxpool.Pool, r2 R2Config) *Store { return &Store{pool: pool, r2: r2} }

var errSlugTaken = errors.New("slug taken")

const maxSlugRetries = 4

func conflict(detail string, meta map[string]any) *httpx.Error {
	e := httpx.Conflict(httpx.CodeConflict, "Dữ liệu bị trùng", detail)
	e.Meta = meta
	return e
}

// mapErr đổi lỗi Postgres thành lỗi nghiệp vụ.
func mapErr(err error) error {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return err
	}
	switch pe.Code {
	case "23505":
		switch pe.ConstraintName {
		case "products_sku_key":
			return conflict("sku already exists", map[string]any{"field": "sku", "value": duplicateValue(pe.Detail)})
		case "barcodes_pkey":
			v := duplicateValue(pe.Detail)
			return conflict("barcode already exists", map[string]any{"field": "barcode", "barcodes": []string{v}})
		case "products_slug_key", "brands_slug_key", "categories_slug_key":
			return errSlugTaken
		case "brands_name_key":
			return conflict("brand name already exists", map[string]any{"field": "name", "value": duplicateValue(pe.Detail)})
		case "product_units_product_id_name_key":
			return conflict("unit name already exists", map[string]any{"field": "units.name"})
		}
	case "23503":
		switch pe.ConstraintName {
		case "products_brand_id_fkey":
			return httpx.Validation(httpx.FieldError{Field: "brand_id", Message: "brand not found"})
		case "products_category_id_fkey":
			return httpx.Validation(httpx.FieldError{Field: "category_id", Message: "category not found"})
		case "categories_parent_id_fkey":
			return httpx.Validation(httpx.FieldError{Field: "parent_id", Message: "parent category not found"})
		}
	}
	return err
}

func (s *Store) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	for attempt := 0; ; attempt++ {
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return err
		}
		err = fn(tx)
		if err == nil {
			if err = tx.Commit(ctx); err == nil {
				return nil
			}
		} else {
			_ = tx.Rollback(ctx)
		}
		err = mapErr(err)
		if errors.Is(err, errSlugTaken) && attempt < maxSlugRetries {
			continue
		}
		if errors.Is(err, errSlugTaken) {
			return conflict("cannot allocate unique slug", map[string]any{"field": "slug"})
		}
		return err
	}
}

// takenSlugs trả các slug đã dùng bắt đầu bằng base (base, base-N).
func takenSlugs(ctx context.Context, tx pgx.Tx, table, base string) (map[string]bool, error) {
	rows, err := tx.Query(ctx, "SELECT slug FROM "+table+" WHERE slug = $1 OR slug LIKE $1 || '-%'", base)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var sl string
		if err := rows.Scan(&sl); err != nil {
			return nil, err
		}
		m[sl] = true
	}
	return m, rows.Err()
}

func allCodes(units []UnitInput) []string {
	var codes []string
	for _, u := range units {
		codes = append(codes, u.Barcodes...)
	}
	return codes
}

// checkBarcodes báo 409 nếu có mã đã tồn tại (gọi sau khi đã xóa mã của chính sản phẩm khi sửa).
func checkBarcodes(ctx context.Context, tx pgx.Tx, codes []string) error {
	if len(codes) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, "SELECT code FROM barcodes WHERE code = ANY($1) ORDER BY code", codes)
	if err != nil {
		return err
	}
	defer rows.Close()
	var dup []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return err
		}
		dup = append(dup, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(dup) > 0 {
		return conflict("barcode already exists", map[string]any{"field": "barcode", "barcodes": dup})
	}
	return nil
}

func insertUnit(ctx context.Context, tx pgx.Tx, pid int64, idx int, u UnitInput) error {
	var uid int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO product_units (product_id, name, factor, is_base, price, web_price, compare_at_price, sort_order)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		pid, u.Name, u.Factor, u.IsBase, u.Price, u.WebPrice, u.CompareAtPrice, idx).Scan(&uid); err != nil {
		return err
	}
	return insertBarcodes(ctx, tx, uid, u.Barcodes)
}

func insertBarcodes(ctx context.Context, tx pgx.Tx, uid int64, codes []string) error {
	if len(codes) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, "INSERT INTO barcodes (code, unit_id) SELECT unnest($1::text[]), $2", codes, uid)
	return err
}

// Create tạo sản phẩm + đơn vị + mã vạch trong 1 TX; trả id.
func (s *Store) Create(ctx context.Context, in ProductInput) (int64, error) {
	var id int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		base := Slugify(in.Name)
		if base == "" {
			base = Slugify(in.SKU)
		}
		taken, err := takenSlugs(ctx, tx, "products", base)
		if err != nil {
			return err
		}
		slug := uniqueSlug(base, taken)
		if err := checkBarcodes(ctx, tx, allCodes(in.Units)); err != nil {
			return err
		}
		track := in.TrackExpiry == nil || *in.TrackExpiry
		active := in.IsActive == nil || *in.IsActive
		web := in.IsWebVisible == nil || *in.IsWebVisible
		if err := tx.QueryRow(ctx,
			`INSERT INTO products (sku, name, slug, brand_id, category_id, age_ranges, size_label, base_unit_name,
			        description, tags, min_stock, track_expiry, is_active, is_web_visible, promo_excluded, is_gift_only)
			 VALUES ($1,$2,$3,$4,$5,$6::age_range[],$7,$8,$9,$10,$11,$12,$13,$14,$15,$16) RETURNING id`,
			in.SKU, in.Name, slug, in.BrandID, in.CategoryID, in.AgeRanges, in.SizeLabel, in.BaseUnitName,
			in.Description, in.Tags, in.MinStock, track, active, web,
			in.PromoExcluded != nil && *in.PromoExcluded, in.IsGiftOnly != nil && *in.IsGiftOnly).Scan(&id); err != nil {
			return err
		}
		for i, u := range in.Units {
			if err := insertUnit(ctx, tx, id, i, u); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

type existingUnit struct {
	id   int64
	name string
}

// Update đồng bộ product + units + barcodes; khóa hàng product FOR UPDATE.
func (s *Store) Update(ctx context.Context, id int64, in ProductInput) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var locked int64
		if err := tx.QueryRow(ctx, "SELECT id FROM products WHERE id = $1 FOR UPDATE", id).Scan(&locked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("product not found")
			}
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE products SET sku=$2, name=$3, brand_id=$4, category_id=$5, age_ranges=$6::age_range[], size_label=$7,
			        base_unit_name=$8, description=$9, tags=$10, min_stock=$11,
			        track_expiry=COALESCE($12, track_expiry), is_active=COALESCE($13, is_active),
			        is_web_visible=COALESCE($14, is_web_visible), promo_excluded=COALESCE($15, promo_excluded),
			        is_gift_only=COALESCE($16, is_gift_only), updated_at=now()
			 WHERE id=$1`,
			id, in.SKU, in.Name, in.BrandID, in.CategoryID, in.AgeRanges, in.SizeLabel, in.BaseUnitName,
			in.Description, in.Tags, in.MinStock, in.TrackExpiry, in.IsActive, in.IsWebVisible, in.PromoExcluded, in.IsGiftOnly); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, "SELECT id, name FROM product_units WHERE product_id=$1 ORDER BY id", id)
		if err != nil {
			return err
		}
		var existing []existingUnit
		for rows.Next() {
			var e existingUnit
			if err := rows.Scan(&e.id, &e.name); err != nil {
				rows.Close()
				return err
			}
			existing = append(existing, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		byID := map[int64]bool{}
		byName := map[string]int64{}
		for _, e := range existing {
			byID[e.id] = true
			byName[strings.ToLower(e.name)] = e.id
		}
		matched := make([]int64, len(in.Units)) // 0 = đơn vị mới
		used := map[int64]bool{}
		for i, u := range in.Units {
			var mid int64
			switch {
			case u.ID != nil:
				if !byID[*u.ID] {
					return httpx.Validation(httpx.FieldError{Field: "units[" + itoa(i) + "].id", Message: "unit does not belong to product"})
				}
				mid = *u.ID
			default:
				mid = byName[strings.ToLower(u.Name)]
			}
			if mid != 0 {
				if used[mid] {
					return httpx.Validation(httpx.FieldError{Field: "units[" + itoa(i) + "]", Message: "unit referenced twice"})
				}
				used[mid] = true
			}
			matched[i] = mid
		}

		// Xóa đơn vị không còn trong input; nếu đã được tham chiếu (order_items, ...) -> 409.
		for _, e := range existing {
			if used[e.id] {
				continue
			}
			if _, err := tx.Exec(ctx, "DELETE FROM barcodes WHERE unit_id=$1", e.id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM product_units WHERE id=$1", e.id); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23503" {
					return conflict("unit is referenced by existing documents and cannot be deleted",
						map[string]any{"field": "units", "unit_id": e.id, "unit_name": e.name})
				}
				return err
			}
		}

		kept := make([]int64, 0, len(in.Units))
		for _, m := range matched {
			if m != 0 {
				kept = append(kept, m)
			}
		}
		// Gỡ cờ base + tên tạm để hoán đổi không vướng unique; xóa mã vạch cũ của đơn vị giữ lại.
		if _, err := tx.Exec(ctx, "UPDATE product_units SET is_base=false WHERE product_id=$1 AND is_base", id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE product_units SET name='~'||id::text WHERE id = ANY($1)", kept); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM barcodes WHERE unit_id = ANY($1)", kept); err != nil {
			return err
		}
		if err := checkBarcodes(ctx, tx, allCodes(in.Units)); err != nil {
			return err
		}
		for i, u := range in.Units {
			if matched[i] == 0 {
				if err := insertUnit(ctx, tx, id, i, u); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx,
				`UPDATE product_units SET name=$2, factor=$3, is_base=$4, price=$5, web_price=$6, compare_at_price=$7, sort_order=$8
				 WHERE id=$1`,
				matched[i], u.Name, u.Factor, u.IsBase, u.Price, u.WebPrice, u.CompareAtPrice, i); err != nil {
				return err
			}
			if err := insertBarcodes(ctx, tx, matched[i], u.Barcodes); err != nil {
				return err
			}
		}
		return nil
	})
}

// Filter cho danh sách sản phẩm.
type Filter struct {
	ID         int64
	Q          string
	BrandID    *int
	CategoryID *int
	IsActive   *bool
	InStock    *bool  // true: tồn > 0; false: hết hàng (tồn <= 0)
	Label      string // mã nhãn (product_labels.code)
	Cursor     int64 // lấy id < Cursor (0 = từ đầu)
	Limit      int
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// List trả sản phẩm (id giảm dần) và con trỏ trang kế (0 = hết).
func (s *Store) List(ctx context.Context, f Filter) ([]Product, int64, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	var (
		where []string
		args  []any
	)
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }

	if f.ID != 0 {
		where = append(where, "p.id = "+arg(f.ID))
	}
	if f.Cursor > 0 {
		where = append(where, "p.id < "+arg(f.Cursor))
	}
	if f.BrandID != nil {
		where = append(where, "p.brand_id = "+arg(*f.BrandID))
	}
	if f.CategoryID != nil {
		where = append(where, "p.category_id = "+arg(*f.CategoryID))
	}
	if f.IsActive != nil {
		where = append(where, "p.is_active = "+arg(*f.IsActive))
	}
	if f.InStock != nil {
		if *f.InStock {
			where = append(where, "COALESCE(st.on_hand,0) > 0")
		} else {
			where = append(where, "COALESCE(st.on_hand,0) <= 0")
		}
	}
	if f.Label != "" {
		where = append(where, "EXISTS (SELECT 1 FROM product_label_links pll JOIN product_labels pl ON pl.id = pll.label_id WHERE pll.product_id = p.id AND pl.code = "+arg(f.Label)+")")
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		var terms []string
		for _, t := range strings.Fields(q) {
			terms = append(terms, "p.search_text LIKE '%' || f_unaccent("+arg(escapeLike(t))+") || '%'")
		}
		bc := arg(q)
		where = append(where, "(("+strings.Join(terms, " AND ")+") OR EXISTS (SELECT 1 FROM barcodes bc JOIN product_units pu ON pu.id=bc.unit_id WHERE pu.product_id=p.id AND bc.code = "+bc+"))")
	}
	sql := `SELECT p.id, p.sku, p.name, p.slug, p.brand_id, b.name, p.category_id, c.name, p.age_ranges::text[],
	               p.size_label, p.base_unit_name, p.description, p.tags, p.images, p.min_stock, p.track_expiry,
	               p.is_active, p.is_web_visible, p.promo_excluded, p.is_gift_only, COALESCE(st.on_hand,0), COALESCE(st.reserved,0)
	        FROM products p
	        LEFT JOIN brands b ON b.id = p.brand_id
	        LEFT JOIN categories c ON c.id = p.category_id
	        LEFT JOIN LATERAL (SELECT sum(qty_on_hand)::int AS on_hand, sum(qty_reserved)::int AS reserved
	                           FROM product_stock WHERE product_id = p.id) st ON true`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += " ORDER BY p.id DESC LIMIT " + arg(f.Limit+1)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Product
	for rows.Next() {
		var (
			p        Product
			brandID  *int
			brandNm  *string
			catID    *int
			catNm    *string
			imagesJS []byte
		)
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Slug, &brandID, &brandNm, &catID, &catNm, &p.AgeRanges,
			&p.SizeLabel, &p.BaseUnitName, &p.Description, &p.Tags, &imagesJS, &p.MinStock, &p.TrackExpiry,
			&p.IsActive, &p.IsWebVisible, &p.PromoExcluded, &p.IsGiftOnly, &p.Stock.OnHand, &p.Stock.Reserved); err != nil {
			return nil, 0, err
		}
		if brandID != nil && brandNm != nil {
			p.Brand = &Ref{ID: *brandID, Name: *brandNm}
		}
		if catID != nil && catNm != nil {
			p.Category = &Ref{ID: *catID, Name: *catNm}
		}
		p.Images = s.decodeImages(imagesJS)
		p.Units = []Unit{}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	rows.Close()

	var next int64
	if len(out) > f.Limit {
		out = out[:f.Limit]
		next = out[len(out)-1].ID
	}
	if err := s.attachUnits(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, next, nil
}

func (s *Store) decodeImages(raw []byte) []Image {
	var imgs []struct {
		Key string `json:"key"`
		W   int    `json:"w"`
	}
	out := []Image{}
	if len(raw) == 0 || json.Unmarshal(raw, &imgs) != nil {
		return out
	}
	for _, i := range imgs {
		out = append(out, Image{URL: s.r2.PublicBaseURL + "/" + i.Key, W: i.W})
	}
	return out
}

// attachUnits nạp đơn vị + mã vạch cho cả trang bằng 2 truy vấn (không N+1).
func (s *Store) attachUnits(ctx context.Context, ps []Product) error {
	if len(ps) == 0 {
		return nil
	}
	ids := make([]int64, len(ps))
	idx := make(map[int64]int, len(ps))
	for i, p := range ps {
		ids[i] = p.ID
		idx[p.ID] = i
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, product_id, name, factor, is_base, price, web_price, compare_at_price
		 FROM product_units WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
	if err != nil {
		return err
	}
	type ref struct{ p, u int }
	unitIdx := map[int64]ref{}
	var unitIDs []int64
	for rows.Next() {
		var u Unit
		var pid int64
		if err := rows.Scan(&u.ID, &pid, &u.Name, &u.Factor, &u.IsBase, &u.Price, &u.WebPrice, &u.CompareAtPrice); err != nil {
			rows.Close()
			return err
		}
		u.Barcodes = []string{}
		pi := idx[pid]
		ps[pi].Units = append(ps[pi].Units, u)
		unitIdx[u.ID] = ref{pi, len(ps[pi].Units) - 1}
		unitIDs = append(unitIDs, u.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(unitIDs) == 0 {
		return nil
	}
	brows, err := s.pool.Query(ctx, "SELECT unit_id, code FROM barcodes WHERE unit_id = ANY($1) ORDER BY code", unitIDs)
	if err != nil {
		return err
	}
	defer brows.Close()
	for brows.Next() {
		var uid int64
		var code string
		if err := brows.Scan(&uid, &code); err != nil {
			return err
		}
		r := unitIdx[uid]
		ps[r.p].Units[r.u].Barcodes = append(ps[r.p].Units[r.u].Barcodes, code)
	}
	return brows.Err()
}

// Get trả 1 sản phẩm hoặc 404.
func (s *Store) Get(ctx context.Context, id int64) (Product, error) {
	ps, _, err := s.List(ctx, Filter{ID: id, Limit: 1})
	if err != nil {
		return Product{}, err
	}
	if len(ps) == 0 {
		return Product{}, httpx.NotFound("product not found")
	}
	return ps[0], nil
}

// ProductExists kiểm tra sản phẩm tồn tại.
func (s *Store) ProductExists(ctx context.Context, id int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM products WHERE id=$1)", id).Scan(&ok)
	return ok, err
}

// PatchFlags cập nhật một phần các cờ khuyến mại. Bật promo_excluded (ND100) khi SP đang là điều kiện/quà của KM quà
// đang hoạt động -> 409 để chủ shop gỡ khỏi KM trước (tránh KM tặng/ưu đãi cho SP bị cấm).
func (s *Store) PatchFlags(ctx context.Context, id int64, in ProductFlagsPatch) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		var locked int64
		if err := tx.QueryRow(ctx, "SELECT id FROM products WHERE id = $1 FOR UPDATE", id).Scan(&locked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("product not found")
			}
			return err
		}
		if in.PromoExcluded != nil && *in.PromoExcluded {
			var inUse bool
			if err := tx.QueryRow(ctx,
				`SELECT EXISTS (
				   SELECT 1 FROM promotions pr
				    WHERE pr.type = 'GIFT' AND pr.is_active AND pr.ends_at > now()
				      AND (EXISTS (SELECT 1 FROM promotion_buy_conditions c JOIN product_units u ON u.id = c.unit_id WHERE c.promotion_id = pr.id AND u.product_id = $1)
				        OR EXISTS (SELECT 1 FROM promotion_gifts g JOIN product_units u ON u.id = g.unit_id WHERE g.promotion_id = pr.id AND u.product_id = $1)))`, id).Scan(&inUse); err != nil {
				return err
			}
			if inUse {
				return httpx.Conflict(httpx.CodeConflict, "Sản phẩm đang nằm trong khuyến mãi tặng quà", "remove the product from active gift promotions before setting promo_excluded")
			}
		}
		_, err := tx.Exec(ctx,
			`UPDATE products SET promo_excluded = COALESCE($2, promo_excluded), is_gift_only = COALESCE($3, is_gift_only), updated_at = now() WHERE id = $1`,
			id, in.PromoExcluded, in.IsGiftOnly)
		return err
	})
}
