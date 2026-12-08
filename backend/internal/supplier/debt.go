package supplier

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

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// CodeAmountExceedsDebt: số tiền trả lớn hơn công nợ hiện tại của NCC (openapi: 422).
const CodeAmountExceedsDebt = "AMOUNT_EXCEEDS_DEBT"

const (
	maxPayment   = 100_000_000_000
	maxNote      = 500
	maxReceipts  = 100
	defaultLimit = 100
	maxLimit     = 500
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// DebtAging là tuổi nợ theo FIFO: tiền trả/giảm trừ vào khoản nợ cũ nhất trước.
type DebtAging struct {
	D0to30  int64 `json:"d0_30"`
	D31to60 int64 `json:"d31_60"`
	Over60  int64 `json:"over_60"`
}

// DebtEntry là 1 dòng sổ cái công nợ NCC (dương = nợ thêm, âm = đã trả/giảm).
type DebtEntry struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Amount    int64     `json:"amount"`
	RefCode   *string   `json:"ref_code"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// Debt là kết quả GET /suppliers/{id}/debt.
type Debt struct {
	Balance      int64       `json:"balance"`
	Aging        DebtAging   `json:"aging"`
	Entries      []DebtEntry `json:"entries"`
	NextBeforeID *int64      `json:"next_before_id"`
}

// PaymentInput là body POST /suppliers/{id}/payments.
type PaymentInput struct {
	Method     string  `json:"method"`
	Amount     int64   `json:"amount"`
	ReceiptIDs []int64 `json:"receipt_ids"`
	Note       string  `json:"note"`
}

// Payment là phiếu chi trả NCC.
type Payment struct {
	ID           int64     `json:"id"`
	Code         string    `json:"code"`
	SupplierID   int64     `json:"supplier_id"`
	Method       string    `json:"method"`
	Amount       int64     `json:"amount"`
	ReceiptIDs   []int64   `json:"receipt_ids"`
	Note         *string   `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
	BalanceAfter int64     `json:"balance_after"`
}

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

// Debt trả số dư, tuổi nợ và các dòng sổ cái (mới nhất trước, phân trang bằng before_id).
func (s *Service) Debt(ctx context.Context, supplierID int64, limit int, beforeID int64) (*Debt, error) {
	var one int
	if err := s.pool.QueryRow(ctx, `SELECT 1 FROM suppliers WHERE id=$1`, supplierID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("supplier not found")
		}
		return nil, err
	}
	out := &Debt{Entries: []DebtEntry{}}

	arows, err := s.pool.Query(ctx, `SELECT amount, created_at FROM supplier_debt_ledger WHERE supplier_id=$1 ORDER BY created_at, id`, supplierID)
	if err != nil {
		return nil, err
	}
	type pos struct {
		amt int64
		at  time.Time
	}
	var debts []pos
	var credit int64
	for arows.Next() {
		var amt int64
		var at time.Time
		if err := arows.Scan(&amt, &at); err != nil {
			arows.Close()
			return nil, err
		}
		out.Balance += amt
		if amt > 0 {
			debts = append(debts, pos{amt, at})
		} else {
			credit += -amt
		}
	}
	arows.Close()
	if err := arows.Err(); err != nil {
		return nil, err
	}
	now := time.Now().In(vnZone)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for _, d := range debts {
		use := min(credit, d.amt)
		d.amt -= use
		credit -= use
		if d.amt == 0 {
			continue
		}
		at := d.at.In(vnZone)
		day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
		age := int(today.Sub(day).Hours() / 24)
		switch {
		case age <= 30:
			out.Aging.D0to30 += d.amt
		case age <= 60:
			out.Aging.D31to60 += d.amt
		default:
			out.Aging.Over60 += d.amt
		}
	}

	rows, err := s.pool.Query(ctx,
		`SELECT l.id, l.type::text, l.amount, COALESCE(gr.code, sp.code, sr.code), l.note, l.created_at
		   FROM supplier_debt_ledger l
		   LEFT JOIN goods_receipts gr ON gr.id = l.receipt_id
		   LEFT JOIN supplier_payments sp ON sp.id = l.payment_id
		   LEFT JOIN supplier_returns sr ON sr.id = l.return_id
		  WHERE l.supplier_id=$1 AND ($2::bigint = 0 OR l.id < $2)
		  ORDER BY l.id DESC LIMIT $3`, supplierID, beforeID, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e DebtEntry
		if err := rows.Scan(&e.ID, &e.Type, &e.Amount, &e.RefCode, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.CreatedAt = e.CreatedAt.UTC()
		out.Entries = append(out.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out.Entries) > limit {
		out.Entries = out.Entries[:limit]
		last := out.Entries[limit-1].ID
		out.NextBeforeID = &last
	}
	return out, nil
}

// nextCode sinh mã <prefix><yyMMdd><NNNN> an toàn đồng thời (advisory lock theo prefix+ngày).
func nextCode(ctx context.Context, tx pgx.Tx, table, prefix string, now time.Time) (string, error) {
	day := prefix + now.In(vnZone).Format("060102")
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "code:"+day); err != nil {
		return "", err
	}
	var n int
	q := fmt.Sprintf(`SELECT COALESCE(MAX(substring(code from %d)::int), 0) + 1 FROM %s WHERE code LIKE $1 AND code ~ $2`, len(day)+1, table)
	if err := tx.QueryRow(ctx, q, day+"%", "^"+day+`\d+$`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", day, n), nil
}

// Pay ghi phiếu chi trả NCC: khóa dòng supplier (tuần tự hóa các lần trả), kiểm tra không vượt nợ, ghi supplier_payments
// + sổ cái PAYMENT (âm) trong 1 TX. Sổ quỹ đọc trực tiếp supplier_payments qua v_cashbook nên không cần ghi thêm.
func (s *Service) Pay(ctx context.Context, p auth.Principal, supplierID int64, in PaymentInput, ip *netip.Addr) (*Payment, error) {
	if in.Method != "CASH" && in.Method != "BANK_TRANSFER" {
		return nil, bad("method", "must be CASH or BANK_TRANSFER")
	}
	if in.Amount <= 0 || in.Amount > maxPayment {
		return nil, bad("amount", "must be between 1 and 100000000000")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > maxNote {
		return nil, bad("note", "too long (max 500)")
	}
	if len(in.ReceiptIDs) > maxReceipts {
		return nil, bad("receipt_ids", "too many (max 100)")
	}
	if in.ReceiptIDs == nil {
		in.ReceiptIDs = []int64{}
	}
	var noteArg any
	if in.Note != "" {
		noteArg = in.Note
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	var one int
	if err := tx.QueryRow(ctx, `SELECT 1 FROM suppliers WHERE id=$1 FOR UPDATE`, supplierID).Scan(&one); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.NotFound("supplier not found")
		}
		return nil, err
	}
	if len(in.ReceiptIDs) > 0 {
		var n int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM goods_receipts WHERE supplier_id=$1 AND id = ANY($2)`, supplierID, in.ReceiptIDs).Scan(&n); err != nil {
			return nil, err
		}
		if n != len(uniq(in.ReceiptIDs)) {
			return nil, bad("receipt_ids", "must be receipts of this supplier")
		}
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0)::bigint FROM supplier_debt_ledger WHERE supplier_id=$1`, supplierID).Scan(&balance); err != nil {
		return nil, err
	}
	if in.Amount > balance {
		e := httpx.New(http.StatusUnprocessableEntity, CodeAmountExceedsDebt, "Số tiền trả vượt công nợ", "amount exceeds the supplier debt")
		e.Meta = map[string]any{"balance": balance, "amount": in.Amount}
		return nil, e
	}
	code, err := nextCode(ctx, tx, "supplier_payments", "PC", time.Now())
	if err != nil {
		return nil, err
	}
	out := &Payment{SupplierID: supplierID, Method: in.Method, Amount: in.Amount, ReceiptIDs: in.ReceiptIDs}
	if err := tx.QueryRow(ctx,
		`INSERT INTO supplier_payments (code, supplier_id, method, amount, receipt_ids, note, created_by)
		 VALUES ($1,$2,$3::payment_method,$4,$5,$6,$7) RETURNING id, code, note, created_at`,
		code, supplierID, in.Method, in.Amount, in.ReceiptIDs, noteArg, p.UserID).Scan(&out.ID, &out.Code, &out.Note, &out.CreatedAt); err != nil {
		return nil, err
	}
	out.CreatedAt = out.CreatedAt.UTC()
	if _, err := tx.Exec(ctx,
		`INSERT INTO supplier_debt_ledger (supplier_id, type, amount, payment_id, note, created_by) VALUES ($1,'PAYMENT',$2,$3,$4,$5)`,
		supplierID, -in.Amount, out.ID, noteArg, p.UserID); err != nil {
		return nil, err
	}
	out.BalanceAfter = balance - in.Amount
	var ipArg any
	if ip != nil {
		ipArg = ip.String()
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip)
		 VALUES ($1,'supplier.payment','supplier_payment',$2,jsonb_build_object('supplier_id',$3::bigint,'amount',$4::bigint,'method',$5::text),$6::inet)`,
		p.UserID, out.ID, supplierID, in.Amount, in.Method, ipArg); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

func uniq(in []int64) []int64 {
	seen := make(map[int64]bool, len(in))
	out := make([]int64, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func pathSupplierID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func (s *Service) handleDebt(w http.ResponseWriter, r *http.Request) error {
	id, err := pathSupplierID(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	limit := defaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return bad("limit", "must be 1..500")
		}
		limit = n
	}
	var before int64
	if v := q.Get("before_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return bad("before_id", "must be a positive integer")
		}
		before = n
	}
	d, err := s.Debt(r.Context(), id, limit, before)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, d)
	return nil
}

func (s *Service) handlePay(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := pathSupplierID(r)
	if err != nil {
		return err
	}
	var in PaymentInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var ip *netip.Addr
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		x := a.Addr()
		ip = &x
	}
	pay, err := s.Pay(r.Context(), p, id, in, ip)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, pay)
	return nil
}
