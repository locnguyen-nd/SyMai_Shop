package einvoice

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/order"
)

func cleanBuyer(b Buyer) Buyer {
	return Buyer{Name: strings.TrimSpace(b.Name), TaxCode: strings.TrimSpace(b.TaxCode), Address: strings.TrimSpace(b.Address),
		Email: strings.TrimSpace(b.Email), Phone: strings.TrimSpace(b.Phone)}
}

// CompleteHook là order.Hook: khi đơn COMPLETED (POS lúc bán, web lúc hoàn tất) đưa vào hàng đợi hóa đơn theo chế độ.
// Không bao giờ làm hỏng đơn (lỗi bị nuốt trong savepoint).
func (s *Service) CompleteHook() order.Hook {
	return func(ctx context.Context, tx pgx.Tx, o *order.Order) error {
		if o == nil || o.Total <= 0 {
			return nil
		}
		if cfg, err := s.hookConfig(ctx, tx); err != nil || !cfg.Active() {
			return nil // tắt: không phát sinh thêm truy vấn nào
		}
		wanted := false
		var buyer *Buyer
		if r := o.Einvoice; r != nil {
			wanted = r.Wanted
			b := cleanBuyer(Buyer{Name: r.Name, TaxCode: r.TaxCode, Address: r.Address, Email: r.Email})
			if wanted {
				buyer = &b
				bj, _ := json.Marshal(b)
				if _, err := tx.Exec(ctx, `UPDATE orders SET einvoice_wanted=true, einvoice_buyer=$2 WHERE id=$1`, o.ID, bj); err != nil {
					return nil
				}
			}
		} else {
			// đơn web: yêu cầu đã lưu lúc đặt hàng
			_ = tx.QueryRow(ctx, `SELECT einvoice_wanted FROM orders WHERE id=$1`, o.ID).Scan(&wanted)
		}
		_, err := s.EnqueueIssue(ctx, tx, o.ID, wanted, buyer, nil)
		return err
	}
}

// ReturnHook là order.ReturnHook: sau trả hàng sinh hóa đơn thay thế (trả một phần) hoặc điều chỉnh giảm (trả toàn bộ).
// Không đổi số điểm thu hồi.
func (s *Service) ReturnHook() order.ReturnHook {
	return func(ctx context.Context, tx pgx.Tx, r *order.ReturnCtx) (int64, error) {
		return 0, s.EnqueueReplace(ctx, tx, r.OrderID, r.ReturnID, r.FullReturn, nil)
	}
}
