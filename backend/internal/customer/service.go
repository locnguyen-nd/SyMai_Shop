// Package customer: khách hàng định danh theo SĐT, sổ công nợ (ledger) và thu nợ.
//
// Số dư công nợ luôn là SUM(customer_debt_ledger.amount); không có API ghi đè số dư.
// Mọi thao tác ghi nợ khóa hàng customers FOR UPDATE trong cùng TX để tuần tự hóa
// theo từng khách (không cần khóa thứ tự vì mỗi thao tác chỉ khóa 1 khách).
package customer

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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
	CodePhoneExists        = "PHONE_EXISTS"
	CodeAmountExceedsDebt  = "AMOUNT_EXCEEDS_DEBT"
	CodeDebtLimitExceeded  = "DEBT_LIMIT_EXCEEDED"
	CodeCustomerNoPhone    = "CUSTOMER_PHONE_REQUIRED"
	maxAmount              = 100_000_000_000 // 100 tỷ VND
	maxNameLen             = 200
	maxNoteLen             = 500
	defaultPageSize        = 50
	maxPageSize            = 200
	dateLayout             = "2006-01-02"
	uniqueViolation        = "23505"
	customerPhoneUniqueKey = "customers_phone_key"
)

// Lỗi sentinel cho B-05 (tạo đơn ghi nợ) map sang HTTP.
var (
	// ErrDebtLimitExceeded: số dư + khoản nợ thêm > hạn mức (B-05 map 403, OWNER có thể bỏ qua).
	ErrDebtLimitExceeded = errors.New("customer: debt limit exceeded")
	// ErrNoPhone: khách không có SĐT không được ghi nợ (BR-06).
	ErrNoPhone = errors.New("customer: phone required for debt")
	// ErrCustomerNotFound: không có khách.
	ErrCustomerNotFound = errors.New("customer: not found")
)

var phoneRe = regexp.MustCompile(`^84[35789][0-9]{8}$`)

// NormalizePhone chuẩn hóa về 84xxxxxxxxx; nhận 0xxx, +84xxx, 84xxx, có khoảng trắng/dấu chấm/gạch.
func NormalizePhone(raw string) (string, bool) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
		case r == ' ' || r == '.' || r == '-' || r == '(' || r == ')':
		default:
			return "", false
		}
	}
	s := b.String()
	if strings.HasPrefix(s, "0") {
		s = "84" + s[1:]
	}
	if !phoneRe.MatchString(s) {
		return "", false
	}
	return s, true
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Service chứa nghiệp vụ khách hàng.
type Service struct{ pool *pgxpool.Pool }

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

func fieldErr(field, msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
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

// Customer là bản ghi trả về cho client.
type Customer struct {
	ID            int64   `json:"id"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Phone         *string `json:"phone"`
	Address       *string `json:"address"`
	ChildBirthday *string `json:"child_birthday"`
	DebtBalance   int64   `json:"debt_balance"`
	DebtLimit     int64   `json:"debt_limit"`
	TotalSpent    int64   `json:"total_spent"`
	CreatedAt     string  `json:"created_at"`
}

// Input là body POST /customers.
type Input struct {
	Name          string  `json:"name"`
	Phone         string  `json:"phone"`
	Address       *string `json:"address"`
	DebtLimit     *int64  `json:"debt_limit"`
	ChildBirthday *string `json:"child_birthday"`
}

// code có thể NULL (khách import/KiotViet không có mã) → trả chuỗi rỗng, không làm hỏng cả danh sách.
const customerCols = `c.id, COALESCE(c.code,''), c.name, c.phone, c.address, c.child_birthday, COALESCE(d.balance,0), c.debt_limit,
  COALESCE((SELECT SUM(o.total) FROM orders o WHERE o.customer_id = c.id AND o.status = 'COMPLETED'),0), c.created_at`

func scanCustomer(row pgx.Row) (*Customer, error) {
	var c Customer
	var bd *time.Time
	var ts time.Time
	if err := row.Scan(&c.ID, &c.Code, &c.Name, &c.Phone, &c.Address, &bd, &c.DebtBalance, &c.DebtLimit, &c.TotalSpent, &ts); err != nil {
		return nil, err
	}
	if bd != nil {
		s := bd.Format(dateLayout)
		c.ChildBirthday = &s
	}
	c.CreatedAt = ts.In(time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)).Format(time.RFC3339)
	return &c, nil
}

// parsed là Input đã kiểm tra và chuẩn hóa.
type parsed struct {
	name, phone string
	limit       int64
	birthday    *time.Time
	addr        *string
}

// parseInput kiểm tra và chuẩn hóa Input dùng chung cho Create/Update.
func parseInput(in Input) (*parsed, error) {
	name := strings.TrimSpace(in.Name)
	var errs []httpx.FieldError
	if name == "" || len([]rune(name)) > maxNameLen {
		errs = append(errs, httpx.FieldError{Field: "name", Message: "required, max 200 characters"})
	}
	phone, ok := NormalizePhone(in.Phone)
	if !ok {
		errs = append(errs, httpx.FieldError{Field: "phone", Message: "invalid Vietnamese phone number"})
	}
	var limit int64
	if in.DebtLimit != nil {
		limit = *in.DebtLimit
		if limit < 0 || limit > maxAmount {
			errs = append(errs, httpx.FieldError{Field: "debt_limit", Message: "must be between 0 and 100000000000"})
		}
	}
	var birthday *time.Time
	if in.ChildBirthday != nil && strings.TrimSpace(*in.ChildBirthday) != "" {
		t, err := time.Parse(dateLayout, strings.TrimSpace(*in.ChildBirthday))
		if err != nil {
			errs = append(errs, httpx.FieldError{Field: "child_birthday", Message: "must be a date YYYY-MM-DD"})
		} else {
			birthday = &t
		}
	}
	var addr *string
	if in.Address != nil {
		if a := strings.TrimSpace(*in.Address); a != "" {
			if len([]rune(a)) > 500 {
				errs = append(errs, httpx.FieldError{Field: "address", Message: "max 500 characters"})
			}
			addr = &a
		}
	}
	if len(errs) > 0 {
		return nil, httpx.Validation(errs...)
	}
	return &parsed{name: name, phone: phone, limit: limit, birthday: birthday, addr: addr}, nil
}

// Create tạo khách. canSetLimit: người gọi là OWNER.
func (s *Service) Create(ctx context.Context, p auth.Principal, in Input) (*Customer, error) {
	v, err := parseInput(in)
	if err != nil {
		return nil, err
	}
	name, phone, limit, birthday, addr := v.name, v.phone, v.limit, v.birthday, v.addr
	if limit != 0 && !CanSetDebtLimit(p.Role) {
		return nil, httpx.Forbidden("only OWNER can set debt_limit")
	}

	var out *Customer
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO customers (phone, name, address, child_birthday, debt_limit) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			phone, name, addr, birthday, limit).Scan(&id); err != nil {
			return err
		}
		// Mã tự sinh dạng KHxxxxxx theo id (mã KiotViet được giữ nguyên khi import).
		if _, err := tx.Exec(ctx, `UPDATE customers SET code = 'KH' || lpad(id::text, 6, '0') WHERE id = $1 AND code IS NULL`, id); err != nil {
			return err
		}
		c, err := getCustomer(ctx, tx, id)
		out = c
		return err
	})
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == uniqueViolation && pe.ConstraintName == customerPhoneUniqueKey {
			return nil, httpx.Conflict(CodePhoneExists, "Số điện thoại đã tồn tại", "a customer with this phone already exists")
		}
		return nil, err
	}
	return out, nil
}

// Get trả một khách đang hoạt động.
func (s *Service) Get(ctx context.Context, id int64) (*Customer, error) {
	c, err := getCustomer(ctx, s.pool, id)
	if err != nil {
		return nil, err
	}
	var active bool
	if err := s.pool.QueryRow(ctx, `SELECT is_active FROM customers WHERE id = $1`, id).Scan(&active); err != nil || !active {
		return nil, httpx.NotFound("customer not found")
	}
	return c, nil
}

// Update thay tên, SĐT, địa chỉ, ngày sinh bé. debt_limit chỉ OWNER được đổi (vắng = giữ nguyên).
func (s *Service) Update(ctx context.Context, p auth.Principal, id int64, in Input) (*Customer, error) {
	v, err := parseInput(in)
	if err != nil {
		return nil, err
	}
	var out *Customer
	err = s.withTx(ctx, func(tx pgx.Tx) error {
		var cur int64
		var active bool
		if err := tx.QueryRow(ctx, `SELECT debt_limit, is_active FROM customers WHERE id = $1 FOR UPDATE`, id).Scan(&cur, &active); errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
			return httpx.NotFound("customer not found")
		} else if err != nil {
			return err
		}
		limit := cur
		if in.DebtLimit != nil {
			limit = v.limit
			if limit != cur && !CanSetDebtLimit(p.Role) {
				return httpx.Forbidden("only OWNER can set debt_limit")
			}
		}
		if _, err := tx.Exec(ctx,
			`UPDATE customers SET phone=$2, name=$3, address=$4, child_birthday=$5, debt_limit=$6, updated_at=now() WHERE id=$1`,
			id, v.phone, v.name, v.addr, v.birthday, limit); err != nil {
			return err
		}
		c, err := getCustomer(ctx, tx, id)
		out = c
		return err
	})
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == uniqueViolation && pe.ConstraintName == customerPhoneUniqueKey {
			return nil, httpx.Conflict(CodePhoneExists, "Số điện thoại đã tồn tại", "a customer with this phone already exists")
		}
		return nil, err
	}
	return out, nil
}

// CanSetDebtLimit: chỉ OWNER đặt hạn mức nợ.
func CanSetDebtLimit(r auth.Role) bool { return r == auth.RoleOwner }

func getCustomer(ctx context.Context, q queryer, id int64) (*Customer, error) {
	c, err := scanCustomer(q.QueryRow(ctx,
		`SELECT `+customerCols+` FROM customers c LEFT JOIN v_customer_debt d ON d.customer_id = c.id WHERE c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("customer not found")
	}
	return c, err
}

// List tìm theo SĐT/tên/mã không dấu. hasDebt lọc khách có số dư > 0.
func (s *Service) List(ctx context.Context, q string, hasDebt bool, limit, offset int) ([]Customer, error) {
	out, _, err := s.ListPage(ctx, q, hasDebt, limit, offset, 0)
	return out, err
}

// ListPage như List nhưng thêm cursor: afterID > 0 lấy các khách đứng sau khách đó theo (tên, id).
// Trả id khách cuối trang làm cursor trang kế (0 = hết). offset giữ để tương thích ngược.
func (s *Service) ListPage(ctx context.Context, q string, hasDebt bool, limit, offset int, afterID int64) ([]Customer, int64, error) {
	conds := []string{"c.is_active"}
	var args []any
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	for _, t := range strings.Fields(q) {
		if isDigits(t) && strings.HasPrefix(t, "0") {
			t = "84" + t[1:]
		} else if isDigits(strings.TrimPrefix(t, "+")) && strings.HasPrefix(t, "+") {
			t = t[1:]
		}
		conds = append(conds, "c.search_text LIKE '%' || f_unaccent("+arg(escapeLike(t))+") || '%'")
	}
	if hasDebt {
		conds = append(conds, "COALESCE(d.balance,0) > 0")
	}
	if afterID > 0 {
		conds = append(conds, "(c.name, c.id) > (SELECT a.name, a.id FROM customers a WHERE a.id = "+arg(afterID)+")")
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	sql := `SELECT ` + customerCols + ` FROM customers c LEFT JOIN v_customer_debt d ON d.customer_id = c.id` + where +
		` ORDER BY c.name, c.id LIMIT ` + arg(limit+1) + ` OFFSET ` + arg(offset)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Customer{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].ID
	}
	return out, next, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Entry là 1 dòng sổ nợ.
type Entry struct {
	ID        int64   `json:"id"`
	Type      string  `json:"type"`
	Amount    int64   `json:"amount"`
	OrderCode *string `json:"order_code"`
	PaymentID *int64  `json:"payment_id"`
	Note      *string `json:"note"`
	CreatedAt string  `json:"created_at"`
}

// DebtView là body GET /customers/{id}/debt.
type DebtView struct {
	Balance   int64   `json:"balance"`
	DebtLimit int64   `json:"debt_limit"`
	Entries   []Entry `json:"entries"`
	// NextBeforeID: truyền vào before_id để lấy trang kế (nil = hết).
	NextBeforeID *int64 `json:"next_before_id"`
}

// Debt trả số dư và sổ nợ mới nhất trước, phân trang keyset theo id.
func (s *Service) Debt(ctx context.Context, id int64, limit int, beforeID *int64) (*DebtView, error) {
	v := &DebtView{Entries: []Entry{}}
	err := s.pool.QueryRow(ctx,
		`SELECT c.debt_limit, COALESCE(d.balance,0) FROM customers c LEFT JOIN v_customer_debt d ON d.customer_id=c.id WHERE c.id=$1`, id).
		Scan(&v.DebtLimit, &v.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("customer not found")
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT l.id, l.type::text, l.amount, o.code, l.payment_id, l.note, l.created_at
		   FROM customer_debt_ledger l LEFT JOIN orders o ON o.id = l.order_id
		  WHERE l.customer_id = $1 AND ($2::bigint IS NULL OR l.id < $2)
		  ORDER BY l.id DESC LIMIT $3`, id, beforeID, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e Entry
		var ts time.Time
		if err := rows.Scan(&e.ID, &e.Type, &e.Amount, &e.OrderCode, &e.PaymentID, &e.Note, &ts); err != nil {
			return nil, err
		}
		e.CreatedAt = ts.In(time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)).Format(time.RFC3339)
		v.Entries = append(v.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(v.Entries) > limit {
		v.Entries = v.Entries[:limit]
		last := v.Entries[limit-1].ID
		v.NextBeforeID = &last
	}
	return v, nil
}

// lockCustomer khóa hàng customers và trả số dư hiện tại, hạn mức, SĐT.
func lockCustomer(ctx context.Context, tx pgx.Tx, id int64) (balance, limit int64, phone *string, err error) {
	err = tx.QueryRow(ctx, `SELECT debt_limit, phone FROM customers WHERE id=$1 FOR UPDATE`, id).Scan(&limit, &phone)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil, ErrCustomerNotFound
	}
	if err != nil {
		return 0, 0, nil, err
	}
	err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM customer_debt_ledger WHERE customer_id=$1`, id).Scan(&balance)
	return balance, limit, phone, err
}

// CheckDebtLimit dùng chung cho B-05: khóa hàng customer FOR UPDATE (giữ đến hết TX của người gọi),
// kiểm tra khách có SĐT và số dư + add <= debt_limit. Trả ErrNoPhone / ErrDebtLimitExceeded /
// ErrCustomerNotFound (dùng errors.Is). add phải > 0.
func CheckDebtLimit(ctx context.Context, tx pgx.Tx, customerID, add int64) error {
	if add <= 0 {
		return fmt.Errorf("customer: CheckDebtLimit add must be > 0, got %d", add)
	}
	balance, limit, phone, err := lockCustomer(ctx, tx, customerID)
	if err != nil {
		return err
	}
	if phone == nil || *phone == "" {
		return ErrNoPhone
	}
	if balance+add > limit {
		return ErrDebtLimitExceeded
	}
	return nil
}

// LockCustomer khóa hàng customers FOR UPDATE (giữ đến hết TX); ErrCustomerNotFound nếu không có.
func LockCustomer(ctx context.Context, tx pgx.Tx, id int64) error {
	_, _, _, err := lockCustomer(ctx, tx, id)
	return err
}

// ReduceDebtForReturn ghi ledger RETURN (-amount) giảm nợ khách khi trả hàng orderID (B-07); gọi sau LockCustomer.
func ReduceDebtForReturn(ctx context.Context, tx pgx.Tx, customerID, orderID, amount, createdBy int64, note string) (int64, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("customer: ReduceDebtForReturn amount must be > 0, got %d", amount)
	}
	var by *int64
	if createdBy > 0 {
		by = &createdBy
	}
	var n *string
	if note != "" {
		n = &note
	}
	var id int64
	err := tx.QueryRow(ctx,
		`INSERT INTO customer_debt_ledger (customer_id, type, amount, order_id, note, created_by)
		 VALUES ($1,'RETURN',$2,$3,$4,$5) RETURNING id`, customerID, -amount, orderID, n, by).Scan(&id)
	return id, err
}

// AddDebt ghi ledger SALE_ON_CREDIT (+amount) cho đơn orderID; gọi sau CheckDebtLimit trong cùng TX.
// createdBy = 0 nghĩa là không có người dùng (NULL). Trả id dòng ledger.
func AddDebt(ctx context.Context, tx pgx.Tx, customerID, orderID, amount, createdBy int64, note string) (int64, error) {
	if amount <= 0 {
		return 0, fmt.Errorf("customer: AddDebt amount must be > 0, got %d", amount)
	}
	var by, ord *int64
	if createdBy > 0 {
		by = &createdBy
	}
	if orderID > 0 {
		ord = &orderID
	}
	var n *string
	if note != "" {
		n = &note
	}
	var id int64
	err := tx.QueryRow(ctx,
		`INSERT INTO customer_debt_ledger (customer_id, type, amount, order_id, note, created_by)
		 VALUES ($1,'SALE_ON_CREDIT',$2,$3,$4,$5) RETURNING id`, customerID, amount, ord, n, by).Scan(&id)
	return id, err
}

// DebtPaymentInput là body POST /customers/{id}/debt-payments.
type DebtPaymentInput struct {
	Method string  `json:"method"`
	Amount int64   `json:"amount"`
	Note   *string `json:"note"`
}

// DebtPayment là kết quả thu nợ.
type DebtPayment struct {
	PaymentID    int64  `json:"payment_id"`
	LedgerID     int64  `json:"ledger_id"`
	CustomerID   int64  `json:"customer_id"`
	Method       string `json:"method"`
	Amount       int64  `json:"amount"`
	BalanceAfter int64  `json:"balance_after"`
	CreatedAt    string `json:"created_at"`
}

// PayDebt thu nợ: payments (order_id NULL) + ledger PAYMENT âm trong 1 TX, sau khi khóa hàng khách.
func (s *Service) PayDebt(ctx context.Context, p auth.Principal, customerID int64, in DebtPaymentInput) (*DebtPayment, error) {
	var errs []httpx.FieldError
	if in.Method != "CASH" && in.Method != "BANK_TRANSFER" {
		errs = append(errs, httpx.FieldError{Field: "method", Message: "must be CASH or BANK_TRANSFER"})
	}
	if in.Amount <= 0 || in.Amount > maxAmount {
		errs = append(errs, httpx.FieldError{Field: "amount", Message: "must be between 1 and 100000000000"})
	}
	var note *string
	if in.Note != nil {
		if n := strings.TrimSpace(*in.Note); n != "" {
			if len([]rune(n)) > maxNoteLen {
				errs = append(errs, httpx.FieldError{Field: "note", Message: "max 500 characters"})
			}
			note = &n
		}
	}
	if len(errs) > 0 {
		return nil, httpx.Validation(errs...)
	}
	var out DebtPayment
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		balance, _, _, err := lockCustomer(ctx, tx, customerID)
		if errors.Is(err, ErrCustomerNotFound) {
			return httpx.NotFound("customer not found")
		}
		if err != nil {
			return err
		}
		if in.Amount > balance {
			return httpx.Conflict(CodeAmountExceedsDebt, "Số tiền thu vượt số nợ",
				fmt.Sprintf("amount %d exceeds current debt %d", in.Amount, balance))
		}
		var shiftID *int64
		if err := tx.QueryRow(ctx,
			`SELECT id FROM shifts WHERE user_id=$1 AND closed_at IS NULL ORDER BY id DESC LIMIT 1 FOR SHARE`, p.UserID).Scan(&shiftID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var cashReceived, change *int64
		if in.Method == "CASH" {
			a, z := in.Amount, int64(0)
			cashReceived, change = &a, &z
		}
		var ts time.Time
		if err := tx.QueryRow(ctx,
			`INSERT INTO payments (order_id, customer_id, method, amount, cash_received, change_amount, shift_id, created_by)
			 VALUES (NULL,$1,$2::payment_method,$3,$4,$5,$6,$7) RETURNING id, created_at`,
			customerID, in.Method, in.Amount, cashReceived, change, shiftID, p.UserID).Scan(&out.PaymentID, &ts); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx,
			`INSERT INTO customer_debt_ledger (customer_id, type, amount, payment_id, note, created_by)
			 VALUES ($1,'PAYMENT',$2,$3,$4,$5) RETURNING id`,
			customerID, -in.Amount, out.PaymentID, note, p.UserID).Scan(&out.LedgerID); err != nil {
			return err
		}
		out.CustomerID, out.Method, out.Amount = customerID, in.Method, in.Amount
		out.BalanceAfter = balance - in.Amount
		out.CreatedAt = ts.In(time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)).Format(time.RFC3339)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Deactivate xóa mềm khách (is_active=false). Còn công nợ khác 0 -> 409 CUSTOMER_HAS_DEBT. SĐT vẫn giữ nên không tạo trùng.
func (s *Service) Deactivate(ctx context.Context, id int64) error {
	var bal int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(d.balance,0)::bigint FROM customers c LEFT JOIN v_customer_debt d ON d.customer_id = c.id WHERE c.id=$1 AND c.is_active`, id).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("customer not found")
	}
	if err != nil {
		return err
	}
	if bal != 0 {
		return httpx.Conflict("CUSTOMER_HAS_DEBT", "Khách còn công nợ", fmt.Sprintf("debt balance %d must be settled before deleting", bal))
	}
	_, err = s.pool.Exec(ctx, `UPDATE customers SET is_active=false, updated_at=now() WHERE id=$1`, id)
	return err
}
