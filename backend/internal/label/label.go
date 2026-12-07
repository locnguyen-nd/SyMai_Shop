// Package label: nhãn sản phẩm có icon (S-01): CRUD (OWNER), gán nhãn MANUAL (OWNER+STAFF), nhãn AUTO theo HSD lô FEFO.
// Payload storefront đọc nhãn ở internal/store (loadBundles); package này chỉ quản trị và job AUTO.
package label

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	maxActiveLabels = 20
	maxPerProduct   = 6
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// Icons là thư viện icon hợp lệ (khóa lucide); Colors là bảng màu token.
var (
	Icons = []string{"calendar-check", "gift", "package", "flame", "star", "heart", "baby", "shield-check", "truck", "tag",
		"percent", "sparkles", "leaf", "clock", "thumbs-up", "award", "milk", "badge-check"}
	Colors = []string{"mint", "brand", "amber", "rose", "sky", "violet", "slate"}
)

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// Service truy cập DB.
type Service struct {
	pool *pgxpool.Pool
	Now  func() time.Time
}

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, Now: time.Now} }

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func coded(status int, code, title, detail string) *httpx.Error {
	return httpx.New(status, code, title, detail)
}

// Mount: GET/assign/PUT product labels cho OWNER+STAFF; ghi nhãn chỉ OWNER.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		both := auth.RequireRole(auth.RoleOwner, auth.RoleStaff)
		owner := auth.RequireRole(auth.RoleOwner)
		g.With(both).Get("/admin/labels", httpx.Handle(svc.hList))
		g.With(both).Get("/admin/label-icons", httpx.Handle(svc.hIcons))
		g.With(both).Post("/admin/labels/{id}/assign", httpx.Handle(svc.hAssign))
		g.With(both).Put("/admin/products/{id}/labels", httpx.Handle(svc.hPutProduct))
		g.With(owner).Post("/admin/labels", httpx.Handle(svc.hCreate))
		g.With(owner).Put("/admin/labels/order", httpx.Handle(svc.hOrder))
		g.With(owner).Patch("/admin/labels/{id}", httpx.Handle(svc.hPatch))
		g.With(owner).Delete("/admin/labels/{id}", httpx.Handle(svc.hDelete))
	})
}

func principal(r *http.Request) (auth.Principal, error) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return p, httpx.Unauthorized("authentication required")
	}
	return p, nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func clientIP(r *http.Request) any {
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return a.Addr().String()
	}
	return nil
}

func (s *Service) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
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

func audit(ctx context.Context, tx pgx.Tx, r *http.Request, uid int64, action string, entityID int64, after any) error {
	b, _ := json.Marshal(after)
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,$2,'product_label',$3,$4::jsonb,$5::inet)`,
		uid, action, entityID, string(b), clientIP(r))
	return err
}

// ---------------------------------------------------------------- model

// Label là openapi ProductLabel.
type Label struct {
	ID           int             `json:"id"`
	Code         string          `json:"code"`
	Name         string          `json:"name"`
	Description  *string         `json:"description"`
	IconKey      string          `json:"icon_key"`
	ColorKey     string          `json:"color_key"`
	Kind         string          `json:"kind"`
	AutoConfig   json.RawMessage `json:"auto_config"`
	SortOrder    int             `json:"sort_order"`
	IsSystem     bool            `json:"is_system"`
	IsActive     bool            `json:"is_active"`
	ProductCount int             `json:"product_count"`
}

const labelCols = `l.id, l.code, l.name, l.description, l.icon_key, l.color_key, l.kind::text, l.auto_config, l.sort_order, l.is_system, l.is_active,
	(SELECT count(*) FROM product_label_links k WHERE k.label_id = l.id)::int`

func scanLabel(row pgx.Row) (Label, error) {
	var l Label
	err := row.Scan(&l.ID, &l.Code, &l.Name, &l.Description, &l.IconKey, &l.ColorKey, &l.Kind, &l.AutoConfig, &l.SortOrder, &l.IsSystem, &l.IsActive, &l.ProductCount)
	return l, err
}

func getLabel(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id int64) (Label, error) {
	l, err := scanLabel(q.QueryRow(ctx, `SELECT `+labelCols+` FROM product_labels l WHERE l.id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return l, httpx.NotFound("label not found")
	}
	return l, err
}

func (s *Service) hList(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.pool.Query(r.Context(), `SELECT `+labelCols+` FROM product_labels l ORDER BY l.sort_order, l.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Label{}
	for rows.Next() {
		l, err := scanLabel(rows)
		if err != nil {
			return err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) hIcons(w http.ResponseWriter, _ *http.Request) error {
	type icon struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	ics := make([]icon, len(Icons))
	for i, k := range Icons {
		ics[i] = icon{k, k}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"icons": ics, "colors": Colors})
	return nil
}

type labelIn struct {
	Code        *string         `json:"code"`
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	IconKey     *string         `json:"icon_key"`
	ColorKey    *string         `json:"color_key"`
	Kind        *string         `json:"kind"`
	AutoConfig  json.RawMessage `json:"auto_config"`
	IsActive    *bool           `json:"is_active"`
}

func validateCommon(in *labelIn) error {
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if l := len([]rune(n)); l < 2 || l > 30 {
			return bad("name", "2..30 characters")
		}
		in.Name = &n
	}
	if in.Description != nil && len([]rune(*in.Description)) > 140 {
		return bad("description", "max 140 characters")
	}
	if in.IconKey != nil && !contains(Icons, *in.IconKey) {
		return coded(http.StatusUnprocessableEntity, "ICON_UNKNOWN", "Icon không có trong thư viện", *in.IconKey)
	}
	if in.ColorKey != nil && !contains(Colors, *in.ColorKey) {
		return bad("color_key", "unknown color")
	}
	if in.Kind != nil && *in.Kind != "MANUAL" && *in.Kind != "AUTO_FAR_EXPIRY" {
		return bad("kind", "must be MANUAL or AUTO_FAR_EXPIRY")
	}
	if len(in.AutoConfig) > 0 {
		var cfg struct {
			MinMonths *int `json:"min_months"`
		}
		if err := json.Unmarshal(in.AutoConfig, &cfg); err != nil {
			return bad("auto_config", "must be an object")
		}
		if cfg.MinMonths != nil && (*cfg.MinMonths < 1 || *cfg.MinMonths > 60) {
			return bad("auto_config.min_months", "must be 1..60")
		}
	}
	return nil
}

func activeCount(ctx context.Context, tx pgx.Tx) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM product_labels WHERE is_active`).Scan(&n)
	return n, err
}

func limitReached(detail string) error {
	return coded(http.StatusUnprocessableEntity, "LIMIT_REACHED", "Vượt giới hạn", detail)
}

func (s *Service) hCreate(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in labelIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Code == nil || in.Name == nil || in.IconKey == nil {
		return bad("body", "code, name, icon_key are required")
	}
	if err := validateCommon(&in); err != nil {
		return err
	}
	code := *in.Code
	if len(code) < 2 || len(code) > 40 || strings.Trim(code, "abcdefghijklmnopqrstuvwxyz0123456789_") != "" {
		return bad("code", "must match ^[a-z0-9_]{2,40}$")
	}
	color, kind, active := "brand", "MANUAL", true
	if in.ColorKey != nil {
		color = *in.ColorKey
	}
	if in.Kind != nil {
		kind = *in.Kind
	}
	if in.IsActive != nil {
		active = *in.IsActive
	}
	cfg := in.AutoConfig
	if len(cfg) == 0 {
		cfg = json.RawMessage(`{}`)
		if kind == "AUTO_FAR_EXPIRY" {
			cfg = json.RawMessage(`{"min_months":12}`)
		}
	}
	var l Label
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		if active {
			if n, err := activeCount(r.Context(), tx); err != nil {
				return err
			} else if n >= maxActiveLabels {
				return limitReached(fmt.Sprintf("at most %d active labels", maxActiveLabels))
			}
		}
		var id int
		err := tx.QueryRow(r.Context(), `INSERT INTO product_labels (code, name, description, icon_key, color_key, kind, auto_config, is_active, sort_order)
		    VALUES ($1,$2,$3,$4,$5,$6::label_kind,$7::jsonb,$8, COALESCE((SELECT max(sort_order) FROM product_labels),0)+10) RETURNING id`,
			code, *in.Name, in.Description, *in.IconKey, color, kind, string(cfg), active).Scan(&id)
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return coded(http.StatusConflict, "LABEL_CODE_EXISTS", "Mã nhãn đã tồn tại", code)
			}
			return err
		}
		if l, err = getLabel(r.Context(), tx, int64(id)); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "label.create", int64(id), l)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, l)
	return nil
}

func (s *Service) hPatch(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in labelIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := validateCommon(&in); err != nil {
		return err
	}
	var out Label
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var system, wasActive bool
		var code, kind string
		if err := tx.QueryRow(r.Context(), `SELECT is_system, is_active, code, kind::text FROM product_labels WHERE id=$1 FOR UPDATE`, id).Scan(&system, &wasActive, &code, &kind); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("label not found")
			}
			return err
		}
		if system && ((in.Code != nil && *in.Code != code) || (in.Kind != nil && *in.Kind != kind)) {
			return coded(http.StatusForbidden, "LABEL_SYSTEM", "Nhãn hệ thống không đổi code/kind", code)
		}
		if !system && in.Code != nil && *in.Code != code {
			return bad("code", "code cannot change")
		}
		if in.IsActive != nil && *in.IsActive && !wasActive {
			if n, err := activeCount(r.Context(), tx); err != nil {
				return err
			} else if n >= maxActiveLabels {
				return limitReached(fmt.Sprintf("at most %d active labels", maxActiveLabels))
			}
		}
		var cfg any
		if len(in.AutoConfig) > 0 {
			cfg = string(in.AutoConfig)
		}
		if _, err := tx.Exec(r.Context(), `UPDATE product_labels SET name=COALESCE($2,name), description=COALESCE($3,description), icon_key=COALESCE($4,icon_key),
		    color_key=COALESCE($5,color_key), kind=COALESCE($6::label_kind,kind), auto_config=COALESCE($7::jsonb,auto_config),
		    is_active=COALESCE($8,is_active), updated_at=now() WHERE id=$1`,
			id, in.Name, in.Description, in.IconKey, in.ColorKey, in.Kind, cfg, in.IsActive); err != nil {
			return err
		}
		var err error
		if out, err = getLabel(r.Context(), tx, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "label.update", id, out)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) hDelete(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	force := r.URL.Query().Get("force") == "true"
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		l, err := getLabel(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if l.IsSystem {
			return coded(http.StatusForbidden, "LABEL_SYSTEM", "Nhãn hệ thống chỉ tắt được, không xóa", l.Code)
		}
		if l.ProductCount > 0 && !force {
			e := coded(http.StatusConflict, "LABEL_IN_USE", "Nhãn đang gán cho sản phẩm", l.Code)
			e.Meta = map[string]any{"product_count": l.ProductCount}
			return e
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM product_labels WHERE id=$1`, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "label.delete", id, map[string]any{"code": l.Code, "unlinked": l.ProductCount})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) hOrder(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if len(in.IDs) == 0 || len(in.IDs) > 200 {
		return bad("ids", "required, max 200")
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		for i, id := range in.IDs {
			tag, err := tx.Exec(r.Context(), `UPDATE product_labels SET sort_order=$2, updated_at=now() WHERE id=$1`, id, (i+1)*10)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return bad("ids", fmt.Sprintf("label %d not found", id))
			}
		}
		return audit(r.Context(), tx, r, p.UserID, "label.reorder", 0, in.IDs)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------------------------------------------------------- gán nhãn

// hPutProduct thay toàn bộ nhãn MANUAL của SP, giữ nguyên liên kết AUTO; tối đa 6 nhãn/SP.
func (s *Service) hPutProduct(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	pid, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		LabelIDs []int64 `json:"label_ids"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if len(in.LabelIDs) > maxPerProduct {
		return limitReached(fmt.Sprintf("at most %d labels per product", maxPerProduct))
	}
	var out []map[string]any
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(r.Context(), `SELECT 1 FROM products WHERE id=$1 FOR UPDATE`, pid).Scan(&one); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("product not found")
			}
			return err
		}
		ids := uniq(in.LabelIDs)
		rows, err := tx.Query(r.Context(), `SELECT id, kind::text FROM product_labels WHERE id = ANY($1)`, ids)
		if err != nil {
			return err
		}
		found := map[int64]string{}
		for rows.Next() {
			var id int64
			var k string
			if err := rows.Scan(&id, &k); err != nil {
				rows.Close()
				return err
			}
			found[id] = k
		}
		rows.Close()
		var manual []int64
		for _, id := range ids {
			k, ok := found[id]
			if !ok {
				return bad("label_ids", fmt.Sprintf("label %d not found", id))
			}
			if k == "MANUAL" { // nhãn AUTO bị bỏ qua
				manual = append(manual, id)
			}
		}
		var autoN int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM product_label_links WHERE product_id=$1 AND source='AUTO'`, pid).Scan(&autoN); err != nil {
			return err
		}
		if len(manual)+autoN > maxPerProduct {
			return limitReached(fmt.Sprintf("at most %d labels per product", maxPerProduct))
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM product_label_links WHERE product_id=$1 AND source='MANUAL'`, pid); err != nil {
			return err
		}
		for _, id := range manual {
			if _, err := tx.Exec(r.Context(), `INSERT INTO product_label_links (product_id, label_id, source) VALUES ($1,$2,'MANUAL') ON CONFLICT DO NOTHING`, pid, id); err != nil {
				return err
			}
		}
		if err := audit(r.Context(), tx, r, p.UserID, "label.set_product", pid, map[string]any{"label_ids": manual}); err != nil {
			return err
		}
		lr, err := tx.Query(r.Context(), `SELECT l.code, l.name, l.description, l.icon_key, l.color_key
		    FROM product_label_links k JOIN product_labels l ON l.id = k.label_id WHERE k.product_id=$1 AND l.is_active ORDER BY l.sort_order, l.id`, pid)
		if err != nil {
			return err
		}
		defer lr.Close()
		out = []map[string]any{}
		for lr.Next() {
			var code, name, icon, color string
			var desc *string
			if err := lr.Scan(&code, &name, &desc, &icon, &color); err != nil {
				return err
			}
			out = append(out, map[string]any{"code": code, "name": name, "description": desc, "icon_key": icon, "color_key": color})
		}
		return lr.Err()
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func uniq(in []int64) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// hAssign gán/gỡ hàng loạt nhãn MANUAL theo danh sách SP hoặc bộ lọc; idempotent; nhãn AUTO bị từ chối.
func (s *Service) hAssign(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Mode       string  `json:"mode"`
		ProductIDs []int64 `json:"product_ids"`
		Filter     *struct {
			BrandID    *int64  `json:"brand_id"`
			CategoryID *int64  `json:"category_id"`
			Q          *string `json:"q"`
		} `json:"filter"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Mode != "ADD" && in.Mode != "REMOVE" {
		return bad("mode", "must be ADD or REMOVE")
	}
	if len(in.ProductIDs) == 0 && in.Filter == nil {
		return bad("body", "product_ids or filter required")
	}
	if len(in.ProductIDs) > 5000 {
		return bad("product_ids", "too many")
	}
	var affected int64
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		l, err := getLabel(r.Context(), tx, id)
		if err != nil {
			return err
		}
		if l.Kind != "MANUAL" {
			return bad("label", "AUTO label cannot be assigned manually")
		}
		// SP mục tiêu (đang hoạt động)
		conds := []string{"p.is_active"}
		var args []any
		add := func(c string, v any) {
			args = append(args, v)
			conds = append(conds, strings.Replace(c, "?", "$"+strconv.Itoa(len(args)), 1))
		}
		if len(in.ProductIDs) > 0 {
			add("p.id = ANY(?)", in.ProductIDs)
		}
		if f := in.Filter; f != nil {
			if f.BrandID != nil {
				add("p.brand_id = ?", *f.BrandID)
			}
			if f.CategoryID != nil {
				add("p.category_id = ?", *f.CategoryID)
			}
			if f.Q != nil && strings.TrimSpace(*f.Q) != "" {
				for _, t := range strings.Fields(*f.Q) {
					add("p.search_text LIKE '%' || f_unaccent(?) || '%' ESCAPE '\\'", strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(t))
				}
			}
		}
		where := strings.Join(conds, " AND ")
		if in.Mode == "REMOVE" {
			tag, err := tx.Exec(r.Context(), `DELETE FROM product_label_links k USING products p WHERE k.label_id = `+strconv.FormatInt(id, 10)+` AND k.source='MANUAL' AND k.product_id = p.id AND `+where, args...)
			if err != nil {
				return err
			}
			affected = tag.RowsAffected()
		} else {
			// Không vượt 6 nhãn/SP: chỉ gán cho SP còn chỗ
			tag, err := tx.Exec(r.Context(), `INSERT INTO product_label_links (product_id, label_id, source)
			    SELECT p.id, `+strconv.FormatInt(id, 10)+`, 'MANUAL' FROM products p
			     WHERE `+where+` AND (SELECT count(*) FROM product_label_links k WHERE k.product_id = p.id) < `+strconv.Itoa(maxPerProduct)+`
			       AND NOT EXISTS (SELECT 1 FROM product_label_links k WHERE k.product_id = p.id AND k.label_id = `+strconv.FormatInt(id, 10)+`)
			    ON CONFLICT DO NOTHING`, args...)
			if err != nil {
				return err
			}
			affected = tag.RowsAffected()
		}
		return audit(r.Context(), tx, r, p.UserID, "label.assign", id, map[string]any{"mode": in.Mode, "affected": affected})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"affected": affected})
	return nil
}

// ---------------------------------------------------------------- AUTO

// RecomputeAuto tính lại liên kết nhãn AUTO_FAR_EXPIRY: SP có lô FEFO đầu tiên (còn tồn, không khóa, chưa hết hạn)
// với HSD >= hôm nay + min_months được gắn source=AUTO; không còn đạt thì gỡ. Trả (đã gắn thêm, đã gỡ).
func (s *Service) RecomputeAuto(ctx context.Context) (added, removed int64, err error) {
	today := s.Now().In(vnZone).Format("2006-01-02")
	rows, err := s.pool.Query(ctx, `SELECT id, COALESCE((auto_config->>'min_months')::int, 12) FROM product_labels WHERE kind='AUTO_FAR_EXPIRY' AND is_active`)
	if err != nil {
		return 0, 0, err
	}
	type lab struct{ id, months int }
	var labs []lab
	for rows.Next() {
		var l lab
		if err := rows.Scan(&l.id, &l.months); err != nil {
			rows.Close()
			return 0, 0, err
		}
		labs = append(labs, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	for _, l := range labs {
		err := s.withTx(ctx, func(tx pgx.Tx) error {
			const want = `SELECT f.product_id FROM (
			    SELECT DISTINCT ON (product_id) product_id, expiry_date FROM stock_batches
			     WHERE qty_on_hand > 0 AND NOT is_blocked AND expiry_date IS NOT NULL AND expiry_date >= $1::date
			     ORDER BY product_id, expiry_date) f
			  WHERE f.expiry_date >= ($1::date + make_interval(months => $2))`
			del, err := tx.Exec(ctx, `DELETE FROM product_label_links WHERE label_id=$3 AND source='AUTO' AND product_id NOT IN (`+want+`)`, today, l.months, l.id)
			if err != nil {
				return err
			}
			ins, err := tx.Exec(ctx, `INSERT INTO product_label_links (product_id, label_id, source) SELECT w.product_id, $3, 'AUTO' FROM (`+want+`) w(product_id)
			    ON CONFLICT DO NOTHING`, today, l.months, l.id)
			if err != nil {
				return err
			}
			added += ins.RowsAffected()
			removed += del.RowsAffected()
			return nil
		})
		if err != nil {
			return added, removed, err
		}
	}
	return added, removed, nil
}

// RunAuto chạy RecomputeAuto ngay rồi lặp mỗi interval (mặc định 15 phút) tới khi ctx hủy.
func (s *Service) RunAuto(ctx context.Context, interval time.Duration, onErr func(error)) {
	run := func() {
		if _, _, err := s.RecomputeAuto(ctx); err != nil && ctx.Err() == nil && onErr != nil {
			onErr(err)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
