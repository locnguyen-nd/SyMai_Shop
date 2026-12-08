package marketing

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mã lỗi voucher.
const (
	CodeCodeExists    = "CODE_EXISTS"
	CodeVoucherInUse  = "VOUCHER_IN_USE"
	CodeLimitBelowUse = "LIMIT_BELOW_USED"
)

var voucherCodeRe = regexp.MustCompile(`^[A-Z0-9_-]{3,30}$`)

// VoucherOut là voucher cho admin. total_limit = vouchers.usage_limit (spec gọi total_limit).
type VoucherOut struct {
	ID              int64      `json:"id"`
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Kind            string     `json:"kind"`
	Value           int64      `json:"value"`
	MaxDiscount     *int64     `json:"max_discount"`
	MinOrder        int64      `json:"min_order"`
	TotalLimit      *int64     `json:"total_limit"`
	UsedCount       int64      `json:"used_count"`
	Remaining       *int64     `json:"remaining"`
	PerPhoneLimit   int64      `json:"per_phone_limit"`
	NewCustomerOnly bool       `json:"new_customer_only"`
	Channels        []string   `json:"channels"`
	IsPublic        bool       `json:"is_public"`
	StartsAt        time.Time  `json:"starts_at"`
	EndsAt          time.Time  `json:"ends_at"`
	IsActive        bool       `json:"is_active"`
	Redemptions     []Redeemed `json:"redemptions,omitempty"`
}

// Redeemed là một lượt dùng (SĐT che, chỉ giữ 4 số cuối).
type Redeemed struct {
	OrderCode  string     `json:"order_code"`
	Phone      string     `json:"phone"`
	Amount     int64      `json:"amount"`
	CreatedAt  time.Time  `json:"created_at"`
	ReleasedAt *time.Time `json:"released_at"`
}

type voucherIn struct {
	Code            *string    `json:"code"`
	Name            *string    `json:"name"`
	Kind            *string    `json:"kind"`
	Value           *int64     `json:"value"`
	MaxDiscount     *int64     `json:"max_discount"`
	MinOrder        *int64     `json:"min_order"`
	TotalLimit      *int64     `json:"total_limit"`
	PerPhoneLimit   *int64     `json:"per_phone_limit"`
	NewCustomerOnly *bool      `json:"new_customer_only"`
	Channels        []string   `json:"channels"`
	IsPublic        *bool      `json:"is_public"`
	StartsAt        *time.Time `json:"starts_at"`
	EndsAt          *time.Time `json:"ends_at"`
	IsActive        *bool      `json:"is_active"`
}

func (in *voucherIn) validate() error {
	if in.Code == nil {
		return bad("code", "required")
	}
	c := strings.ToUpper(strings.TrimSpace(*in.Code))
	if !voucherCodeRe.MatchString(c) {
		return bad("code", "3..30 characters A-Z, 0-9, _ or -")
	}
	in.Code = &c
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" || len([]rune(*in.Name)) > 150 {
		return bad("name", "required, max 150 characters")
	}
	n := strings.TrimSpace(*in.Name)
	in.Name = &n
	if in.Kind == nil || (*in.Kind != "PERCENT" && *in.Kind != "AMOUNT") {
		return bad("kind", "must be PERCENT or AMOUNT (shop does not charge shipping, so no FREESHIP)")
	}
	if in.Value == nil || *in.Value <= 0 {
		return bad("value", "must be > 0")
	}
	if *in.Kind == "PERCENT" && *in.Value > 100 {
		return bad("value", "percent must be 1..100")
	}
	if *in.Kind == "AMOUNT" && *in.Value > 100_000_000_000 {
		return bad("value", "too large")
	}
	if in.MaxDiscount != nil && (*in.MaxDiscount <= 0 || *in.Kind != "PERCENT") {
		return bad("max_discount", "only for PERCENT, must be > 0")
	}
	if in.MinOrder != nil && *in.MinOrder < 0 {
		return bad("min_order", "must be >= 0")
	}
	if in.TotalLimit != nil && *in.TotalLimit <= 0 {
		return bad("total_limit", "must be > 0")
	}
	if in.PerPhoneLimit != nil && *in.PerPhoneLimit <= 0 {
		return bad("per_phone_limit", "must be > 0")
	}
	if in.StartsAt == nil || in.EndsAt == nil || !in.EndsAt.After(*in.StartsAt) {
		return bad("ends_at", "starts_at and ends_at required, ends_at after starts_at")
	}
	if len(in.Channels) == 0 {
		in.Channels = []string{"WEB"}
	}
	seen := map[string]bool{}
	for _, c := range in.Channels {
		if (c != "WEB" && c != "POS") || seen[c] {
			return bad("channels", "values must be unique WEB or POS")
		}
		seen[c] = true
	}
	return nil
}

const voucherCols = `id, code::text, name, kind::text, value, max_discount, min_order, usage_limit, used_count, per_phone_limit, new_customer_only,
	channels::text[], is_public, starts_at, ends_at, is_active`

func scanVoucher(row pgx.Row) (VoucherOut, error) {
	var v VoucherOut
	var lim *int32
	var used, pp int32
	err := row.Scan(&v.ID, &v.Code, &v.Name, &v.Kind, &v.Value, &v.MaxDiscount, &v.MinOrder, &lim, &used, &pp, &v.NewCustomerOnly,
		&v.Channels, &v.IsPublic, &v.StartsAt, &v.EndsAt, &v.IsActive)
	v.UsedCount, v.PerPhoneLimit = int64(used), int64(pp)
	if lim != nil {
		l := int64(*lim)
		v.TotalLimit = &l
		r := l - v.UsedCount
		v.Remaining = &r
	}
	v.StartsAt, v.EndsAt = v.StartsAt.UTC(), v.EndsAt.UTC()
	return v, err
}

func (s *Service) listVouchers(w http.ResponseWriter, r *http.Request) error {
	limit, offset := listLimit(r)
	rows, err := s.pool.Query(r.Context(), `SELECT `+voucherCols+` FROM vouchers ORDER BY id DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []VoucherOut{}
	for rows.Next() {
		v, err := scanVoucher(rows)
		if err != nil {
			return err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Service) getVoucher(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	v, err := scanVoucher(s.pool.QueryRow(r.Context(), `SELECT `+voucherCols+` FROM vouchers WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("voucher not found")
	}
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(r.Context(),
		`SELECT o.code, right(vr.phone, 4), vr.amount, vr.created_at, vr.released_at FROM voucher_redemptions vr JOIN orders o ON o.id = vr.order_id
		  WHERE vr.voucher_id = $1 ORDER BY vr.id DESC LIMIT 200`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	v.Redemptions = []Redeemed{}
	for rows.Next() {
		var x Redeemed
		var last4 string
		if err := rows.Scan(&x.OrderCode, &last4, &x.Amount, &x.CreatedAt, &x.ReleasedAt); err != nil {
			return err
		}
		x.Phone = "******" + last4
		v.Redemptions = append(v.Redemptions, x)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, v)
	return nil
}

func codeExists(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

func (s *Service) createVoucher(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in voucherIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	pp, minO := int64(1), int64(0)
	if in.PerPhoneLimit != nil {
		pp = *in.PerPhoneLimit
	}
	if in.MinOrder != nil {
		minO = *in.MinOrder
	}
	boolOr := func(b *bool, d bool) bool {
		if b == nil {
			return d
		}
		return *b
	}
	var out VoucherOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		out, err = scanVoucher(tx.QueryRow(r.Context(),
			`INSERT INTO vouchers (code, name, kind, value, max_discount, min_order, usage_limit, per_phone_limit, new_customer_only, channels, is_public, starts_at, ends_at, is_active)
			 VALUES ($1,$2,$3::discount_kind,$4,$5,$6,$7,$8,$9,$10::text[]::order_channel[],$11,$12,$13,$14) RETURNING `+voucherCols,
			*in.Code, *in.Name, *in.Kind, *in.Value, in.MaxDiscount, minO, in.TotalLimit, pp, boolOr(in.NewCustomerOnly, false), in.Channels,
			boolOr(in.IsPublic, true), *in.StartsAt, *in.EndsAt, boolOr(in.IsActive, true)))
		if err != nil {
			if codeExists(err) {
				return conflict(CodeCodeExists, "voucher code already exists")
			}
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "voucher.create", "voucher", out.ID, out)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) putVoucher(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in voucherIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var out VoucherOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		cur, err := scanVoucher(tx.QueryRow(r.Context(), `SELECT `+voucherCols+` FROM vouchers WHERE id=$1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("voucher not found")
		}
		if err != nil {
			return err
		}
		if cur.UsedCount > 0 && (cur.Code != *in.Code || cur.Kind != *in.Kind) {
			return conflict(CodeVoucherInUse, "code and kind cannot change after the voucher has been used")
		}
		if in.TotalLimit != nil && *in.TotalLimit < cur.UsedCount {
			return conflict(CodeLimitBelowUse, "total_limit cannot be lower than used_count")
		}
		pp, minO := cur.PerPhoneLimit, cur.MinOrder
		if in.PerPhoneLimit != nil {
			pp = *in.PerPhoneLimit
		}
		if in.MinOrder != nil {
			minO = *in.MinOrder
		}
		nco, pub, act := cur.NewCustomerOnly, cur.IsPublic, cur.IsActive
		if in.NewCustomerOnly != nil {
			nco = *in.NewCustomerOnly
		}
		if in.IsPublic != nil {
			pub = *in.IsPublic
		}
		if in.IsActive != nil {
			act = *in.IsActive
		}
		out, err = scanVoucher(tx.QueryRow(r.Context(),
			`UPDATE vouchers SET code=$2, name=$3, kind=$4::discount_kind, value=$5, max_discount=$6, min_order=$7, usage_limit=$8, per_phone_limit=$9,
			        new_customer_only=$10, channels=$11::text[]::order_channel[], is_public=$12, starts_at=$13, ends_at=$14, is_active=$15
			  WHERE id=$1 RETURNING `+voucherCols,
			id, *in.Code, *in.Name, *in.Kind, *in.Value, in.MaxDiscount, minO, in.TotalLimit, pp, nco, in.Channels, pub, *in.StartsAt, *in.EndsAt, act))
		if err != nil {
			if codeExists(err) {
				return conflict(CodeCodeExists, "voucher code already exists")
			}
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "voucher.update", "voucher", id, out)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// deleteVoucher: chưa từng dùng → xóa; đã dùng → vô hiệu (is_active=false).
func (s *Service) deleteVoucher(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var used int32
		err := tx.QueryRow(r.Context(), `SELECT used_count FROM vouchers WHERE id=$1 FOR UPDATE`, id).Scan(&used)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("voucher not found")
		}
		if err != nil {
			return err
		}
		var red bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM voucher_redemptions WHERE voucher_id=$1) OR EXISTS (SELECT 1 FROM orders WHERE voucher_id=$1)`, id).Scan(&red); err != nil {
			return err
		}
		action := "voucher.delete"
		if used > 0 || red {
			action = "voucher.disable"
			_, err = tx.Exec(r.Context(), `UPDATE vouchers SET is_active=false WHERE id=$1`, id)
		} else {
			_, err = tx.Exec(r.Context(), `DELETE FROM vouchers WHERE id=$1`, id)
		}
		if err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, action, "voucher", id, map[string]any{"used_count": used})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
