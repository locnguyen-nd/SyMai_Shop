// Package receiptscan: chụp phiếu NCC → OCR bằng model AI → phiếu nhập NHÁP (B-23, O-08, BR-23).
//
// OCR không bao giờ tạo phiếu COMPLETED: phiếu nháp đi tiếp theo luồng xác nhận B-04 của inventory.
package receiptscan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/receiptscan/provider"
)

const (
	maxImages    = 5
	maxAttempts  = 3 // lần đầu + retry 2 lần (AC4)
	callTimeout  = 60 * time.Second
	matchedScore = 0.8
	maxLines     = 200
)

var (
	vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)
	reKey  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/_.\-]{0,199}$`)
)

// Fetcher tải ảnh theo key R2.
type Fetcher interface {
	Fetch(ctx context.Context, key string) (provider.Image, error)
}

// Service truy cập DB, gọi provider qua NewExtractor (thay được trong test).
type Service struct {
	pool         *pgxpool.Pool
	Fetcher      Fetcher
	NewExtractor func(provider.Config) (provider.Extractor, error)
	Now          func() time.Time
	R2           catalog.R2Config // presign upload ảnh phiếu
	wake         chan struct{}
}

// NewService tạo Service; fetcher tải ảnh từ R2.
func NewService(pool *pgxpool.Pool, f Fetcher) *Service {
	return &Service{pool: pool, Fetcher: f, NewExtractor: provider.New, Now: time.Now, R2: catalog.R2FromEnv(os.Getenv), wake: make(chan struct{}, 1)}
}

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

// ---------------------------------------------------------------- model

// Line là dòng OCR trả ra.
type Line struct {
	LineNo      int      `json:"line_no"`
	RawName     string   `json:"raw_name"`
	Barcode     *string  `json:"barcode"`
	Qty         *float64 `json:"qty"`
	UnitText    *string  `json:"unit_text"`
	UnitCost    *int64   `json:"unit_cost"`
	BatchCode   *string  `json:"batch_code"`
	ExpiryDate  *string  `json:"expiry_date"`
	ProductID   *int64   `json:"product_id"`
	ProductName *string  `json:"product_name"`
	UnitID      *int64   `json:"unit_id"`
	MatchScore  *float64 `json:"match_score"`
	Status      string   `json:"status"`
	Warnings    []string `json:"warnings"`
}

// Scan là lần chụp phiếu trả ra.
type Scan struct {
	ID         int64     `json:"id"`
	Status     string    `json:"status"`
	SupplierID *int64    `json:"supplier_id"`
	ReceiptID  *int64    `json:"receipt_id"`
	Provider   *string   `json:"provider"`
	Model      *string   `json:"model"`
	Error      *string   `json:"error"`
	ImageCount int       `json:"image_count"`
	CreatedAt  time.Time `json:"created_at"`
	Lines      []Line    `json:"lines"`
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

func (s *Service) load(ctx context.Context, db interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, id int64) (*Scan, error) {
	var sc Scan
	err := db.QueryRow(ctx, `SELECT id, status::text, supplier_id, receipt_id, provider, model, error, array_length(image_keys,1), created_at
		FROM receipt_scans WHERE id=$1`, id).Scan(&sc.ID, &sc.Status, &sc.SupplierID, &sc.ReceiptID, &sc.Provider, &sc.Model, &sc.Error, &sc.ImageCount, &sc.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("scan not found")
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT l.line_no, l.raw_name, l.barcode, l.qty::float8, l.unit_text, l.unit_cost, l.batch_code,
		to_char(l.expiry_date,'YYYY-MM-DD'), l.product_id, p.name, l.unit_id, l.match_score::float8, l.status, l.warnings
		FROM receipt_scan_lines l LEFT JOIN products p ON p.id = l.product_id WHERE l.scan_id=$1 ORDER BY l.line_no`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sc.Lines = []Line{}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.LineNo, &l.RawName, &l.Barcode, &l.Qty, &l.UnitText, &l.UnitCost, &l.BatchCode, &l.ExpiryDate,
			&l.ProductID, &l.ProductName, &l.UnitID, &l.MatchScore, &l.Status, &l.Warnings); err != nil {
			return nil, err
		}
		if l.Warnings == nil {
			l.Warnings = []string{}
		}
		sc.Lines = append(sc.Lines, l)
	}
	return &sc, rows.Err()
}

// ---------------------------------------------------------------- settings

func (s *Service) setting(ctx context.Context, key string) string {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return ""
	}
	var v string
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	return v
}

func (s *Service) enabled(ctx context.Context) bool {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key='feature_flags'`).Scan(&raw); err != nil {
		return false
	}
	var m map[string]bool
	return json.Unmarshal(raw, &m) == nil && m["ocr_receipt"]
}

func (s *Service) providerConfig(ctx context.Context) provider.Config {
	c := provider.Config{
		Provider: s.setting(ctx, "ocr_provider"), Model: s.setting(ctx, "ocr_model"),
		BaseURL: s.setting(ctx, "ocr_base_url"), APIKey: s.setting(ctx, "ocr_api_key"),
	}
	if c.Provider == "" {
		c.Provider = "gemini"
	}
	if c.Model == "" {
		c.Model = provider.DefaultModel(c.Provider)
	}
	return c
}

// ---------------------------------------------------------------- tạo scan

// Create nhận 1..5 ảnh đã upload R2, kiểm hạn mức/ngày, lưu scan PENDING (worker xử lý bất đồng bộ).
func (s *Service) Create(ctx context.Context, p auth.Principal, keys []string, supplierID *int64) (*Scan, error) {
	if !s.enabled(ctx) {
		return nil, httpx.NotFound("feature disabled")
	}
	if len(keys) < 1 || len(keys) > maxImages {
		return nil, bad("image_keys", fmt.Sprintf("must have 1..%d images", maxImages))
	}
	seen := map[string]bool{}
	for i, k := range keys {
		if !reKey.MatchString(k) || strings.Contains(k, "..") {
			return nil, bad(fmt.Sprintf("image_keys[%d]", i), "invalid key")
		}
		if seen[k] {
			return nil, bad(fmt.Sprintf("image_keys[%d]", i), "duplicate")
		}
		seen[k] = true
	}
	limit := auth.SettingInt(ctx, s.pool, "ocr_daily_limit")
	cfg := s.providerConfig(ctx)
	var id int64
	var warnQuota bool
	var used int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if supplierID != nil {
			var one int
			if err := tx.QueryRow(ctx, `SELECT 1 FROM suppliers WHERE id=$1`, *supplierID).Scan(&one); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return bad("supplier_id", "supplier not found")
				}
				return err
			}
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('ocr:quota'))`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(array_length(image_keys,1)),0)::bigint FROM receipt_scans
			WHERE created_at >= date_trunc('day', now() AT TIME ZONE 'Asia/Ho_Chi_Minh') AT TIME ZONE 'Asia/Ho_Chi_Minh'`).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(keys)) > limit {
			e := httpx.New(429, "OCR_DAILY_LIMIT", "Hết hạn mức đọc phiếu hôm nay", fmt.Sprintf("đã dùng %d/%d ảnh", used, limit))
			e.Meta = map[string]any{"used": used, "limit": limit}
			return e
		}
		if err := tx.QueryRow(ctx, `INSERT INTO receipt_scans (image_keys, supplier_id, provider, model, created_by)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`, keys, supplierID, cfg.Provider, cfg.Model, p.UserID).Scan(&id); err != nil {
			return err
		}
		after, _ := json.Marshal(map[string]any{"images": len(keys), "provider": cfg.Provider, "model": cfg.Model})
		if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after) VALUES ($1,'receipt_scan.create','receipt_scan',$2,$3::jsonb)`,
			p.UserID, id, after); err != nil {
			return err
		}
		// Cảnh báo Zalo khi vượt 80% hạn mức ngày (chỉ lúc vừa bước qua ngưỡng).
		thr := int64(math.Ceil(float64(limit) * 0.8))
		if limit > 0 && used < thr && used+int64(len(keys)) >= thr {
			warnQuota = true
			payload, _ := json.Marshal(map[string]any{"used": used + int64(len(keys)), "limit": limit})
			if _, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload) VALUES ('ocr.quota','zalo_bot',$1)`, payload); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	_ = warnQuota
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return s.load(ctx, s.pool, id)
}

// Get trả scan kèm dòng.
func (s *Service) Get(ctx context.Context, id int64) (*Scan, error) {
	if !s.enabled(ctx) {
		return nil, httpx.NotFound("feature disabled")
	}
	return s.load(ctx, s.pool, id)
}

// ---------------------------------------------------------------- worker

// Run xử lý scan PENDING cho đến khi ctx kết thúc; thức dậy khi có scan mới hoặc mỗi 5 giây.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		for {
			n, err := s.ProcessPending(ctx)
			if err != nil {
				slog.Warn("receiptscan: worker", "err", err)
				break
			}
			if n == 0 {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

// ProcessPending xử lý 1 scan PENDING (trả số scan đã xử lý: 0 hoặc 1). Scan PROCESSING quá 5 phút
// (worker chết giữa chừng) được trả về PENDING nếu còn lượt, ngược lại FAILED.
func (s *Service) ProcessPending(ctx context.Context) (int, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE receipt_scans SET status = CASE WHEN attempts >= $1 THEN 'FAILED'::scan_status ELSE 'PENDING'::scan_status END,
		error = CASE WHEN attempts >= $1 THEN 'timeout' ELSE error END
		WHERE status='PROCESSING' AND started_at < now() - interval '5 minutes'`, maxAttempts); err != nil {
		return 0, err
	}
	var id int64
	var keys []string
	var supplierID *int64
	var created int64
	var attempts int
	err := s.pool.QueryRow(ctx, `UPDATE receipt_scans SET status='PROCESSING', attempts = attempts + 1, started_at = now()
		WHERE id = (SELECT id FROM receipt_scans WHERE status='PENDING' ORDER BY id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, image_keys, supplier_id, created_by, attempts`).Scan(&id, &keys, &supplierID, &created, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	s.process(ctx, id, keys, supplierID, created, attempts)
	return 1, nil
}

func (s *Service) fail(ctx context.Context, id int64, attempts int, retry bool, msg string) {
	st := "FAILED"
	if retry && attempts < maxAttempts {
		st = "PENDING"
	}
	if _, err := s.pool.Exec(ctx, `UPDATE receipt_scans SET status=$2::scan_status, error=$3 WHERE id=$1`, id, st, msg); err != nil {
		slog.Warn("receiptscan: fail update", "scan", id, "err", err)
	}
}

func (s *Service) process(ctx context.Context, id int64, keys []string, supplierID *int64, userID int64, attempts int) {
	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	cfg := s.providerConfig(ctx)
	ex, err := s.NewExtractor(cfg)
	if err != nil {
		s.fail(ctx, id, attempts, false, "cấu hình OCR chưa đủ: "+err.Error())
		return
	}
	imgs := make([]provider.Image, 0, len(keys))
	for _, k := range keys {
		im, err := s.Fetcher.Fetch(cctx, k)
		if err != nil {
			s.fail(ctx, id, attempts, true, "không tải được ảnh")
			return
		}
		imgs = append(imgs, im)
	}
	start := time.Now()
	parsed, usage, err := ex.Extract(cctx, imgs)
	dur := int(time.Since(start).Milliseconds())
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	var tin, tout *int
	if usage.In > 0 || usage.Out > 0 {
		tin, tout = &usage.In, &usage.Out
	}
	_, _ = s.pool.Exec(ctx, `INSERT INTO ocr_calls (scan_id, provider, model, tokens_in, tokens_out, duration_ms, ok, error) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''))`,
		id, ex.Name(), ex.Model(), tin, tout, dur, err == nil, errMsg)
	if err != nil {
		s.fail(ctx, id, attempts, !errors.Is(err, provider.ErrInvalidJSON), "đọc phiếu thất bại: "+errMsg)
		return
	}
	if len(parsed.Lines) > maxLines {
		parsed.Lines = parsed.Lines[:maxLines]
	}
	if err := s.store(ctx, id, supplierID, userID, ex, parsed); err != nil {
		slog.Warn("receiptscan: store", "scan", id, "err", err)
		s.fail(ctx, id, attempts, true, "lưu kết quả thất bại")
	}
}

// store ghi dòng đã khớp + tạo phiếu nhập DRAFT trong 1 TX.
func (s *Service) store(ctx context.Context, id int64, supplierID *int64, userID int64, ex provider.Extractor, parsed provider.ParsedReceipt) error {
	raw, _ := json.Marshal(parsed)
	return s.withTx(ctx, func(tx pgx.Tx) error {
		sup := supplierID
		if sup == nil && parsed.Supplier != "" {
			var sid int64
			err := tx.QueryRow(ctx, `SELECT id FROM suppliers WHERE similarity(lower(f_unaccent(name)), lower(f_unaccent($1))) >= 0.6
				ORDER BY similarity(lower(f_unaccent(name)), lower(f_unaccent($1))) DESC LIMIT 1`, parsed.Supplier).Scan(&sid)
			if err == nil {
				sup = &sid
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		pct := auth.SettingInt(ctx, tx, "receipt_price_variance_pct")
		today := s.Now().In(vnZone)
		for i, l := range parsed.Lines {
			m, err := s.match(ctx, tx, sup, l, pct, today)
			if err != nil {
				return err
			}
			var exp any
			if m.expiry != "" {
				exp = m.expiry
			}
			if _, err := tx.Exec(ctx, `INSERT INTO receipt_scan_lines
				(scan_id, line_no, raw_name, barcode, qty, unit_text, unit_cost, batch_code, expiry_date, product_id, unit_id, match_score, status, warnings)
				VALUES ($1,$2,$3,NULLIF($4,''),$5,NULLIF($6,''),$7,NULLIF($8,''),$9::date,$10,$11,$12,$13,$14)`,
				id, i+1, l.Name, l.Barcode, l.Qty, l.Unit, m.cost, l.BatchCode, exp, m.productID, m.unitID, m.score, m.status, m.warnings); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE receipt_scans SET raw_result=$2::jsonb, supplier_id=$3, provider=$4, model=$5 WHERE id=$1`, id, raw, sup, ex.Name(), ex.Model()); err != nil {
			return err
		}
		if err := s.syncDraft(ctx, tx, id, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE receipt_scans SET status='DONE', error=NULL WHERE id=$1`, id)
		return err
	})
}
