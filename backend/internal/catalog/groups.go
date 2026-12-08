package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Nhóm biến thể sản phẩm (O-14): mã cha gom nhiều SP cùng loại khác size/vị; giá, tồn, lô ở cấp biến thể (BR-24).

// GroupVariantIn là một biến thể trong input.
type GroupVariantIn struct {
	ProductID     int64             `json:"product_id"`
	VariantValues map[string]string `json:"variant_values"`
}

// GroupInput là openapi ProductGroupInput. PATCH: trường nil = giữ nguyên; variants khác nil = thay toàn bộ danh sách.
type GroupInput struct {
	Name          *string           `json:"name"`
	BrandID       *int64            `json:"brand_id"`
	CategoryID    *int64            `json:"category_id"`
	AttributeKeys *[]string         `json:"attribute_keys"`
	Variants      *[]GroupVariantIn `json:"variants"`
}

// GroupVariantOut là biến thể trong response.
type GroupVariantOut struct {
	ProductID     int64             `json:"product_id"`
	SKU           string            `json:"sku"`
	Name          string            `json:"name"`
	IsActive      bool              `json:"is_active"`
	VariantValues map[string]string `json:"variant_values"`
}

// GroupOut là response nhóm.
type GroupOut struct {
	ID            int64             `json:"id"`
	Name          string            `json:"name"`
	Slug          string            `json:"slug"`
	BrandID       *int64            `json:"brand_id"`
	CategoryID    *int64            `json:"category_id"`
	AttributeKeys []string          `json:"attribute_keys"`
	IsWebVisible  bool              `json:"is_web_visible"`
	VariantCount  int               `json:"variant_count"`
	Variants      []GroupVariantOut `json:"variants"`
}

func groupBad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func validateAttrKeys(keys []string) ([]string, error) {
	if len(keys) == 0 || len(keys) > 5 {
		return nil, groupBad("attribute_keys", "1..5 keys")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" || len([]rune(k)) > 30 || seen[k] {
			return nil, groupBad("attribute_keys", "keys must be unique, non-empty, max 30 chars")
		}
		seen[k] = true
		out = append(out, k)
	}
	return out, nil
}

func validateVariants(vs []GroupVariantIn, keys []string) error {
	if len(vs) > 100 {
		return groupBad("variants", "max 100 variants")
	}
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	seenProd := map[int64]bool{}
	seenVal := map[string]bool{}
	for i, v := range vs {
		f := fmt.Sprintf("variants[%d]", i)
		if v.ProductID <= 0 {
			return groupBad(f+".product_id", "required")
		}
		if seenProd[v.ProductID] {
			return groupBad(f+".product_id", "duplicate product")
		}
		seenProd[v.ProductID] = true
		if len(v.VariantValues) == 0 {
			return groupBad(f+".variant_values", "required")
		}
		for k, val := range v.VariantValues {
			if !allowed[k] {
				return groupBad(f+".variant_values", "key "+k+" is not in attribute_keys")
			}
			if strings.TrimSpace(val) == "" || len([]rune(val)) > 60 {
				return groupBad(f+".variant_values", "value for "+k+" must be 1..60 chars")
			}
		}
		b, _ := json.Marshal(v.VariantValues) // encoding/json sắp xếp khóa map
		if seenVal[string(b)] {
			return coded409("VARIANT_EXISTS", "variant_values duplicated within the group")
		}
		seenVal[string(b)] = true
	}
	return nil
}

func coded409(code, detail string) error {
	return httpx.Conflict(code, "Dữ liệu bị trùng", detail)
}

func (s *Store) groupTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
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

type rowQ interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func loadGroups(ctx context.Context, q rowQ, where string, args ...any) ([]GroupOut, error) {
	rows, err := q.Query(ctx, `SELECT id, name, slug, brand_id, category_id, attribute_keys, is_web_visible FROM product_groups `+where+` ORDER BY id DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []GroupOut{}
	idx := map[int64]int{}
	var ids []int64
	for rows.Next() {
		var g GroupOut
		var brand, cat *int32
		if err := rows.Scan(&g.ID, &g.Name, &g.Slug, &brand, &cat, &g.AttributeKeys, &g.IsWebVisible); err != nil {
			rows.Close()
			return nil, err
		}
		if brand != nil {
			v := int64(*brand)
			g.BrandID = &v
		}
		if cat != nil {
			v := int64(*cat)
			g.CategoryID = &v
		}
		g.Variants = []GroupVariantOut{}
		idx[g.ID] = len(out)
		ids = append(ids, g.ID)
		out = append(out, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return out, err
	}
	vr, err := q.Query(ctx, `SELECT group_id, id, sku, name, is_active, variant_values FROM products WHERE group_id = ANY($1) ORDER BY group_id, id`, ids)
	if err != nil {
		return nil, err
	}
	defer vr.Close()
	for vr.Next() {
		var gid int64
		var v GroupVariantOut
		var raw []byte
		if err := vr.Scan(&gid, &v.ProductID, &v.SKU, &v.Name, &v.IsActive, &raw); err != nil {
			return nil, err
		}
		v.VariantValues = map[string]string{}
		_ = json.Unmarshal(raw, &v.VariantValues)
		g := &out[idx[gid]]
		g.Variants = append(g.Variants, v)
		g.VariantCount++
	}
	return out, vr.Err()
}

func (h *Handler) ListGroups(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var gs []GroupOut
	var err error
	if q != "" {
		gs, err = loadGroups(r.Context(), h.Store.pool, `WHERE name ILIKE '%' || $1 || '%'`, escapeLike(q))
	} else {
		gs, err = loadGroups(r.Context(), h.Store.pool, ``)
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": gs})
	return nil
}

func groupAudit(ctx context.Context, tx pgx.Tx, uid, id int64, action string, after any) error {
	b, _ := json.Marshal(after)
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after) VALUES ($1,$2,'product_group',$3,$4::jsonb)`, uid, action, id, string(b))
	return err
}

// assignVariants thay danh sách biến thể của nhóm (trong TX). Khóa SP theo id tăng dần.
func assignVariants(ctx context.Context, tx pgx.Tx, gid int64, vs []GroupVariantIn) error {
	if _, err := tx.Exec(ctx, `UPDATE products SET group_id = NULL, variant_values = '{}', updated_at = now()
		WHERE group_id = $1 AND NOT (id = ANY($2))`, gid, productIDs(vs)); err != nil {
		return err
	}
	sorted := append([]GroupVariantIn(nil), vs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ProductID < sorted[j].ProductID })
	for i, v := range sorted {
		var cur *int64
		err := tx.QueryRow(ctx, `SELECT group_id FROM products WHERE id = $1 FOR UPDATE`, v.ProductID).Scan(&cur)
		if errors.Is(err, pgx.ErrNoRows) {
			return groupBad(fmt.Sprintf("variants[%d].product_id", i), "product not found")
		}
		if err != nil {
			return err
		}
		if cur != nil && *cur != gid {
			return coded409("PRODUCT_IN_OTHER_GROUP", fmt.Sprintf("product %d already belongs to another group", v.ProductID))
		}
		vb, _ := json.Marshal(v.VariantValues)
		if _, err := tx.Exec(ctx, `UPDATE products SET group_id = $2, variant_values = $3::jsonb, updated_at = now() WHERE id = $1`, v.ProductID, gid, string(vb)); err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return coded409("VARIANT_EXISTS", "variant_values already used in this group")
			}
			return err
		}
	}
	return nil
}

func productIDs(vs []GroupVariantIn) []int64 {
	ids := make([]int64, 0, len(vs))
	for _, v := range vs {
		ids = append(ids, v.ProductID)
	}
	return ids
}

func fkToValidation(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23503" {
		switch pe.ConstraintName {
		case "product_groups_brand_id_fkey":
			return groupBad("brand_id", "brand not found")
		case "product_groups_category_id_fkey":
			return groupBad("category_id", "category not found")
		}
	}
	return err
}

func (h *Handler) CreateGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	var in GroupInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Name == nil {
		return groupBad("name", "required")
	}
	name := strings.TrimSpace(*in.Name)
	if l := len([]rune(name)); l < 2 || l > 200 {
		return groupBad("name", "2..200 characters")
	}
	keys := []string{"size"}
	if in.AttributeKeys != nil {
		var err error
		if keys, err = validateAttrKeys(*in.AttributeKeys); err != nil {
			return err
		}
	}
	var vs []GroupVariantIn
	if in.Variants != nil {
		vs = *in.Variants
	}
	if err := validateVariants(vs, keys); err != nil {
		return err
	}
	var id int64
	err := h.Store.groupTx(r.Context(), func(tx pgx.Tx) error {
		base := Slugify(name)
		if base == "" {
			base = "nhom"
		}
		slug := base
		for i := 2; ; i++ {
			var n int
			if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM product_groups WHERE slug = $1`, slug).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				break
			}
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO product_groups (name, slug, brand_id, category_id, attribute_keys) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			name, slug, in.BrandID, in.CategoryID, keys).Scan(&id); err != nil {
			return fkToValidation(err)
		}
		if err := assignVariants(r.Context(), tx, id, vs); err != nil {
			return err
		}
		return groupAudit(r.Context(), tx, p.UserID, id, "product_group.create", map[string]any{"name": name, "variants": len(vs)})
	})
	if err != nil {
		return err
	}
	gs, err := loadGroups(r.Context(), h.Store.pool, `WHERE id = $1`, id)
	if err != nil || len(gs) == 0 {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, gs[0])
	return nil
}

func (h *Handler) PatchGroup(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in GroupInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if l := len([]rune(n)); l < 2 || l > 200 {
			return groupBad("name", "2..200 characters")
		}
		in.Name = &n
	}
	err = h.Store.groupTx(r.Context(), func(tx pgx.Tx) error {
		var keys []string
		if e := tx.QueryRow(r.Context(), `SELECT attribute_keys FROM product_groups WHERE id = $1 FOR UPDATE`, id).Scan(&keys); e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return httpx.NotFound("product group not found")
			}
			return e
		}
		if in.AttributeKeys != nil {
			k, e := validateAttrKeys(*in.AttributeKeys)
			if e != nil {
				return e
			}
			keys = k
		}
		if in.Variants != nil {
			if e := validateVariants(*in.Variants, keys); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(r.Context(),
			`UPDATE product_groups SET name = COALESCE($2, name), brand_id = COALESCE($3, brand_id), category_id = COALESCE($4, category_id), attribute_keys = $5 WHERE id = $1`,
			id, in.Name, in.BrandID, in.CategoryID, keys); e != nil {
			return fkToValidation(e)
		}
		if in.Variants != nil {
			if e := assignVariants(r.Context(), tx, id, *in.Variants); e != nil {
				return e
			}
		}
		return groupAudit(r.Context(), tx, p.UserID, id, "product_group.update", in)
	})
	if err != nil {
		return err
	}
	gs, err := loadGroups(r.Context(), h.Store.pool, `WHERE id = $1`, id)
	if err != nil || len(gs) == 0 {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, gs[0])
	return nil
}
