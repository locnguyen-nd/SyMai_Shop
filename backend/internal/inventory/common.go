// Package inventory: phiếu nhập, lô/HSD, cảnh báo tồn/cận date, điều chỉnh/kiểm kê theo lô.
//
// Quy tắc khóa (mọi thao tác ghi kho nằm trong 1 TX):
//  1. khóa product_stock theo product_id tăng dần (điểm khóa chính cho mỗi sản phẩm);
//  2. khóa stock_batches theo (product_id, expiry_date NULLS LAST, id);
//  3. mỗi thay đổi qty_on_hand của lô đều có đúng 1 dòng stock_movements cùng TX.
package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	warehouseID  = 1 // kho duy nhất (MAIN) ở phase 1
	noLot        = "NOLOT"
	dateLayout   = "2006-01-02"
	maxItems     = 200
	maxQty       = 1_000_000
	maxUnitCost  = 10_000_000_000 // 10 tỷ VND / đơn vị nhập
	maxBatchCode = 64
)

// vnZone: Việt Nam không có DST nên dùng múi cố định UTC+7 (không phụ thuộc tzdata của image).
var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Service chứa nghiệp vụ kho.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, now: time.Now}
}

// Today là ngày hiện tại theo giờ Việt Nam, dạng DATE (UTC 00:00) để so sánh với cột date.
func (s *Service) Today() time.Time {
	n := s.now().In(vnZone)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func canSeeCost(r auth.Role) bool { return r == auth.RoleOwner || r == auth.RoleManager }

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

func fieldErr(field, msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func fmtDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(dateLayout)
	return &s
}

func parseDate(field string, s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	t, err := time.Parse(dateLayout, strings.TrimSpace(*s))
	if err != nil {
		return nil, fieldErr(field, "must be a date YYYY-MM-DD")
	}
	return &t, nil
}

func normBatchCode(field, code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return noLot, nil
	}
	if len(code) > maxBatchCode {
		return "", fieldErr(field, "too long (max 64)")
	}
	return code, nil
}

// checkExpiry áp dụng quy tắc HSD: track_expiry=true bắt buộc có HSD; HSD < hôm nay (giờ VN) bị từ chối
// trừ khi allowPast (đã kiểm quyền ở handler). Sản phẩm không theo dõi HSD luôn lưu expiry = NULL.
func checkExpiry(field string, track bool, exp *time.Time, today time.Time, allowPast bool) (*time.Time, error) {
	if !track {
		return nil, nil
	}
	if exp == nil {
		return nil, fieldErr(field, "expiry_date is required for products with track_expiry")
	}
	if exp.Before(today) && !allowPast {
		return nil, fieldErr(field, "expiry_date is in the past")
	}
	return exp, nil
}

// roundDiv chia làm tròn half-up cho số không âm.
func roundDiv(n, d int64) int64 { return (2*n + d) / (2 * d) }

// nextCode sinh mã chứng từ <prefix><yyMMdd><NNNN> an toàn đồng thời (advisory lock theo prefix+ngày).
// table/col là hằng nội bộ, không nhận từ client.
func nextCode(ctx context.Context, tx pgx.Tx, table, prefix string, now time.Time) (string, error) {
	day := prefix + now.In(vnZone).Format("060102")
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "code:"+day); err != nil {
		return "", err
	}
	var n int
	q := fmt.Sprintf(`SELECT COALESCE(MAX(substring(code from %d)::int), 0) + 1 FROM %s WHERE code LIKE $1 AND code ~ $2`,
		len(day)+1, table)
	if err := tx.QueryRow(ctx, q, day+"%", "^"+day+`\d+$`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", day, n), nil
}

// lockProductStock đảm bảo có dòng product_stock rồi khóa theo product_id tăng dần.
func lockProductStock(ctx context.Context, tx pgx.Tx, productIDs []int64) error {
	ids := uniqSorted(productIDs)
	if len(ids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO product_stock (product_id, warehouse_id) SELECT unnest($1::bigint[]), $2 ON CONFLICT DO NOTHING`,
		ids, warehouseID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx,
		`SELECT product_id FROM product_stock WHERE warehouse_id=$2 AND product_id = ANY($1) ORDER BY product_id FOR UPDATE`,
		ids, warehouseID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() { // đọc hết để mọi dòng đều bị khóa
	}
	return rows.Err()
}

func uniqSorted(in []int64) []int64 {
	out := append([]int64(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	w := 0
	for i, v := range out {
		if i == 0 || v != out[i-1] {
			out[w] = v
			w++
		}
	}
	return out[:w]
}

func notFoundOr(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound(what + " not found")
	}
	return err
}
