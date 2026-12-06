// Package shift: mở/đóng ca, đối soát két (BR-19, O-01) và thu/chi tiền mặt trong ca (cash_entries).
//
// expected_cash = opening_cash + Σ payments CASH của ca (hoàn tiền là số âm) + cash_entries CASH IN − OUT.
// Đóng ca khóa hàng shifts FOR UPDATE nên 2 request đóng đồng thời được tuần tự hóa (request sau gặp 409).
package shift

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mã lỗi nghiệp vụ.
const (
	CodeShiftOpen   = "SHIFT_ALREADY_OPEN"
	CodeShiftClosed = "SHIFT_CLOSED"
	CodeNoOpenShift = "NO_OPEN_SHIFT"

	maxAmount     = 100_000_000_000
	maxReasonLen  = 500
	defaultLimit  = 50
	maxLimit      = 200
	uniqueViolate = "23505"
)

// Denominations là các mệnh giá VND hợp lệ khi đếm két.
var Denominations = []int64{500000, 200000, 100000, 50000, 20000, 10000, 5000, 2000, 1000}

// Service là nghiệp vụ ca.
type Service struct{ pool *pgxpool.Pool }

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func fieldErr(field, msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

// Shift là bản ghi ca trả về client.
type Shift struct {
	ID            int64            `json:"id"`
	UserID        int64            `json:"user_id"`
	OpeningCash   int64            `json:"opening_cash"`
	ClosingCash   *int64           `json:"closing_cash"`
	ExpectedCash  int64            `json:"expected_cash"` // ca đang mở: tạm tính; ca đóng: giá trị chốt
	Variance      *int64           `json:"variance"`
	VarianceReson *string          `json:"variance_reason"`
	CashCount     map[string]int64 `json:"cash_count,omitempty"`
	OpenedAt      time.Time        `json:"opened_at"`
	ClosedAt      *time.Time       `json:"closed_at"`
	Note          *string          `json:"note"`
}

// Report là báo cáo ca.
type Report struct {
	Shift
	OrderCount      int64            `json:"order_count"`
	RevenueByMethod map[string]int64 `json:"revenue_by_method"`
	CashSales       int64            `json:"cash_sales"` // Σ payments CASH (đã trừ hoàn)
	CashIn          int64            `json:"cash_in"`
	CashOut         int64            `json:"cash_out"`
}

const shiftCols = `id, user_id, opening_cash, closing_cash, expected_cash, variance, variance_reason, cash_count, opened_at, closed_at, note`

func scanShift(row pgx.Row) (Shift, error) {
	var s Shift
	var exp *int64
	var cc []byte
	if err := row.Scan(&s.ID, &s.UserID, &s.OpeningCash, &s.ClosingCash, &exp, &s.Variance, &s.VarianceReson, &cc, &s.OpenedAt, &s.ClosedAt, &s.Note); err != nil {
		return s, err
	}
	if exp != nil {
		s.ExpectedCash = *exp
	}
	if len(cc) > 0 {
		_ = json.Unmarshal(cc, &s.CashCount)
	}
	return s, nil
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// cashParts tính các thành phần expected_cash của ca.
func cashParts(ctx context.Context, q queryer, shiftID int64) (sales, in, out int64, err error) {
	if err = q.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0)::bigint FROM payments WHERE shift_id=$1 AND method='CASH'`, shiftID).Scan(&sales); err != nil {
		return
	}
	err = q.QueryRow(ctx, `SELECT COALESCE(SUM(amount) FILTER (WHERE direction='IN'),0)::bigint,
	                              COALESCE(SUM(amount) FILTER (WHERE direction='OUT'),0)::bigint
	                         FROM cash_entries WHERE shift_id=$1 AND account='CASH' AND status='POSTED'`, shiftID).Scan(&in, &out)
	return
}

// OpenInput là body POST /pos/shifts/open.
type OpenInput struct {
	OpeningCash int64   `json:"opening_cash"`
	Note        *string `json:"note"`
}

// Open mở ca cho user; đã có ca mở -> 409.
func (s *Service) Open(ctx context.Context, p auth.Principal, in OpenInput) (Shift, error) {
	if in.OpeningCash < 0 || in.OpeningCash > maxAmount {
		return Shift{}, fieldErr("opening_cash", "must be between 0 and 100000000000")
	}
	if in.Note != nil && len(*in.Note) > maxReasonLen {
		return Shift{}, fieldErr("note", "too long (max 500)")
	}
	row := s.pool.QueryRow(ctx, `INSERT INTO shifts (user_id, opening_cash, expected_cash, note) VALUES ($1,$2,$2,$3) RETURNING `+shiftCols,
		p.UserID, in.OpeningCash, in.Note)
	sh, err := scanShift(row)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == uniqueViolate {
			return Shift{}, httpx.Conflict(CodeShiftOpen, "Đã có ca đang mở", "user already has an open shift")
		}
		return Shift{}, err
	}
	return sh, nil
}

// Current trả ca đang mở của user (kèm expected_cash tạm tính); không có -> 404.
func (s *Service) Current(ctx context.Context, p auth.Principal) (Shift, error) {
	sh, err := scanShift(s.pool.QueryRow(ctx, `SELECT `+shiftCols+` FROM shifts WHERE user_id=$1 AND closed_at IS NULL`, p.UserID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Shift{}, httpx.NotFound("no open shift")
	}
	if err != nil {
		return Shift{}, err
	}
	sales, in, out, err := cashParts(ctx, s.pool, sh.ID)
	if err != nil {
		return Shift{}, err
	}
	sh.ExpectedCash = sh.OpeningCash + sales + in - out
	return sh, nil
}

// CloseInput là body POST /pos/shifts/{id}/close.
type CloseInput struct {
	ClosingCash    *int64           `json:"closing_cash"`
	CashCount      map[string]int64 `json:"cash_count"`
	VarianceReason string           `json:"variance_reason"`
	Note           *string          `json:"note"`
}

// CountTotal kiểm tra cash_count theo mệnh giá và trả tổng.
func CountTotal(cc map[string]int64) (int64, error) {
	valid := map[string]int64{}
	for _, d := range Denominations {
		valid[strconv.FormatInt(d, 10)] = d
	}
	keys := make([]string, 0, len(cc))
	for k := range cc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var total int64
	for _, k := range keys {
		d, ok := valid[k]
		if !ok {
			return 0, fieldErr("cash_count", "invalid denomination "+k)
		}
		n := cc[k]
		if n < 0 || n > 1_000_000 {
			return 0, fieldErr("cash_count", "invalid count for "+k)
		}
		total += d * n
	}
	return total, nil
}

// CloseResult là kết quả đóng ca.
type CloseResult struct {
	Shift
	Diff int64 `json:"diff"`
}

// Close đóng ca của chính user.
func (s *Service) Close(ctx context.Context, p auth.Principal, id int64, in CloseInput) (CloseResult, error) {
	var closing int64
	switch {
	case in.CashCount != nil:
		total, err := CountTotal(in.CashCount)
		if err != nil {
			return CloseResult{}, err
		}
		if in.ClosingCash != nil && *in.ClosingCash != total {
			return CloseResult{}, fieldErr("closing_cash", "does not match cash_count total")
		}
		closing = total
	case in.ClosingCash != nil:
		closing = *in.ClosingCash
	default:
		return CloseResult{}, fieldErr("closing_cash", "required")
	}
	if closing < 0 || closing > maxAmount {
		return CloseResult{}, fieldErr("closing_cash", "must be between 0 and 100000000000")
	}
	reason := strings.TrimSpace(in.VarianceReason)
	if len(reason) > maxReasonLen {
		return CloseResult{}, fieldErr("variance_reason", "too long (max 500)")
	}
	if in.Note != nil && len(*in.Note) > maxReasonLen {
		return CloseResult{}, fieldErr("note", "too long (max 500)")
	}

	var out CloseResult
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var owner int64
		var closedAt *time.Time
		var opening int64
		if err := tx.QueryRow(ctx, `SELECT user_id, closed_at, opening_cash FROM shifts WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &closedAt, &opening); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("shift not found")
			}
			return err
		}
		if owner != p.UserID {
			return httpx.Forbidden("not your shift")
		}
		if closedAt != nil {
			return httpx.Conflict(CodeShiftClosed, "Ca đã đóng", "shift is already closed")
		}
		sales, in2, out2, err := cashParts(ctx, tx, id)
		if err != nil {
			return err
		}
		expected := opening + sales + in2 - out2
		variance := closing - expected
		if variance != 0 && reason == "" {
			return fieldErr("variance_reason", "required when closing_cash differs from expected_cash")
		}
		var reasonArg, ccArg any
		if reason != "" {
			reasonArg = reason
		}
		if in.CashCount != nil {
			b, _ := json.Marshal(in.CashCount)
			ccArg = b
		}
		sh, err := scanShift(tx.QueryRow(ctx, `UPDATE shifts SET closing_cash=$2, expected_cash=$3, cash_count=$4::jsonb, variance_reason=$5,
		        closed_at=now(), note=COALESCE($6, note) WHERE id=$1 RETURNING `+shiftCols, id, closing, expected, ccArg, reasonArg, in.Note))
		if err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{"shift_id": id, "user_id": owner, "expected_cash": expected, "closing_cash": closing, "variance": variance})
		for _, ch := range []string{"zalo_bot", "sse"} {
			if _, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload) VALUES ('shift.closed',$1,$2)`, ch, payload); err != nil {
				return err
			}
		}
		out = CloseResult{Shift: sh, Diff: variance}
		return nil
	})
	return out, err
}

// Report trả báo cáo ca. STAFF chỉ xem ca của mình.
func (s *Service) Report(ctx context.Context, p auth.Principal, id int64) (Report, error) {
	sh, err := scanShift(s.pool.QueryRow(ctx, `SELECT `+shiftCols+` FROM shifts WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Report{}, httpx.NotFound("shift not found")
	}
	if err != nil {
		return Report{}, err
	}
	if p.Role != auth.RoleOwner && sh.UserID != p.UserID {
		return Report{}, httpx.Forbidden("not your shift")
	}
	r := Report{Shift: sh, RevenueByMethod: map[string]int64{}}
	rows, err := s.pool.Query(ctx, `SELECT method::text, COALESCE(SUM(amount),0)::bigint FROM payments WHERE shift_id=$1 GROUP BY method`, id)
	if err != nil {
		return r, err
	}
	for rows.Next() {
		var m string
		var v int64
		if err := rows.Scan(&m, &v); err != nil {
			rows.Close()
			return r, err
		}
		r.RevenueByMethod[m] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return r, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM orders WHERE shift_id=$1 AND status <> 'CANCELLED'`, id).Scan(&r.OrderCount); err != nil {
		return r, err
	}
	r.CashSales, r.CashIn, r.CashOut, err = cashParts(ctx, s.pool, id)
	if err != nil {
		return r, err
	}
	if sh.ClosedAt == nil {
		r.ExpectedCash = sh.OpeningCash + r.CashSales + r.CashIn - r.CashOut
	}
	return r, nil
}

// List liệt kê ca (mới nhất trước). STAFF chỉ thấy ca của mình; OWNER lọc theo user_id tùy chọn.
func (s *Service) List(ctx context.Context, p auth.Principal, userID *int64, onlyVariance bool, limit int) ([]Shift, error) {
	var filter *int64
	if p.Role != auth.RoleOwner {
		filter = &p.UserID
	} else {
		filter = userID
	}
	rows, err := s.pool.Query(ctx, `SELECT `+shiftCols+` FROM shifts
	    WHERE ($1::bigint IS NULL OR user_id=$1) AND (NOT $2 OR COALESCE(variance,0) <> 0)
	    ORDER BY id DESC LIMIT $3`, filter, onlyVariance, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Shift{}
	for rows.Next() {
		sh, err := scanShift(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, sh)
	}
	return items, rows.Err()
}

// CashEntryInput là body POST /cash-entries.
type CashEntryInput struct {
	Direction  string `json:"direction"`
	CategoryID int    `json:"category_id"`
	Amount     int64  `json:"amount"`
	Account    string `json:"account"`
	Note       string `json:"note"`
}

// CashEntry là phiếu thu/chi trả về.
type CashEntry struct {
	ID         int64     `json:"id"`
	Direction  string    `json:"direction"`
	CategoryID int       `json:"category_id"`
	Amount     int64     `json:"amount"`
	Account    string    `json:"account"`
	Status     string    `json:"status"`
	Note       *string   `json:"note"`
	ShiftID    *int64    `json:"shift_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// CreateEntry ghi thu/chi. Tiền mặt gắn vào ca đang mở của user (không có -> 409); khóa ca FOR UPDATE
// để không ghi vào ca đang/đã đóng. OUT bắt buộc có lý do (note).
func (s *Service) CreateEntry(ctx context.Context, p auth.Principal, in CashEntryInput) (CashEntry, error) {
	if in.Direction != "IN" && in.Direction != "OUT" {
		return CashEntry{}, fieldErr("direction", "must be IN or OUT")
	}
	if in.Account != "CASH" && in.Account != "BANK" {
		return CashEntry{}, fieldErr("account", "must be CASH or BANK")
	}
	if in.Amount <= 0 || in.Amount > maxAmount {
		return CashEntry{}, fieldErr("amount", "must be between 1 and 100000000000")
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > maxReasonLen {
		return CashEntry{}, fieldErr("note", "too long (max 500)")
	}
	if in.Direction == "OUT" && note == "" {
		return CashEntry{}, fieldErr("note", "reason required for OUT")
	}
	if in.Account == "BANK" && p.Role != auth.RoleOwner {
		return CashEntry{}, httpx.Forbidden("only OWNER can record bank entries")
	}
	var noteArg any
	if note != "" {
		noteArg = note
	}
	var e CashEntry
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var catDir string
		var active bool
		if err := tx.QueryRow(ctx, `SELECT direction::text, is_active FROM cash_categories WHERE id=$1`, in.CategoryID).Scan(&catDir, &active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fieldErr("category_id", "category not found")
			}
			return err
		}
		if !active || catDir != in.Direction {
			return fieldErr("category_id", "category inactive or direction mismatch")
		}
		var shiftID *int64
		if in.Account == "CASH" {
			var id int64
			if err := tx.QueryRow(ctx, `SELECT id FROM shifts WHERE user_id=$1 AND closed_at IS NULL FOR UPDATE`, p.UserID).Scan(&id); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return httpx.Conflict(CodeNoOpenShift, "Chưa mở ca", "open a shift before recording cash entries")
				}
				return err
			}
			shiftID = &id
		}
		return tx.QueryRow(ctx, `INSERT INTO cash_entries (direction, category_id, amount, account, note, shift_id, created_by)
		    VALUES ($1::cash_direction,$2,$3,$4::cash_account,$5,$6,$7)
		    RETURNING id, direction::text, category_id, amount, account::text, status, note, shift_id, created_at`,
			in.Direction, in.CategoryID, in.Amount, in.Account, noteArg, shiftID, p.UserID).
			Scan(&e.ID, &e.Direction, &e.CategoryID, &e.Amount, &e.Account, &e.Status, &e.Note, &e.ShiftID, &e.CreatedAt)
	})
	return e, err
}

// ListEntries liệt kê phiếu theo ca. STAFF chỉ ca của mình.
func (s *Service) ListEntries(ctx context.Context, p auth.Principal, shiftID int64) ([]CashEntry, error) {
	var owner int64
	if err := s.pool.QueryRow(ctx, `SELECT user_id FROM shifts WHERE id=$1`, shiftID).Scan(&owner); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("shift not found")
		}
		return nil, err
	}
	if p.Role != auth.RoleOwner && owner != p.UserID {
		return nil, httpx.Forbidden("not your shift")
	}
	rows, err := s.pool.Query(ctx, `SELECT id, direction::text, category_id, amount, account::text, status, note, shift_id, created_at
	    FROM cash_entries WHERE shift_id=$1 ORDER BY id`, shiftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []CashEntry{}
	for rows.Next() {
		var e CashEntry
		if err := rows.Scan(&e.ID, &e.Direction, &e.CategoryID, &e.Amount, &e.Account, &e.Status, &e.Note, &e.ShiftID, &e.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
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
