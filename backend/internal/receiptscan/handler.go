package receiptscan

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
	"github.com/symaishop/symaishop/internal/receiptscan/provider"
)

// Mount gắn /inventory/receipt-scans* cho OWNER+STAFF (cờ ocr_receipt tắt → 404).
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner, auth.RoleStaff))
		g.With(idemPerUser(idem)).Post("/inventory/receipt-scans", httpx.Handle(svc.hCreate))
		g.Post("/inventory/receipt-scans/presign", httpx.Handle(svc.hPresign))
		g.Get("/inventory/receipt-scans/{id}", httpx.Handle(svc.hGet))
		g.Patch("/inventory/receipt-scans/{id}/lines/{line_no}", httpx.Handle(svc.hPatchLine))
	})
}

func idemPerUser(idem *idempotency.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := auth.FromContext(r.Context())
			idem.Middleware(fmt.Sprintf("receipt.scans:%d", p.UserID))(next).ServeHTTP(w, r)
		})
	}
}

func pathInt(r *http.Request, name string) (int64, error) {
	n, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || n <= 0 {
		return 0, httpx.NotFound("invalid " + name)
	}
	return n, nil
}

func (s *Service) hCreate(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	var in struct {
		ImageKeys  []string `json:"image_keys"`
		SupplierID *int64   `json:"supplier_id"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	sc, err := s.Create(r.Context(), p, in.ImageKeys, in.SupplierID)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusAccepted, sc)
	return nil
}

func (s *Service) hGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	sc, err := s.Get(r.Context(), id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, sc)
	return nil
}

type linePatch struct {
	ProductID  *int64   `json:"product_id"`
	UnitID     *int64   `json:"unit_id"`
	Qty        *float64 `json:"qty"`
	UnitCost   *int64   `json:"unit_cost"`
	BatchCode  *string  `json:"batch_code"`
	ExpiryDate *string  `json:"expiry_date"`
	Skip       *bool    `json:"skip"`
}

func (s *Service) hPatchLine(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	lineNo, err := pathInt(r, "line_no")
	if err != nil {
		return err
	}
	var in linePatch
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	sc, err := s.PatchLine(r.Context(), p, id, int(lineNo), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, sc)
	return nil
}

// PatchLine sửa/bỏ dòng OCR và đồng bộ lại phiếu nhập nháp.
func (s *Service) PatchLine(ctx context.Context, p auth.Principal, id int64, lineNo int, in linePatch) (*Scan, error) {
	if !s.enabled(ctx) {
		return nil, httpx.NotFound("feature disabled")
	}
	if in.Qty != nil && (*in.Qty <= 0 || *in.Qty > 1_000_000) {
		return nil, bad("qty", "must be 0..1000000")
	}
	if in.UnitCost != nil && (*in.UnitCost < 0 || *in.UnitCost > 10_000_000_000) {
		return nil, bad("unit_cost", "out of range")
	}
	if in.BatchCode != nil && len(strings.TrimSpace(*in.BatchCode)) > 64 {
		return nil, bad("batch_code", "too long (max 64)")
	}
	if in.ExpiryDate != nil && *in.ExpiryDate != "" {
		if _, err := time.Parse("2006-01-02", *in.ExpiryDate); err != nil {
			return nil, bad("expiry_date", "must be YYYY-MM-DD")
		}
	}
	pct := auth.SettingInt(ctx, s.pool, "receipt_price_variance_pct")
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		var supplierID *int64
		if err := tx.QueryRow(ctx, `SELECT status::text, supplier_id FROM receipt_scans WHERE id=$1 FOR UPDATE`, id).Scan(&status, &supplierID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("scan not found")
			}
			return err
		}
		if status != "DONE" {
			return httpx.Conflict("SCAN_NOT_READY", "Phiếu chưa đọc xong", "chỉ sửa được khi scan ở trạng thái DONE")
		}
		var l struct {
			product, unit *int64
			qty           *float64
			cost          *int64
			batch         *string
			exp           *string
			st            string
		}
		if err := tx.QueryRow(ctx, `SELECT product_id, unit_id, qty::float8, unit_cost, batch_code, to_char(expiry_date,'YYYY-MM-DD'), status
			FROM receipt_scan_lines WHERE scan_id=$1 AND line_no=$2 FOR UPDATE`, id, lineNo).Scan(&l.product, &l.unit, &l.qty, &l.cost, &l.batch, &l.exp, &l.st); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("line not found")
			}
			return err
		}
		if in.ProductID != nil {
			var one int
			if err := tx.QueryRow(ctx, `SELECT 1 FROM products WHERE id=$1`, *in.ProductID).Scan(&one); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return bad("product_id", "product not found")
				}
				return err
			}
			if l.product == nil || *l.product != *in.ProductID {
				l.unit = nil // đổi SP: đơn vị cũ không còn hợp lệ
			}
			l.product = in.ProductID
		}
		if in.UnitID != nil {
			l.unit = in.UnitID
		}
		if l.product != nil {
			if l.unit != nil {
				var one int
				if err := tx.QueryRow(ctx, `SELECT 1 FROM product_units WHERE id=$1 AND product_id=$2`, *l.unit, *l.product).Scan(&one); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return bad("unit_id", "unit does not belong to product")
					}
					return err
				}
			} else {
				var u int64
				if err := tx.QueryRow(ctx, `SELECT id FROM product_units WHERE product_id=$1 ORDER BY is_base DESC, id LIMIT 1`, *l.product).Scan(&u); err != nil {
					return err
				}
				l.unit = &u
			}
		} else if in.UnitID != nil {
			return bad("unit_id", "chọn sản phẩm trước")
		}
		if in.Qty != nil {
			l.qty = in.Qty
		}
		if in.UnitCost != nil {
			l.cost = in.UnitCost
		}
		if in.BatchCode != nil {
			b := strings.TrimSpace(*in.BatchCode)
			l.batch = &b
		}
		if in.ExpiryDate != nil {
			l.exp = in.ExpiryDate
		}
		switch {
		case in.Skip != nil && *in.Skip:
			l.st = "SKIPPED"
		case l.product != nil:
			l.st = "CONFIRMED"
		default:
			l.st = "UNMATCHED"
		}
		var warns []string
		if l.product != nil && l.st != "SKIPPED" && l.unit != nil {
			last, err := s.lastReceipt(ctx, tx, *l.product, supplierID)
			if err != nil {
				return err
			}
			q, c := 1.0, int64(0)
			if l.qty != nil {
				q = *l.qty
			}
			if l.cost != nil {
				c = *l.cost
			}
			warns = assess(last, *l.unit, q, c, pct)
		}
		if warns == nil {
			warns = []string{}
		}
		var exp any
		if l.exp != nil && *l.exp != "" {
			exp = *l.exp
		}
		if _, err := tx.Exec(ctx, `UPDATE receipt_scan_lines SET product_id=$3, unit_id=$4, qty=$5, unit_cost=$6, batch_code=NULLIF($7,''), expiry_date=$8::date, status=$9, warnings=$10
			WHERE scan_id=$1 AND line_no=$2`, id, lineNo, l.product, l.unit, l.qty, l.cost, deref(l.batch), exp, l.st, warns); err != nil {
			return err
		}
		return s.syncDraft(ctx, tx, id, p.UserID)
	})
	if err != nil {
		return nil, err
	}
	return s.load(ctx, s.pool, id)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ---------------------------------------------------------------- tải ảnh từ R2

// R2Fetcher tải ảnh phiếu bằng presigned GET.
type R2Fetcher struct {
	Cfg    catalog.R2Config
	Client *http.Client
}

// Fetch tải ảnh (≤ 10MB) và nhận dạng MIME theo nội dung.
func (f R2Fetcher) Fetch(ctx context.Context, key string) (provider.Image, error) {
	u, err := f.Cfg.PresignGet(key, time.Now(), 2*time.Minute)
	if err != nil {
		return provider.Image{}, err
	}
	cl := f.Client
	if cl == nil {
		cl = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return provider.Image{}, err
	}
	resp, err := cl.Do(req)
	if err != nil {
		return provider.Image{}, errors.New("fetch image failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return provider.Image{}, fmt.Errorf("fetch image: http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20+1))
	if err != nil {
		return provider.Image{}, err
	}
	if len(b) > 10<<20 {
		return provider.Image{}, errors.New("image too large")
	}
	mime := http.DetectContentType(b)
	switch mime {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return provider.Image{}, errors.New("unsupported image type")
	}
	return provider.Image{Data: b, MIME: mime}, nil
}
