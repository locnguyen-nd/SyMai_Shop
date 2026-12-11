// Package supplier: danh mục nhà cung cấp và số dư công nợ (B-16 sẽ bổ sung thanh toán/trả hàng NCC).
package supplier

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
)

// Supplier là openapi Supplier.
type Supplier struct {
	ID          int64   `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Phone       *string `json:"phone"`
	Address     *string `json:"address"`
	DebtBalance int64   `json:"debt_balance"`
}

// Input là body POST /suppliers (chấp nhận cả các trường chỉ-đọc nếu client gửi lại nguyên đối tượng; bỏ qua).
type Input struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Phone       string `json:"phone"`
	Address     string `json:"address"`
	Note        string `json:"note"`
	ID          *int64 `json:"id"`
	DebtBalance *int64 `json:"debt_balance"`
}

// Service truy cập DB.
type Service struct{ pool *pgxpool.Pool }

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Mount: GET /suppliers (OWNER/STAFF), POST /suppliers (OWNER).
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		g.With(auth.RequireRole(auth.RoleOwner, auth.RoleStaff)).Get("/suppliers", httpx.Handle(svc.handleList))
		g.With(auth.RequireRole(auth.RoleOwner)).Post("/suppliers", httpx.Handle(svc.handleCreate))
		g.With(auth.RequireRole(auth.RoleOwner)).Delete("/suppliers/{id}", httpx.Handle(svc.handleDelete))
		g.With(auth.RequireRole(auth.RoleOwner)).Get("/suppliers/{id}/debt", httpx.Handle(svc.handleDebt))
		pay := g.With(auth.RequireRole(auth.RoleOwner))
		if idem != nil {
			pay = pay.With(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					p, _ := auth.FromContext(r.Context())
					idem.Middleware("supplier.payment:"+strconv.FormatInt(p.UserID, 10))(next).ServeHTTP(w, r)
				})
			})
		}
		pay.Post("/suppliers/{id}/payments", httpx.Handle(svc.handlePay))
	})
}

const selectCols = `s.id, COALESCE(s.code,''), s.name, s.phone, s.address, COALESCE(d.balance,0)::bigint`

func scan(row pgx.Row) (*Supplier, error) {
	var s Supplier
	if err := row.Scan(&s.ID, &s.Code, &s.Name, &s.Phone, &s.Address, &s.DebtBalance); err != nil {
		return nil, err
	}
	return &s, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// List lọc theo tên/mã/SĐT (q) và chỉ NCC còn nợ (hasDebt).
func (s *Service) List(ctx context.Context, q string, hasDebt bool) ([]Supplier, error) {
	out, _, err := s.ListPage(ctx, q, hasDebt, httpx.Page{Limit: 1000})
	return out, err
}

// ListPage như List nhưng phân trang: pg.Paged → lấy pg.Limit dòng sau NCC pg.After theo (tên, id)
// và trả id NCC cuối làm cursor trang kế (0 = hết). Không Paged → tối đa pg.Limit dòng, cursor 0.
func (s *Service) ListPage(ctx context.Context, q string, hasDebt bool, pg httpx.Page) ([]Supplier, int64, error) {
	sql := `SELECT ` + selectCols + ` FROM suppliers s LEFT JOIN v_supplier_debt d ON d.supplier_id = s.id WHERE s.is_active`
	var args []any
	if q = strings.TrimSpace(q); q != "" {
		args = append(args, "%"+escapeLike(q)+"%")
		sql += ` AND (s.name ILIKE $1 OR s.code ILIKE $1 OR s.phone ILIKE $1)`
	}
	if hasDebt {
		sql += ` AND COALESCE(d.balance,0) > 0`
	}
	if pg.After > 0 {
		args = append(args, pg.After)
		sql += ` AND (s.name, s.id) > (SELECT a.name, a.id FROM suppliers a WHERE a.id = $` + strconv.Itoa(len(args)) + `)`
	}
	args = append(args, pg.Limit+1)
	sql += ` ORDER BY s.name, s.id LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Supplier{}
	for rows.Next() {
		sp, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *sp)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) > pg.Limit {
		out = out[:pg.Limit]
		next = out[pg.Limit-1].ID
	}
	return out, next, nil
}

var codeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,30}$`)

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// Create tạo NCC; thiếu code thì sinh NCC%03d theo id. Trùng code -> 409.
func (s *Service) Create(ctx context.Context, in Input) (*Supplier, error) {
	bad := func(f, m string) error { return httpx.Validation(httpx.FieldError{Field: f, Message: m}) }
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 200 {
		return nil, bad("name", "required, max 200 characters")
	}
	if len(in.Phone) > 20 {
		return nil, bad("phone", "max 20 characters")
	}
	if len([]rune(in.Address)) > 300 {
		return nil, bad("address", "max 300 characters")
	}
	if len([]rune(in.Note)) > 500 {
		return nil, bad("note", "max 500 characters")
	}
	code := strings.TrimSpace(in.Code)
	if code != "" && !codeRe.MatchString(code) {
		return nil, bad("code", "1-30 chars of A-Z a-z 0-9 _ -")
	}
	nz := func(v string) *string {
		if v = strings.TrimSpace(v); v == "" {
			return nil
		}
		return &v
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO suppliers (code, name, phone, address, note) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		nz(code), name, nz(in.Phone), nz(in.Address), nz(in.Note)).Scan(&id); err != nil {
		if isUnique(err) {
			return nil, httpx.Conflict(httpx.CodeConflict, "Mã NCC đã tồn tại", "supplier code already exists")
		}
		return nil, err
	}
	if code == "" {
		// Dùng savepoint: trùng với mã nhập tay thì rơi về NCC-<id>, không làm hỏng TX.
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := sp.Exec(ctx, `UPDATE suppliers SET code=$2 WHERE id=$1`, id, fmt.Sprintf("NCC%03d", id)); err != nil {
			_ = sp.Rollback(ctx)
			if !isUnique(err) {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE suppliers SET code=$2 WHERE id=$1`, id, fmt.Sprintf("NCC-%d", id)); err != nil {
				return nil, err
			}
		} else if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
	}
	out, err := scan(tx.QueryRow(ctx, `SELECT `+selectCols+` FROM suppliers s LEFT JOIN v_supplier_debt d ON d.supplier_id = s.id WHERE s.id=$1`, id))
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	hasDebt := false
	switch q.Get("has_debt") {
	case "", "false":
	case "true":
		hasDebt = true
	default:
		return httpx.Validation(httpx.FieldError{Field: "has_debt", Message: "must be true or false"})
	}
	pg, err := httpx.ParsePage(q, 1000, 200)
	if err != nil {
		return err
	}
	if !pg.Paged {
		pg.Limit = 1000
	}
	items, next, err := s.ListPage(r.Context(), q.Get("q"), hasDebt, pg)
	if err != nil {
		return err
	}
	var nc *string
	if next > 0 {
		c := strconv.FormatInt(next, 10)
		nc = &c
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": nc})
	return nil
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	sp, err := s.Create(r.Context(), in)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, sp)
	return nil
}

// Deactivate xóa mềm NCC (is_active=false). Còn công nợ khác 0 -> 409 SUPPLIER_HAS_DEBT.
func (s *Service) Deactivate(ctx context.Context, id int64) error {
	var bal int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(d.balance,0)::bigint FROM suppliers s LEFT JOIN v_supplier_debt d ON d.supplier_id = s.id WHERE s.id=$1 AND s.is_active`, id).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("supplier not found")
	}
	if err != nil {
		return err
	}
	if bal != 0 {
		return httpx.Conflict("SUPPLIER_HAS_DEBT", "Nhà cung cấp còn công nợ", fmt.Sprintf("debt balance %d must be settled before deleting", bal))
	}
	_, err = s.pool.Exec(ctx, `UPDATE suppliers SET is_active=false WHERE id=$1`, id)
	return err
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSupplierID(r)
	if err != nil {
		return err
	}
	if err := s.Deactivate(r.Context(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
