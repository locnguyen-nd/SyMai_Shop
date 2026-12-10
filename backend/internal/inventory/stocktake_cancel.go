package inventory

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// CodeStocktakeNotCancellable: phiên đã APPLIED/CANCELLED (mã dự kiến trong openapi).
const CodeStocktakeNotCancellable = "STOCKTAKE_NOT_CANCELLABLE"

// CancelStocktake hủy phiên COUNTING/REVIEW -> CANCELLED. Không sinh điều chỉnh tồn; phiên không còn COUNTING nên
// phạm vi được giải phóng (BR-16 chỉ xét phiên COUNTING). Khóa dòng stocktakes FOR UPDATE nên tuần tự hóa với apply/submit.
func (s *Service) CancelStocktake(ctx context.Context, p auth.Principal, id int64, ip *netip.Addr) (*Stocktake, error) {
	var out *Stocktake
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status::text FROM stocktakes WHERE id=$1 FOR UPDATE`, id).Scan(&status); err != nil {
			return notFoundOr(err, "stocktake")
		}
		if status != "COUNTING" && status != "REVIEW" {
			return httpx.Conflict(CodeStocktakeNotCancellable, "Phiên kiểm không thể hủy", "stocktake is "+status)
		}
		if _, err := tx.Exec(ctx, `UPDATE stocktakes SET status='CANCELLED' WHERE id=$1`, id); err != nil {
			return err
		}
		after, _ := json.Marshal(map[string]any{"from": status})
		var ipArg any
		if ip != nil {
			ipArg = ip.String()
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,'stocktake.cancel','stocktake',$2,$3::jsonb,$4::inet)`,
			p.UserID, id, string(after), ipArg); err != nil {
			return err
		}
		var err error
		out, err = loadStocktake(ctx, tx, id)
		return err
	})
	return out, err
}

// CancelStocktake: POST /inventory/stocktakes/{id}/cancel (OWNER).
func (h *Handler) CancelStocktake(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var ip *netip.Addr
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		x := a.Addr()
		ip = &x
	}
	st, err := h.Svc.CancelStocktake(r.Context(), p, id, ip)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, st)
	return nil
}
