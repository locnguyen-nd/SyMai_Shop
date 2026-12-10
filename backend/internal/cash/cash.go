// Package cash: sổ quỹ thu chi ngoài bán hàng, chi định kỳ và báo cáo lãi thực (B-25, O-13, BR-19/21). Chỉ OWNER.
//
// Trả NCC (supplier_payments) có trong sổ quỹ nhưng KHÔNG tính vào chi phí/lãi thực (giá vốn đã nằm ở lãi gộp theo lô).
package cash

import (
	"context"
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
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

const (
	maxAmount = 100_000_000_000
	maxNote   = 500
	dateFmt   = "2006-01-02"
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// Service truy cập DB.
type Service struct{ pool *pgxpool.Pool }

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

// Mount gắn /cash/* và /reports/cashbook, /reports/net-profit (OWNER).
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm), auth.RequireRole(auth.RoleOwner))
		g.Get("/cash/categories", httpx.Handle(svc.hListCategories))
		g.Post("/cash/categories", httpx.Handle(svc.hCreateCategory))
		g.Patch("/cash/categories/{id}", httpx.Handle(svc.hPatchCategory))
		g.Delete("/cash/categories/{id}", httpx.Handle(svc.hDeleteCategory))
		g.Get("/cash/entries", httpx.Handle(svc.hListEntries))
		g.With(idemPerUser(idem)).Post("/cash/entries", httpx.Handle(svc.hCreateEntry))
		g.Post("/cash/entries/{id}/confirm", httpx.Handle(svc.hConfirm))
		g.Post("/cash/entries/{id}/cancel", httpx.Handle(svc.hCancel))
		g.Get("/cash/recurring", httpx.Handle(svc.hListRecurring))
		g.Post("/cash/recurring", httpx.Handle(svc.hCreateRecurring))
		g.Patch("/cash/recurring/{id}", httpx.Handle(svc.hPatchRecurring))
		g.Get("/reports/cashbook", httpx.Handle(svc.hCashbook))
		g.Get("/reports/net-profit", httpx.Handle(svc.hNetProfit))
	})
}

func idemPerUser(idem *idempotency.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := auth.FromContext(r.Context())
			idem.Middleware(fmt.Sprintf("cash.entries:%d", p.UserID))(next).ServeHTTP(w, r)
		})
	}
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

func clientIP(r *http.Request) *netip.Addr {
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		ip := a.Addr()
		return &ip
	}
	return nil
}

// ---------------------------------------------------------------- categories

// Category là danh mục thu/chi.
type Category struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Direction string `json:"direction"`
	Kind      string `json:"kind"`
	IsOpex    bool   `json:"is_opex"`
	IsActive  bool   `json:"is_active"`
}

func (s *Service) hListCategories(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.pool.Query(r.Context(), `SELECT id, name, direction::text, kind, is_opex, is_active FROM cash_categories ORDER BY direction, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Direction, &c.Kind, &c.IsOpex, &c.IsActive); err != nil {
			return err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) hCreateCategory(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name      string `json:"name"`
		Direction string `json:"direction"`
		Kind      string `json:"kind"`
		IsOpex    *bool  `json:"is_opex"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		return bad("name", "required, max 100")
	}
	if in.Direction != "IN" && in.Direction != "OUT" {
		return bad("direction", "must be IN or OUT")
	}
	if in.Kind != "RECURRING" && in.Kind != "VARIABLE" {
		return bad("kind", "must be RECURRING or VARIABLE")
	}
	opex := true
	if in.IsOpex != nil {
		opex = *in.IsOpex
	}
	var c Category
	err := s.pool.QueryRow(r.Context(),
		`INSERT INTO cash_categories(name, direction, kind, is_opex) VALUES ($1,$2::cash_direction,$3,$4)
		 ON CONFLICT (name) DO NOTHING RETURNING id, name, direction::text, kind, is_opex, is_active`,
		in.Name, in.Direction, in.Kind, opex).Scan(&c.ID, &c.Name, &c.Direction, &c.Kind, &c.IsOpex, &c.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Conflict(httpx.CodeConflict, "Danh mục đã tồn tại", "category name already exists")
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, c)
	return nil
}

// ---------------------------------------------------------------- entries

// Entry là phiếu thu/chi.
type Entry struct {
	ID          int64     `json:"id"`
	EntryDate   string    `json:"entry_date"`
	Direction   string    `json:"direction"`
	CategoryID  int       `json:"category_id"`
	Amount      int64     `json:"amount"`
	Account     string    `json:"account"`
	Status      string    `json:"status"`
	Note        *string   `json:"note"`
	RecurringID *int      `json:"recurring_id"`
	ShiftID     *int64    `json:"shift_id"`
	CreatedAt   time.Time `json:"created_at"`
}

const entryCols = `id, entry_date, direction::text, category_id, amount, account::text, status, note, recurring_id, shift_id, created_at`

type scanner interface{ Scan(dest ...any) error }

func scanEntry(row scanner) (Entry, error) {
	var e Entry
	var d time.Time
	if err := row.Scan(&e.ID, &d, &e.Direction, &e.CategoryID, &e.Amount, &e.Account, &e.Status, &e.Note, &e.RecurringID, &e.ShiftID, &e.CreatedAt); err != nil {
		return e, err
	}
	e.EntryDate = d.Format(dateFmt)
	return e, nil
}

func parseDate(field, v string) (time.Time, error) {
	t, err := time.ParseInLocation(dateFmt, v, vnZone)
	if err != nil {
		return t, bad(field, "must be YYYY-MM-DD")
	}
	return t, nil
}

func (s *Service) hListEntries(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1))
	}
	if v := q.Get("from"); v != "" {
		t, err := parseDate("from", v)
		if err != nil {
			return err
		}
		add("entry_date >= ?", t)
	}
	if v := q.Get("to"); v != "" {
		t, err := parseDate("to", v)
		if err != nil {
			return err
		}
		add("entry_date <= ?", t)
	}
	if v := q.Get("status"); v != "" {
		if v != "POSTED" && v != "PENDING" && v != "CANCELLED" {
			return bad("status", "must be POSTED, PENDING or CANCELLED")
		}
		add("status = ?", v)
	}
	// Phân trang (limit/cursor tùy chọn): cursor = id phiếu cuối trang trước, thứ tự (entry_date, id) giảm dần.
	// Không gửi limit/cursor → mảng tối đa 500 phiếu như cũ.
	pg, err := httpx.ParsePage(q, 500, 200)
	if err != nil {
		return err
	}
	fetch := 500
	if pg.Paged {
		fetch = pg.Limit + 1
		if pg.After > 0 {
			args = append(args, pg.After)
			where = append(where, "(entry_date, id) < (SELECT a.entry_date, a.id FROM cash_entries a WHERE a.id = $"+strconv.Itoa(len(args))+")")
		}
	}
	rows, err := s.pool.Query(r.Context(), `SELECT `+entryCols+` FROM cash_entries WHERE `+strings.Join(where, " AND ")+` ORDER BY entry_date DESC, id DESC LIMIT `+strconv.Itoa(fetch), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !pg.Paged {
		httpx.WriteJSON(w, http.StatusOK, out)
		return nil
	}
	keep, next := pg.Trim(len(out), func(i int) int64 { return out[i].ID })
	httpx.WritePage(w, out[:keep], next)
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

func audit(ctx context.Context, tx pgx.Tx, uid int64, action string, id int64, before, after string, ip *netip.Addr) error {
	var b, a any
	if before != "" {
		b = before
	}
	if after != "" {
		a = after
	}
	var ipArg any
	if ip != nil {
		ipArg = ip.String()
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, before, after, ip) VALUES ($1,$2,'cash_entry',$3,$4::jsonb,$5::jsonb,$6::inet)`,
		uid, action, id, b, a, ipArg)
	return err
}

func (s *Service) hCreateEntry(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in struct {
		EntryDate  string `json:"entry_date"`
		Direction  string `json:"direction"`
		CategoryID int    `json:"category_id"`
		Amount     int64  `json:"amount"`
		Account    string `json:"account"`
		Note       string `json:"note"`
		Attachment string `json:"attachment_key"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Direction != "IN" && in.Direction != "OUT" {
		return bad("direction", "must be IN or OUT")
	}
	if in.Account != "CASH" && in.Account != "BANK" {
		return bad("account", "must be CASH or BANK")
	}
	if in.Amount <= 0 || in.Amount > maxAmount {
		return bad("amount", "must be between 1 and 100000000000")
	}
	if len(in.Note) > maxNote {
		return bad("note", "too long (max 500)")
	}
	date := time.Now().In(vnZone)
	if in.EntryDate != "" {
		t, err := parseDate("entry_date", in.EntryDate)
		if err != nil {
			return err
		}
		date = t
	}
	var noteArg, attArg any
	if n := strings.TrimSpace(in.Note); n != "" {
		noteArg = n
	}
	if in.Attachment != "" {
		attArg = in.Attachment
	}
	var e Entry
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var dir string
		var active bool
		if err := tx.QueryRow(r.Context(), `SELECT direction::text, is_active FROM cash_categories WHERE id=$1`, in.CategoryID).Scan(&dir, &active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return bad("category_id", "category not found")
			}
			return err
		}
		if !active || dir != in.Direction {
			return bad("category_id", "category inactive or direction mismatch")
		}
		var shiftID *int64
		if in.Account == "CASH" { // chi tiền mặt trong ca → trừ vào expected_cash của ca đang mở của người ghi
			var id int64
			err := tx.QueryRow(r.Context(), `SELECT id FROM shifts WHERE user_id=$1 AND closed_at IS NULL FOR UPDATE`, p.UserID).Scan(&id)
			if err == nil {
				shiftID = &id
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		row := tx.QueryRow(r.Context(), `INSERT INTO cash_entries (entry_date, direction, category_id, amount, account, note, shift_id, attachment_key, created_by)
		    VALUES ($1,$2::cash_direction,$3,$4,$5::cash_account,$6,$7,$8,$9) RETURNING `+entryCols,
			date, in.Direction, in.CategoryID, in.Amount, in.Account, noteArg, shiftID, attArg, p.UserID)
		var err error
		e, err = scanEntry(row)
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, e)
	return nil
}

func (s *Service) hConfirm(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Amount int64  `json:"amount"`
		Note   string `json:"note"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Amount <= 0 || in.Amount > maxAmount {
		return bad("amount", "must be between 1 and 100000000000")
	}
	if len(in.Note) > maxNote {
		return bad("note", "too long (max 500)")
	}
	var e Entry
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var status, acct string
		var oldAmt int64
		if err := tx.QueryRow(r.Context(), `SELECT status, amount, account::text FROM cash_entries WHERE id=$1 FOR UPDATE`, id).Scan(&status, &oldAmt, &acct); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("entry not found")
			}
			return err
		}
		if status != "PENDING" {
			return httpx.Conflict(httpx.CodeConflict, "Phiếu không ở trạng thái chờ", "only PENDING entries can be confirmed")
		}
		var shiftID *int64
		if acct == "CASH" {
			var sid int64
			if err := tx.QueryRow(r.Context(), `SELECT id FROM shifts WHERE user_id=$1 AND closed_at IS NULL FOR UPDATE`, p.UserID).Scan(&sid); err == nil {
				shiftID = &sid
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var noteArg any
		if n := strings.TrimSpace(in.Note); n != "" {
			noteArg = n
		}
		row := tx.QueryRow(r.Context(), `UPDATE cash_entries SET status='POSTED', amount=$2, note=COALESCE($3, note), shift_id=$4 WHERE id=$1 RETURNING `+entryCols, id, in.Amount, noteArg, shiftID)
		var err error
		if e, err = scanEntry(row); err != nil {
			return err
		}
		return audit(r.Context(), tx, p.UserID, "cash.confirm", id, fmt.Sprintf(`{"amount":%d}`, oldAmt), fmt.Sprintf(`{"amount":%d}`, in.Amount), clientIP(r))
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, e)
	return nil
}

// hCancel hủy phiếu (POSTED hoặc PENDING) — không sửa/xóa, chỉ đổi trạng thái và ghi audit (AC6).
func (s *Service) hCancel(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var e Entry
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var status string
		var amt int64
		if err := tx.QueryRow(r.Context(), `SELECT status, amount FROM cash_entries WHERE id=$1 FOR UPDATE`, id).Scan(&status, &amt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("entry not found")
			}
			return err
		}
		if status == "CANCELLED" {
			return httpx.Conflict(httpx.CodeConflict, "Phiếu đã hủy", "entry already cancelled")
		}
		var err error
		if e, err = scanEntry(tx.QueryRow(r.Context(), `UPDATE cash_entries SET status='CANCELLED' WHERE id=$1 RETURNING `+entryCols, id)); err != nil {
			return err
		}
		return audit(r.Context(), tx, p.UserID, "cash.cancel", id, fmt.Sprintf(`{"status":%q,"amount":%d}`, status, amt), `{"status":"CANCELLED"}`, clientIP(r))
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, e)
	return nil
}

// ---------------------------------------------------------------- recurring

// Recurring là chi phí định kỳ.
type Recurring struct {
	ID          int    `json:"id"`
	CategoryID  int    `json:"category_id"`
	Name        string `json:"name"`
	Amount      int64  `json:"amount"`
	Account     string `json:"account"`
	Frequency   string `json:"frequency"`
	DayOfMonth  *int   `json:"day_of_month"`
	Weekday     *int   `json:"weekday"`
	AutoPost    bool   `json:"auto_post"`
	NextRunDate string `json:"next_run_date"`
	IsActive    bool   `json:"is_active"`
}

const recCols = `id, category_id, name, amount, account::text, frequency, day_of_month, weekday, auto_post, next_run_date, is_active`

func scanRec(row scanner) (Recurring, error) {
	var x Recurring
	var d time.Time
	var dom, wd *int16
	if err := row.Scan(&x.ID, &x.CategoryID, &x.Name, &x.Amount, &x.Account, &x.Frequency, &dom, &wd, &x.AutoPost, &d, &x.IsActive); err != nil {
		return x, err
	}
	if dom != nil {
		v := int(*dom)
		x.DayOfMonth = &v
	}
	if wd != nil {
		v := int(*wd)
		x.Weekday = &v
	}
	x.NextRunDate = d.Format(dateFmt)
	return x, nil
}

func (s *Service) hListRecurring(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.pool.Query(r.Context(), `SELECT `+recCols+` FROM recurring_expenses ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Recurring{}
	for rows.Next() {
		x, err := scanRec(rows)
		if err != nil {
			return err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

type recInput struct {
	CategoryID int    `json:"category_id"`
	Name       string `json:"name"`
	Amount     int64  `json:"amount"`
	Account    string `json:"account"`
	Frequency  string `json:"frequency"`
	DayOfMonth *int   `json:"day_of_month"`
	Weekday    *int   `json:"weekday"`
	AutoPost   *bool  `json:"auto_post"`
	IsActive   *bool  `json:"is_active"`
}

func validateRec(in *recInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 {
		return bad("name", "required, max 100")
	}
	if in.Amount <= 0 || in.Amount > maxAmount {
		return bad("amount", "must be between 1 and 100000000000")
	}
	if in.Account == "" {
		in.Account = "BANK"
	}
	if in.Account != "CASH" && in.Account != "BANK" {
		return bad("account", "must be CASH or BANK")
	}
	switch in.Frequency {
	case "MONTHLY":
		if in.DayOfMonth == nil || *in.DayOfMonth < 1 || *in.DayOfMonth > 28 {
			return bad("day_of_month", "required 1..28 for MONTHLY")
		}
		in.Weekday = nil
	case "WEEKLY":
		if in.Weekday == nil || *in.Weekday < 0 || *in.Weekday > 6 {
			return bad("weekday", "required 0..6 for WEEKLY")
		}
		in.DayOfMonth = nil
	default:
		return bad("frequency", "must be MONTHLY or WEEKLY")
	}
	return nil
}

// firstRun là ngày chạy đầu tiên >= from.
func firstRun(freq string, dom, wd *int, from time.Time) time.Time {
	d := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	if freq == "WEEKLY" {
		for int(d.Weekday()) != *wd {
			d = d.AddDate(0, 0, 1)
		}
		return d
	}
	c := time.Date(d.Year(), d.Month(), *dom, 0, 0, 0, 0, time.UTC)
	if c.Before(d) {
		c = time.Date(d.Year(), d.Month()+1, *dom, 0, 0, 0, 0, time.UTC)
	}
	return c
}

func nextRun(freq string, cur time.Time, dom *int) time.Time {
	if freq == "WEEKLY" {
		return cur.AddDate(0, 0, 7)
	}
	return time.Date(cur.Year(), cur.Month()+1, *dom, 0, 0, 0, 0, time.UTC)
}

func (s *Service) checkCategory(ctx context.Context, tx pgx.Tx, id int) error {
	var dir string
	var active bool
	if err := tx.QueryRow(ctx, `SELECT direction::text, is_active FROM cash_categories WHERE id=$1`, id).Scan(&dir, &active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return bad("category_id", "category not found")
		}
		return err
	}
	if !active || dir != "OUT" {
		return bad("category_id", "must be an active OUT category")
	}
	return nil
}

func (s *Service) hCreateRecurring(w http.ResponseWriter, r *http.Request) error {
	var in recInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := validateRec(&in); err != nil {
		return err
	}
	auto := false
	if in.AutoPost != nil {
		auto = *in.AutoPost
	}
	today := time.Now().In(vnZone)
	next := firstRun(in.Frequency, in.DayOfMonth, in.Weekday, today)
	var x Recurring
	err := s.withTx(r.Context(), func(tx pgx.Tx) error {
		if err := s.checkCategory(r.Context(), tx, in.CategoryID); err != nil {
			return err
		}
		var err error
		x, err = scanRec(tx.QueryRow(r.Context(), `INSERT INTO recurring_expenses (category_id, name, amount, account, frequency, day_of_month, weekday, auto_post, next_run_date)
		    VALUES ($1,$2,$3,$4::cash_account,$5,$6,$7,$8,$9) RETURNING `+recCols,
			in.CategoryID, in.Name, in.Amount, in.Account, in.Frequency, in.DayOfMonth, in.Weekday, auto, next))
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, x)
	return nil
}

func (s *Service) hPatchRecurring(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in recInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := validateRec(&in); err != nil {
		return err
	}
	var x Recurring
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		cur, err := scanRec(tx.QueryRow(r.Context(), `SELECT `+recCols+` FROM recurring_expenses WHERE id=$1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("recurring expense not found")
		}
		if err != nil {
			return err
		}
		if err := s.checkCategory(r.Context(), tx, in.CategoryID); err != nil {
			return err
		}
		auto, active := cur.AutoPost, cur.IsActive
		if in.AutoPost != nil {
			auto = *in.AutoPost
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		next, _ := time.Parse(dateFmt, cur.NextRunDate)
		if cur.Frequency != in.Frequency || !sameInt(cur.DayOfMonth, in.DayOfMonth) || !sameInt(cur.Weekday, in.Weekday) {
			next = firstRun(in.Frequency, in.DayOfMonth, in.Weekday, time.Now().In(vnZone))
		}
		x, err = scanRec(tx.QueryRow(r.Context(), `UPDATE recurring_expenses SET category_id=$2, name=$3, amount=$4, account=$5::cash_account, frequency=$6,
		    day_of_month=$7, weekday=$8, auto_post=$9, is_active=$10, next_run_date=$11 WHERE id=$1 RETURNING `+recCols,
			id, in.CategoryID, in.Name, in.Amount, in.Account, in.Frequency, in.DayOfMonth, in.Weekday, auto, active, next))
		return err
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, x)
	return nil
}

func sameInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// RunRecurring sinh phiếu cho mọi chi định kỳ tới hạn (next_run_date <= today), sinh bù các ngày bỏ lỡ.
// Idempotent: UNIQUE (recurring_id, entry_date) + ON CONFLICT DO NOTHING; mỗi khoản khóa FOR UPDATE SKIP LOCKED.
// Trả số phiếu mới tạo.
func (s *Service) RunRecurring(ctx context.Context, today time.Time) (int, error) {
	t := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	rows, err := s.pool.Query(ctx, `SELECT id FROM recurring_expenses WHERE is_active AND next_run_date <= $1 ORDER BY id`, t)
	if err != nil {
		return 0, err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	created := 0
	for _, id := range ids {
		err := s.withTx(ctx, func(tx pgx.Tx) error {
			x, err := scanRec(tx.QueryRow(ctx, `SELECT `+recCols+` FROM recurring_expenses WHERE id=$1 AND is_active AND next_run_date <= $2 FOR UPDATE SKIP LOCKED`, id, t))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			status := "PENDING"
			if x.AutoPost {
				status = "POSTED"
			}
			d, _ := time.Parse(dateFmt, x.NextRunDate)
			for !d.After(t) {
				tag, err := tx.Exec(ctx, `INSERT INTO cash_entries (entry_date, direction, category_id, amount, account, status, note, recurring_id)
				    VALUES ($1,'OUT',$2,$3,$4::cash_account,$5,$6,$7) ON CONFLICT (recurring_id, entry_date) DO NOTHING`,
					d, x.CategoryID, x.Amount, x.Account, status, x.Name, x.ID)
				if err != nil {
					return err
				}
				created += int(tag.RowsAffected())
				d = nextRun(x.Frequency, d, x.DayOfMonth)
			}
			_, err = tx.Exec(ctx, `UPDATE recurring_expenses SET next_run_date=$2 WHERE id=$1`, id, d)
			return err
		})
		if err != nil {
			return created, err
		}
	}
	return created, nil
}

// RunDaily chạy RunRecurring ngay khi khởi động (sinh bù) rồi mỗi ngày lúc 06:00 giờ VN tới khi ctx hủy.
func (s *Service) RunDaily(ctx context.Context, now func() time.Time, onErr func(error), onDone func(int)) {
	run := func() {
		n, err := s.RunRecurring(ctx, now().In(vnZone))
		if err != nil && ctx.Err() == nil && onErr != nil {
			onErr(err)
		}
		if n > 0 && onDone != nil {
			onDone(n)
		}
	}
	run()
	for {
		n := now().In(vnZone)
		next := time.Date(n.Year(), n.Month(), n.Day(), 6, 0, 0, 0, vnZone)
		if !next.After(n) {
			next = next.AddDate(0, 0, 1)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(n)):
			run()
		}
	}
}

// ---------------------------------------------------------------- reports

// AccountBalance là số dư một tài khoản trong kỳ.
type AccountBalance struct {
	Account string `json:"account"`
	Opening int64  `json:"opening"`
	In      int64  `json:"total_in"`
	Out     int64  `json:"total_out"`
	Closing int64  `json:"closing"`
}

// SourceTotal là tổng thu/chi theo nguồn.
type SourceTotal struct {
	Source string `json:"source"`
	In     int64  `json:"total_in"`
	Out    int64  `json:"total_out"`
}

func (s *Service) hCashbook(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	from, err := parseDate("from", q.Get("from"))
	if err != nil {
		return err
	}
	to, err := parseDate("to", q.Get("to"))
	if err != nil {
		return err
	}
	if to.Before(from) {
		return bad("to", "must not be before from")
	}
	if to.Sub(from) > 366*24*time.Hour {
		return bad("to", "range too long (max 366 days)")
	}
	acct := q.Get("account")
	if acct != "" && acct != "CASH" && acct != "BANK" {
		return bad("account", "must be CASH or BANK")
	}
	end := to.AddDate(0, 0, 1)
	var filter any
	if acct != "" {
		filter = acct
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT account::text,
		  COALESCE(SUM(CASE WHEN direction='IN' THEN amount ELSE -amount END) FILTER (WHERE at < $1),0)::bigint,
		  COALESCE(SUM(amount) FILTER (WHERE at >= $1 AND at < $2 AND direction='IN'),0)::bigint,
		  COALESCE(SUM(amount) FILTER (WHERE at >= $1 AND at < $2 AND direction='OUT'),0)::bigint
		FROM v_cashbook WHERE at < $2 AND ($3::text IS NULL OR account::text = $3) GROUP BY account ORDER BY account`, from, end, filter)
	if err != nil {
		return err
	}
	accounts := []AccountBalance{}
	for rows.Next() {
		var a AccountBalance
		if err := rows.Scan(&a.Account, &a.Opening, &a.In, &a.Out); err != nil {
			rows.Close()
			return err
		}
		a.Closing = a.Opening + a.In - a.Out
		accounts = append(accounts, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	srows, err := s.pool.Query(r.Context(), `
		SELECT source,
		  COALESCE(SUM(amount) FILTER (WHERE direction='IN'),0)::bigint, COALESCE(SUM(amount) FILTER (WHERE direction='OUT'),0)::bigint
		FROM v_cashbook WHERE at >= $1 AND at < $2 AND ($3::text IS NULL OR account::text = $3) GROUP BY source ORDER BY source`, from, end, filter)
	if err != nil {
		return err
	}
	defer srows.Close()
	sources := []SourceTotal{}
	for srows.Next() {
		var x SourceTotal
		if err := srows.Scan(&x.Source, &x.In, &x.Out); err != nil {
			return err
		}
		sources = append(sources, x)
	}
	if err := srows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"from": q.Get("from"), "to": q.Get("to"), "accounts": accounts, "by_source": sources})
	return nil
}

// NetProfitMonth là một dòng v_net_profit_month.
type NetProfitMonth struct {
	Month       string `json:"month"`
	GrossProfit int64  `json:"gross_profit"`
	OtherIncome int64  `json:"other_income"`
	Opex        int64  `json:"opex"`
	NetProfit   int64  `json:"net_profit"`
}

func (s *Service) hNetProfit(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	where, args := []string{"true"}, []any{}
	for _, f := range []struct{ name, op string }{{"from_month", ">="}, {"to_month", "<="}} {
		if v := q.Get(f.name); v != "" {
			t, err := parseDate(f.name, v)
			if err != nil {
				return err
			}
			t = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
			args = append(args, t)
			where = append(where, "month "+f.op+" $"+strconv.Itoa(len(args)))
		}
	}
	rows, err := s.pool.Query(r.Context(), `SELECT month, gross_profit, other_income, opex, net_profit FROM v_net_profit_month WHERE `+strings.Join(where, " AND ")+` ORDER BY month`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []NetProfitMonth{}
	for rows.Next() {
		var m NetProfitMonth
		var d time.Time
		if err := rows.Scan(&d, &m.GrossProfit, &m.OtherIncome, &m.Opex, &m.NetProfit); err != nil {
			return err
		}
		m.Month = d.Format(dateFmt)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// hPatchCategory sửa tên / is_opex / is_active của danh mục (direction và kind cố định vì phiếu cũ đã dùng).
func (s *Service) hPatchCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Name     *string `json:"name"`
		IsOpex   *bool   `json:"is_opex"`
		IsActive *bool   `json:"is_active"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 100 {
			return bad("name", "required, max 100")
		}
		in.Name = &n
	}
	var c Category
	err = s.pool.QueryRow(r.Context(), `UPDATE cash_categories SET name=COALESCE($2,name), is_opex=COALESCE($3,is_opex), is_active=COALESCE($4,is_active)
		WHERE id=$1 RETURNING id, name, direction::text, kind, is_opex, is_active`, id, in.Name, in.IsOpex, in.IsActive).
		Scan(&c.ID, &c.Name, &c.Direction, &c.Kind, &c.IsOpex, &c.IsActive)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("category not found")
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return httpx.Conflict(httpx.CodeConflict, "Danh mục đã tồn tại", "category name already exists")
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, c)
	return nil
}

// hDeleteCategory xóa danh mục chưa được dùng; đã có phiếu/chi định kỳ → 409 (chuyển sang tắt is_active).
func (s *Service) hDeleteCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var used bool
	if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cash_entries WHERE category_id=$1) OR EXISTS(SELECT 1 FROM recurring_expenses WHERE category_id=$1)`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return httpx.Conflict("CATEGORY_IN_USE", "Danh mục đang được dùng", "đã có phiếu hoặc chi định kỳ; hãy tắt is_active thay vì xóa")
	}
	tag, err := s.pool.Exec(r.Context(), `DELETE FROM cash_categories WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("category not found")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
