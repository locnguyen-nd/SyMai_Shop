package catalog

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Handler là HTTP handler cho catalog.
type Handler struct {
	Store *Store
	R2    R2Config
	Now   func() time.Time
}

// Mount gắn route catalog vào router /v1: đọc cho mọi role đã đăng nhập, ghi cho OWNER.
func Mount(v1 chi.Router, pool *pgxpool.Pool, tokens *auth.TokenManager, r2 R2Config) {
	h := &Handler{Store: NewStore(pool, r2), R2: r2, Now: time.Now}
	v1.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tokens))
		g.Get("/products", httpx.Handle(h.ListProducts))
		g.Get("/products/{id}", httpx.Handle(h.GetProduct))
		g.Get("/brands", httpx.Handle(h.ListBrands))
		g.Get("/categories", httpx.Handle(h.ListCategories))
		g.Get("/product-groups", httpx.Handle(h.ListGroups))
		g.Group(func(w chi.Router) {
			w.Use(auth.RequireRole(auth.RoleOwner))
			w.Post("/product-groups", httpx.Handle(h.CreateGroup))
			w.Patch("/product-groups/{id}", httpx.Handle(h.PatchGroup))
			w.Post("/products", httpx.Handle(h.CreateProduct))
			w.Put("/products/{id}", httpx.Handle(h.UpdateProduct))
			w.Patch("/products/{id}", httpx.Handle(h.PatchProduct))
			w.Post("/products/{id}/images/presign", httpx.Handle(h.Presign))
			w.Post("/brands", httpx.Handle(h.CreateBrand))
			w.Post("/categories", httpx.Handle(h.CreateCategory))
		})
	})
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) error {
	qs := r.URL.Query()
	f := Filter{Q: qs.Get("q"), Limit: 50}
	var errs []httpx.FieldError
	intParam := func(name string) *int {
		v := qs.Get(name)
		if v == "" {
			return nil
		}
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, httpx.FieldError{Field: name, Message: "must be a positive integer"})
			return nil
		}
		return &n
	}
	f.BrandID = intParam("brand_id")
	f.CategoryID = intParam("category_id")
	if v := qs.Get("is_active"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, httpx.FieldError{Field: "is_active", Message: "must be boolean"})
		} else {
			f.IsActive = &b
		}
	}
	if v := qs.Get("in_stock"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, httpx.FieldError{Field: "in_stock", Message: "must be boolean"})
		} else {
			f.InStock = &b
		}
	}
	if v := qs.Get("label"); v != "" {
		if len(v) > 40 {
			errs = append(errs, httpx.FieldError{Field: "label", Message: "too long (max 40)"})
		}
		f.Label = v
	}
	if v := qs.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			errs = append(errs, httpx.FieldError{Field: "limit", Message: "must be 1..200"})
		} else {
			f.Limit = n
		}
	}
	if v := qs.Get("cursor"); v != "" {
		c, err := decodeCursor(v)
		if err != nil {
			errs = append(errs, httpx.FieldError{Field: "cursor", Message: "invalid cursor"})
		}
		f.Cursor = c
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	items, next, err := h.Store.List(r.Context(), f)
	if err != nil {
		return err
	}
	var nc *string
	if next > 0 {
		s := encodeCursor(next)
		nc = &s
	}
	if items == nil {
		items = []Product{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nc})
	return nil
}

func encodeCursor(id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func decodeCursor(s string) (int64, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || n <= 0 {
		return 0, strconv.ErrSyntax
	}
	return n, nil
}

func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, err := h.Store.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) error {
	var in ProductInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if e := in.Normalize(); e != nil {
		return e
	}
	id, err := h.Store.Create(r.Context(), in)
	if err != nil {
		return err
	}
	p, err := h.Store.Get(r.Context(), id)
	if err != nil {
		return err
	}
	w.Header().Set("Location", "/v1/products/"+strconv.FormatInt(id, 10))
	httpx.WriteJSON(w, http.StatusCreated, p)
	return nil
}

func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in ProductInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if e := in.Normalize(); e != nil {
		return e
	}
	if err := h.Store.Update(r.Context(), id, in); err != nil {
		return err
	}
	p, err := h.Store.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

// PatchProduct: PATCH /products/{id} (OWNER) cập nhật một phần cờ promo_excluded / is_gift_only.
func (h *Handler) PatchProduct(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in ProductFlagsPatch
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.PromoExcluded == nil && in.IsGiftOnly == nil {
		return httpx.Validation(httpx.FieldError{Field: "body", Message: "promo_excluded or is_gift_only required"})
	}
	if err := h.Store.PatchFlags(r.Context(), id, in); err != nil {
		return err
	}
	p, err := h.Store.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func (h *Handler) ListBrands(w http.ResponseWriter, r *http.Request) error {
	items, err := h.Store.ListBrands(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h *Handler) CreateBrand(w http.ResponseWriter, r *http.Request) error {
	var in BrandInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	b, err := h.Store.CreateBrand(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, b)
	return nil
}

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) error {
	items, err := h.Store.ListCategories(r.Context())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) error {
	var in CategoryInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	c, err := h.Store.CreateCategory(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

// Presign trả presigned PUT URL R2 cho từng size (400/1200), content_type chỉ image/webp.
func (h *Handler) Presign(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		ContentType string `json:"content_type"`
		Sizes       []int  `json:"sizes"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	if in.ContentType == "" {
		in.ContentType = "image/webp"
	}
	var errs []httpx.FieldError
	if in.ContentType != "image/webp" {
		errs = append(errs, httpx.FieldError{Field: "content_type", Message: "only image/webp is allowed"})
	}
	if len(in.Sizes) == 0 {
		in.Sizes = []int{400, 1200}
	}
	seen := map[int]bool{}
	for _, s := range in.Sizes {
		if s != 400 && s != 1200 {
			errs = append(errs, httpx.FieldError{Field: "sizes", Message: "allowed values: 400, 1200"})
			break
		}
		if seen[s] {
			errs = append(errs, httpx.FieldError{Field: "sizes", Message: "duplicate size"})
			break
		}
		seen[s] = true
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	if !h.R2.Configured() {
		return httpx.New(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Chưa cấu hình lưu trữ ảnh",
			"Chưa bật được tải ảnh lên: máy chủ chưa cấu hình kho ảnh Cloudflare R2. Vui lòng báo quản trị viên điền cấu hình R2 rồi thử lại.")
	}
	ok, err := h.Store.ProductExists(r.Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.NotFound("product not found")
	}
	now := h.Now()
	type upload struct {
		Size        int    `json:"size"`
		Key         string `json:"key"`
		PutURL      string `json:"put_url"`
		ContentType string `json:"content_type"`
	}
	ups := make([]upload, 0, len(in.Sizes))
	for _, s := range in.Sizes {
		key := "p/" + strconv.FormatInt(id, 10) + "/" + uuid.NewString() + "-" + strconv.Itoa(s) + ".webp"
		u, err := h.R2.PresignPut(key, in.ContentType, now, PresignTTL)
		if err != nil {
			return err
		}
		ups = append(ups, upload{Size: s, Key: key, PutURL: u, ContentType: in.ContentType})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"uploads": ups, "expires_in": int(PresignTTL.Seconds())})
	return nil
}
