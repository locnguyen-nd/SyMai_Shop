package marketing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const flashPriority = 100 // flash sale thắng KM thường khi cùng đơn vị (BR-10)

type flashItemIn struct {
	UnitID           int64  `json:"unit_id"`
	SalePrice        *int64 `json:"sale_price"`
	QtyLimit         *int64 `json:"qty_limit"`
	PerCustomerLimit *int64 `json:"per_customer_limit"`
}

// FlashSaleInput là openapi FlashSaleInput (per_customer_limit lưu vào promotion_items.per_order_limit).
type flashIn struct {
	Name     *string       `json:"name"`
	StartsAt *time.Time    `json:"starts_at"`
	EndsAt   *time.Time    `json:"ends_at"`
	Items    []flashItemIn `json:"items"`
}

// flashEnabled: cờ feature_flags.flash_sale (chưa đặt = tắt).
func (s *Service) flashEnabled(ctx context.Context) bool {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key='feature_flags'`).Scan(&raw); err != nil {
		return false
	}
	var m map[string]bool
	return json.Unmarshal(raw, &m) == nil && m["flash_sale"]
}

func (s *Service) requireFlash(r *http.Request) error {
	if !s.flashEnabled(r.Context()) {
		return httpx.NotFound("flash sale is disabled (feature flag flash_sale)")
	}
	return nil
}

func (f *flashIn) toPromo() *promoIn {
	t := "FLASH_SALE"
	pr := flashPriority
	in := &promoIn{Name: f.Name, Type: &t, StartsAt: f.StartsAt, EndsAt: f.EndsAt, Priority: &pr}
	for _, it := range f.Items {
		in.Items = append(in.Items, promoItemIn{UnitID: it.UnitID, SalePrice: it.SalePrice, QtyLimit: it.QtyLimit, PerOrderLimit: it.PerCustomerLimit})
	}
	return in
}

func (s *Service) listFlash(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireFlash(r); err != nil {
		return err
	}
	return s.listByType(w, r, "FLASH_SALE")
}

func (s *Service) createFlash(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireFlash(r); err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in flashIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	return s.savePromoIn(w, r, p.UserID, 0, "FLASH_SALE", in.toPromo())
}

// putFlash: trước giờ bắt đầu sửa tự do; sau khi bắt đầu chỉ tăng qty_limit hoặc kết thúc sớm (ends_at <= hiện tại).
func (s *Service) putFlash(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireFlash(r); err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in flashIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	var starts, ends time.Time
	var name string
	err = s.pool.QueryRow(r.Context(), `SELECT starts_at, ends_at, name FROM promotions WHERE id=$1 AND type='FLASH_SALE'`, id).Scan(&starts, &ends, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("flash sale not found")
	}
	if err != nil {
		return err
	}
	if !s.Now().Before(starts) {
		// đã bắt đầu: tên, giờ bắt đầu, giá, danh sách đơn vị bất biến; ends_at chỉ được rút ngắn; qty_limit chỉ tăng
		if in.Name != nil && *in.Name != name {
			return conflict(CodePromotionInUse, "flash sale already started: name cannot change")
		}
		if in.StartsAt != nil && !in.StartsAt.Equal(starts) {
			return conflict(CodePromotionInUse, "flash sale already started: starts_at cannot change")
		}
		if in.EndsAt != nil && in.EndsAt.After(ends) {
			return conflict(CodePromotionInUse, "flash sale already started: ends_at can only be shortened")
		}
		if err := s.checkQtyOnlyIncrease(r.Context(), id, in.Items); err != nil {
			return err
		}
	}
	return s.savePromoIn(w, r, p.UserID, id, "FLASH_SALE", in.toPromo())
}

func (s *Service) checkQtyOnlyIncrease(ctx context.Context, id int64, items []flashItemIn) error {
	rows, err := s.pool.Query(ctx, `SELECT unit_id, sale_price, qty_limit::bigint FROM promotion_items WHERE promotion_id=$1`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type cur struct{ price, qty *int64 }
	curs := map[int64]cur{}
	for rows.Next() {
		var u int64
		var c cur
		if err := rows.Scan(&u, &c.price, &c.qty); err != nil {
			return err
		}
		curs[u] = c
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(items) != len(curs) {
		return conflict(CodePromotionInUse, "flash sale already started: items cannot change")
	}
	for _, it := range items {
		c, ok := curs[it.UnitID]
		if !ok || !sameInt(c.price, it.SalePrice) {
			return conflict(CodePromotionInUse, "flash sale already started: unit/price cannot change")
		}
		if it.QtyLimit != nil && c.qty != nil && *it.QtyLimit < *c.qty {
			return conflict(CodePromotionInUse, "flash sale already started: qty_limit can only increase")
		}
	}
	return nil
}

// deleteFlash: chưa bán → xóa; đã có đơn → kết thúc sớm (ends_at = now).
func (s *Service) deleteFlash(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireFlash(r); err != nil {
		return err
	}
	return s.removePromo(w, r, "FLASH_SALE")
}
