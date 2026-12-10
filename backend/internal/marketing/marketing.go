// Package marketing: quản trị nội dung/khuyến mãi cho storefront (OWNER): banner, khuyến mãi, flash sale, voucher,
// bài viết, trang tĩnh. Storefront đọc cùng các bảng này qua internal/store (marketing.go).
package marketing

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Service truy cập DB.
type Service struct {
	pool          *pgxpool.Pool
	Now           func() time.Time
	PublicBaseURL string // R2_PUBLIC_BASE_URL, ghép image_url/cover_url
	R2            catalog.R2Config
}

// NewService tạo Service; PublicBaseURL lấy từ R2_PUBLIC_BASE_URL.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, Now: time.Now, PublicBaseURL: strings.TrimRight(os.Getenv("R2_PUBLIC_BASE_URL"), "/"), R2: catalog.R2FromEnv(os.Getenv)}
}

// Mount gắn /admin/{banners,promotions,flash-sales,vouchers,posts,pages}: chỉ OWNER.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner))
		g.Get("/admin/banners", httpx.Handle(svc.listBanners))
		g.Post("/admin/banners", httpx.Handle(svc.createBanner))
		g.Get("/admin/banners/{id}", httpx.Handle(svc.getBanner))
		g.Put("/admin/banners/{id}", httpx.Handle(svc.putBanner))
		g.Delete("/admin/banners/{id}", httpx.Handle(svc.deleteBanner))

		g.Get("/admin/promotions", httpx.Handle(svc.listPromotions))
		g.Post("/admin/promotions", httpx.Handle(svc.createPromotion))
		g.Get("/admin/promotions/{id}", httpx.Handle(svc.getPromotion))
		g.Put("/admin/promotions/{id}", httpx.Handle(svc.putPromotion))
		g.Delete("/admin/promotions/{id}", httpx.Handle(svc.deletePromotion))

		g.Get("/admin/flash-sales", httpx.Handle(svc.listFlash))
		g.Post("/admin/flash-sales", httpx.Handle(svc.createFlash))
		g.Put("/admin/flash-sales/{id}", httpx.Handle(svc.putFlash))
		g.Delete("/admin/flash-sales/{id}", httpx.Handle(svc.deleteFlash))

		g.Get("/admin/vouchers", httpx.Handle(svc.listVouchers))
		g.Post("/admin/vouchers", httpx.Handle(svc.createVoucher))
		g.Get("/admin/vouchers/{id}", httpx.Handle(svc.getVoucher))
		g.Put("/admin/vouchers/{id}", httpx.Handle(svc.putVoucher))
		g.Delete("/admin/vouchers/{id}", httpx.Handle(svc.deleteVoucher))

		g.Get("/admin/posts", httpx.Handle(svc.listPosts))
		g.Post("/admin/posts", httpx.Handle(svc.createPost))
		g.Get("/admin/posts/{id}", httpx.Handle(svc.getPost))
		g.Put("/admin/posts/{id}", httpx.Handle(svc.putPost))
		g.Delete("/admin/posts/{id}", httpx.Handle(svc.deletePost))
		g.Post("/admin/posts/{id}/publish", httpx.Handle(svc.publishPost))

		g.Get("/admin/post-categories", httpx.Handle(svc.listPostCategories))
		g.Post("/admin/post-categories", httpx.Handle(svc.createPostCategory))
		g.Put("/admin/post-categories/{id}", httpx.Handle(svc.putPostCategory))
		g.Delete("/admin/post-categories/{id}", httpx.Handle(svc.deletePostCategory))

		g.Post("/admin/uploads/presign", httpx.Handle(svc.presignUpload))

		g.Get("/admin/pages", httpx.Handle(svc.listPages))
		g.Put("/admin/pages/{slug}", httpx.Handle(svc.putPage))
	})
}

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func conflict(code, detail string) *httpx.Error {
	return httpx.Conflict(code, "Xung đột dữ liệu", detail)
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

func audit(ctx context.Context, tx pgx.Tx, r *http.Request, uid int64, action, entity string, id int64, after any) error {
	b, _ := json.Marshal(after)
	var ip any
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		ip = a.Addr().String()
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,$2,$3,$4,$5::jsonb,$6::inet)`,
		uid, action, entity, id, string(b), ip)
	if err != nil {
		return err
	}
	switch entity { // nội dung hiển thị ở storefront tĩnh đổi -> dựng lại site (debounce 2 phút, gộp sự kiện PENDING)
	case "post", "page", "banner", "promotion":
		return outbox.EnqueueSiteRebuild(ctx, tx, action)
	}
	return nil
}

func (s *Service) media(key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u := s.PublicBaseURL + "/" + *key
	return &u
}

func trimPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

// safeLink chấp nhận đường dẫn nội bộ ("/...") hoặc https://; chặn javascript:, //host.
func safeLink(v string) bool {
	if len(v) > 500 {
		return false
	}
	if strings.HasPrefix(v, "/") {
		return !strings.HasPrefix(v, "//")
	}
	return strings.HasPrefix(v, "https://")
}

func listLimit(r *http.Request) (limit, offset int) {
	limit, offset = 100, 0
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 && n <= 500 {
		limit = n
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("offset")); err == nil && n > 0 {
		offset = n
	}
	return
}
