// Package loyalty: điểm thành viên theo SĐT (I-01..I-08, BR-14): sổ cái loyalty_ledger, tích điểm khi đơn COMPLETED,
// thu hồi khi trả hàng, điều chỉnh tay (OWNER), hạng theo chi tiêu 12 tháng.
package loyalty

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/loyalty/redeem"
	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

const (
	maxAdjust = 1_000_000
	// expireMonths: điểm hết hạn sau 12 tháng kể từ khi cộng (I-06); job hết hạn chưa làm, chỉ ghi expires_at.
	expireMonths = 12
)

// Service truy cập DB.
type Service struct {
	pool *pgxpool.Pool
	Now  func() time.Time
}

// NewService tạo Service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, Now: time.Now} }

// Mount: xem điểm cho OWNER+STAFF (POS hiện hạng/điểm), điều chỉnh tay chỉ OWNER.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager) {
	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		g.With(auth.RequireRole(auth.RoleOwner, auth.RoleStaff)).Get("/customers/{id}/loyalty", httpx.Handle(svc.hGet))
		g.With(auth.RequireRole(auth.RoleOwner)).Post("/customers/{id}/loyalty/adjust", httpx.Handle(svc.hAdjust))
	})
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

// ---------------------------------------------------------------- tích/thu hồi điểm (hook)

// EarnHook là order.Hook: tích điểm khi đơn COMPLETED, trong cùng TX. Idempotent theo order_id (ux_loyalty_earn_once).
func EarnHook(now func() time.Time) order.Hook {
	return func(ctx context.Context, tx pgx.Tx, o *order.Order) error {
		if o == nil || o.Customer == nil {
			return nil
		}
		_, err := Earn(ctx, tx, o.Customer.ID, o.ID, o.Total, now())
		return err
	}
}

// ReverseHook là order.ReturnHook: thu hồi điểm theo tỉ lệ tiền hoàn (BR-26); trả toàn bộ thì thu hồi phần còn lại.
func ReverseHook() order.ReturnHook {
	return func(ctx context.Context, tx pgx.Tx, r *order.ReturnCtx) (int64, error) {
		if r.CustomerID == nil {
			return 0, nil
		}
		return Reverse(ctx, tx, *r.CustomerID, r.OrderID, r.RefundAmount, r.FullReturn)
	}
}

// CancelHook là order.CancelHook: hoàn toàn bộ điểm đã đổi khi hủy đơn (I-05). Điểm EARN chưa có vì chỉ cộng khi COMPLETED.
func CancelHook() order.CancelHook {
	return func(ctx context.Context, tx pgx.Tx, orderID int64, customerID *int64) error {
		if customerID == nil {
			return nil
		}
		_, err := redeem.Refund(ctx, tx, *customerID, orderID, func(r int64) int64 { return r })
		return err
	}
}

func settingInt(ctx context.Context, q querier, key string) int64 {
	return auth.SettingInt(ctx, q, key)
}

// tierFor trả tier_id theo chi tiêu 12 tháng (hạng cao nhất có ngưỡng <= spend).
func tierFor(ctx context.Context, tx pgx.Tx, spend int64) (id int16, mult float64, err error) {
	err = tx.QueryRow(ctx, `SELECT id, earn_multiplier::float8 FROM member_tiers WHERE min_spend_12m <= $1 ORDER BY min_spend_12m DESC, sort_order DESC LIMIT 1`, spend).Scan(&id, &mult)
	return
}

// Earn cộng điểm cho đơn; trả số điểm cộng (0 nếu đã tích rồi hoặc không đủ điểm). Khóa customers FOR UPDATE.
func Earn(ctx context.Context, tx pgx.Tx, customerID, orderID, total int64, at time.Time) (int64, error) {
	if total <= 0 {
		return 0, nil
	}
	var spend int64
	var tierID *int16
	mult := 1.0
	if err := tx.QueryRow(ctx,
		`SELECT c.spend_12m, c.tier_id, COALESCE(t.earn_multiplier,1)::float8 FROM customers c LEFT JOIN member_tiers t ON t.id = c.tier_id WHERE c.id = $1 FOR UPDATE OF c`, customerID).
		Scan(&spend, &tierID, &mult); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	unit := settingInt(ctx, tx, "loyalty_earn_per_vnd")
	if unit <= 0 {
		unit = 10000
	}
	pts := int64(float64(total/unit)*mult + 1e-9) // floor(floor(total/unit) × hệ số hạng)
	var earned int64
	if pts > 0 {
		l := at.In(vnZone).AddDate(0, expireMonths, 0)
		exp := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
		ct, err := tx.Exec(ctx,
			`INSERT INTO loyalty_ledger (customer_id, type, points, order_id, expires_at, note) VALUES ($1,'EARN',$2,$3,$4,'order completed')
			 ON CONFLICT (order_id) WHERE type = 'EARN' DO NOTHING`, customerID, pts, orderID, exp)
		if err != nil {
			return 0, err
		}
		if ct.RowsAffected() == 0 {
			return 0, nil // đã tích cho đơn này
		}
		earned = pts
	}
	spend += total
	tid, _, err := tierFor(ctx, tx, spend)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance + $2, spend_12m = $3, tier_id = $4, updated_at = now() WHERE id = $1`,
		customerID, earned, spend, tid); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET points_earned = $2 WHERE id = $1`, orderID, earned); err != nil {
		return 0, err
	}
	return earned, nil
}

// Reverse thu hồi điểm khi trả hàng. refund là số tiền của lần trả này; tổng thu hồi lũy kế =
// full ? toàn bộ điểm đã cộng : floor(earned × returned_amount / total). Idempotent theo lũy kế.
func Reverse(ctx context.Context, tx pgx.Tx, customerID, orderID, refund int64, full bool) (int64, error) {
	var spend int64
	if err := tx.QueryRow(ctx, `SELECT spend_12m FROM customers WHERE id = $1 FOR UPDATE`, customerID).Scan(&spend); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	var total, returned int64
	if err := tx.QueryRow(ctx, `SELECT total, returned_amount FROM orders WHERE id = $1`, orderID).Scan(&total, &returned); err != nil {
		return 0, err
	}
	var earned, reversed int64
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(points) FILTER (WHERE type='EARN'),0), COALESCE(-SUM(points) FILTER (WHERE type='REVERSE'),0)
		   FROM loyalty_ledger WHERE order_id = $1`, orderID).Scan(&earned, &reversed); err != nil {
		return 0, err
	}
	target := earned
	if !full && total > 0 {
		target = earned * min(returned, total) / total
	}
	delta := target - reversed
	if delta < 0 {
		delta = 0
	}
	if delta > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO loyalty_ledger (customer_id, type, points, order_id, note) VALUES ($1,'REVERSE',$2,$3,'order return')`, customerID, -delta, orderID); err != nil {
			return 0, err
		}
	}
	// hoàn điểm đã đổi (I-05) theo tỉ lệ tiền hàng đã trả; trả toàn bộ thì hoàn hết. Idempotent theo lũy kế REFUND.
	var subtotal int64
	if err := tx.QueryRow(ctx, `SELECT subtotal FROM orders WHERE id = $1`, orderID).Scan(&subtotal); err != nil {
		return 0, err
	}
	if _, err := redeem.Refund(ctx, tx, customerID, orderID, func(redeemed int64) int64 {
		if full || subtotal <= 0 {
			return redeemed
		}
		return redeemed * min(returned, subtotal) / subtotal
	}); err != nil {
		return 0, err
	}
	spend = max(0, spend-refund)
	tid, _, err := tierFor(ctx, tx, spend)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance - $2, spend_12m = $3, tier_id = $4, updated_at = now() WHERE id = $1`,
		customerID, delta, spend, tid); err != nil {
		return 0, err
	}
	return delta, nil
}

// ---------------------------------------------------------------- tài khoản điểm

// TierOut là hạng hiện tại.
type TierOut struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	EarnMultiplier float64 `json:"earn_multiplier"`
}

// NextTier là hạng kế tiếp.
type NextTier struct {
	Name           string `json:"name"`
	RemainingSpend int64  `json:"remaining_spend"`
}

// Expiring là điểm sắp hết hạn.
type Expiring struct {
	Points int64  `json:"points"`
	Date   string `json:"date"`
}

// RecentEntry là một dòng sổ cái.
type RecentEntry struct {
	Type      string    `json:"type"`
	Points    int64     `json:"points"`
	OrderCode *string   `json:"order_code"`
	CreatedAt time.Time `json:"created_at"`
}

// Account là openapi LoyaltyAccount.
type Account struct {
	CustomerID    int64         `json:"customer_id"`
	Name          string        `json:"name"`
	Tier          TierOut       `json:"tier"`
	PointsBalance int64         `json:"points_balance"`
	PointsValue   int64         `json:"points_value"`
	Spend12m      int64         `json:"spend_12m"`
	NextTier      *NextTier     `json:"next_tier"`
	ExpiringSoon  *Expiring     `json:"expiring_soon"`
	Recent        []RecentEntry `json:"recent"`
}

// LoadAccount dựng LoyaltyAccount; ErrNotFound nếu không có khách.
func LoadAccount(ctx context.Context, q querier, customerID int64, now time.Time) (*Account, error) {
	a := &Account{CustomerID: customerID, Recent: []RecentEntry{}}
	var tcode, tname *string
	var mult *float64
	err := q.QueryRow(ctx,
		`SELECT c.name, c.points_balance, c.spend_12m, t.code, t.name, t.earn_multiplier::float8
		   FROM customers c LEFT JOIN member_tiers t ON t.id = c.tier_id WHERE c.id = $1`, customerID).
		Scan(&a.Name, &a.PointsBalance, &a.Spend12m, &tcode, &tname, &mult)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("customer not found")
	}
	if err != nil {
		return nil, err
	}
	a.Tier = TierOut{Code: "MEMBER", Name: "Thành viên", EarnMultiplier: 1}
	if tcode != nil {
		a.Tier = TierOut{Code: *tcode, Name: *tname, EarnMultiplier: *mult}
	}
	redeem := auth.SettingInt(ctx, q, "loyalty_redeem_vnd_per_point")
	if a.PointsBalance > 0 {
		a.PointsValue = a.PointsBalance * redeem
	}
	var nn *string
	var need *int64
	if err := q.QueryRow(ctx, `SELECT name, min_spend_12m FROM member_tiers WHERE min_spend_12m > $1 ORDER BY min_spend_12m LIMIT 1`, a.Spend12m).Scan(&nn, &need); err == nil {
		a.NextTier = &NextTier{Name: *nn, RemainingSpend: *need - a.Spend12m}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// Sắp hết hạn trong 30 ngày, theo FIFO như job hết hạn: khoản tiêu trừ vào earn cũ nhất trước.
	// expiring = max(0, Σearn(hạn <= hôm nay+30) − tiêu) − max(0, Σearn(hạn < hôm nay) − tiêu), chặn trên bởi số dư.
	l := now.In(vnZone)
	today := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
	var ep int64
	var ed *time.Time
	if err := q.QueryRow(ctx,
		`WITH s AS (
		   SELECT COALESCE(SUM(points) FILTER (WHERE type IN ('EARN','OPENING') AND points > 0 AND expires_at < $2::date), 0) AS past,
		          COALESCE(SUM(points) FILTER (WHERE type IN ('EARN','OPENING') AND points > 0 AND expires_at <= $2::date + 30), 0) AS upto,
		          COALESCE(-SUM(points) FILTER (WHERE points < 0 AND type <> 'EXPIRE'), 0) AS spent,
		          MIN(expires_at) FILTER (WHERE type IN ('EARN','OPENING') AND points > 0 AND expires_at >= $2::date) AS first_exp
		     FROM loyalty_ledger WHERE customer_id = $1)
		 SELECT GREATEST(0, GREATEST(0, upto - spent) - GREATEST(0, past - spent)), first_exp FROM s`, customerID, today).Scan(&ep, &ed); err != nil {
		return nil, err
	}
	if ep > 0 && ed != nil {
		a.ExpiringSoon = &Expiring{Points: min(ep, a.PointsBalance), Date: ed.Format("2006-01-02")}
		if a.ExpiringSoon.Points <= 0 {
			a.ExpiringSoon = nil
		}
	}
	rows, err := q.Query(ctx,
		`SELECT l.type::text, l.points, o.code, l.created_at FROM loyalty_ledger l LEFT JOIN orders o ON o.id = l.order_id
		  WHERE l.customer_id = $1 ORDER BY l.id DESC LIMIT 10`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e RecentEntry
		if err := rows.Scan(&e.Type, &e.Points, &e.OrderCode, &e.CreatedAt); err != nil {
			return nil, err
		}
		a.Recent = append(a.Recent, e)
	}
	return a, rows.Err()
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func (s *Service) hGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	a, err := LoadAccount(r.Context(), s.pool, id, s.Now())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, a)
	return nil
}

type adjustIn struct {
	Points *int64  `json:"points"`
	Note   *string `json:"note"`
}

func (s *Service) hAdjust(w http.ResponseWriter, r *http.Request) error {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return httpx.Unauthorized("authentication required")
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in adjustIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var errs []httpx.FieldError
	if in.Points == nil || *in.Points == 0 || *in.Points > maxAdjust || *in.Points < -maxAdjust {
		errs = append(errs, httpx.FieldError{Field: "points", Message: "non-zero integer, max 1000000 in absolute value"})
	}
	note := ""
	if in.Note != nil {
		note = strings.TrimSpace(*in.Note)
	}
	if l := len([]rune(note)); l < 3 || l > 500 {
		errs = append(errs, httpx.FieldError{Field: "note", Message: "required, 3..500 characters"})
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	ctx := r.Context()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var before int64
	if err := tx.QueryRow(ctx, `SELECT points_balance FROM customers WHERE id = $1 FOR UPDATE`, id).Scan(&before); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("customer not found")
		}
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO loyalty_ledger (customer_id, type, points, note, created_by) VALUES ($1,'ADJUST',$2,$3,$4)`, id, *in.Points, note, p.UserID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance + $2, updated_at = now() WHERE id = $1`, id, *in.Points); err != nil {
		return err
	}
	var ip any
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		ip = a.Addr().String()
	}
	b, _ := json.Marshal(map[string]any{"points": *in.Points, "balance_before": before, "balance_after": before + *in.Points, "note": note})
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,'loyalty.adjust','customer',$2,$3::jsonb,$4::inet)`, p.UserID, id, string(b), ip); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	a, err := LoadAccount(ctx, s.pool, id, s.Now())
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
	return nil
}
