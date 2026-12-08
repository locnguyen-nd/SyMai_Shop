package order

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/promo"
)

// Mã lỗi quà tặng ở đơn POS/trả hàng.
const (
	CodeGiftReturnRequired = "GIFT_RETURN_REQUIRED"
	CodeGiftSwapMismatch   = "GIFT_SWAP_VALUE_MISMATCH"
)

// loadSwapUnit đọc đơn vị dùng để đổi quà; từ chối SP promo_excluded (ND100) hoặc ngừng bán.
func loadSwapUnit(ctx context.Context, tx pgx.Tx, unitID int64) (unitRow, error) {
	var u unitRow
	var excluded bool
	var factor int32
	err := tx.QueryRow(ctx,
		`SELECT u.id, u.product_id, u.name, u.factor, u.price, p.name, p.is_active, p.promo_excluded
		   FROM product_units u JOIN products p ON p.id = u.product_id WHERE u.id = $1`, unitID).
		Scan(&u.ID, &u.ProductID, &u.UnitName, &factor, &u.Price, &u.Product, &u.Active, &excluded)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !u.Active) {
		return u, fieldErr("gift_overrides.unit_id", "swap unit not found or inactive")
	}
	if err != nil {
		return u, err
	}
	if excluded {
		e := httpx.Validation(httpx.FieldError{Field: "gift_overrides.unit_id", Message: "product is excluded from promotions (promo_excluded)"})
		e.Code = promo.CodePromoExcludedProd
		return u, e
	}
	u.Factor, u.Sellable = int64(factor), true
	return u, nil
}

// applyGiftOverrides áp REMOVE/SWAP của thu ngân lên quà engine tính. Mỗi thao tác cần token GIFT_REMOVE (OWNER tự duyệt).
// Trả danh sách quà cuối, các KM còn áp (để cộng gift_given) và audit.
func (s *Service) applyGiftOverrides(ctx context.Context, tx pgx.Tx, p auth.Principal, in *PosOrderInput, res *promo.Result,
	swap map[int64]unitRow) ([]promo.GiftLine, []promo.Applied, []approvalAudit, error) {
	gifts := append([]promo.GiftLine(nil), res.Gifts...)
	applied := append([]promo.Applied(nil), res.Applied...)
	var audits []approvalAudit
	for i, ov := range in.GiftOverrides {
		f := fmt.Sprintf("gift_overrides[%d]", i)
		var mine, rest []promo.GiftLine
		for _, g := range gifts {
			if g.PromotionID == ov.PromotionID {
				mine = append(mine, g)
			} else {
				rest = append(rest, g)
			}
		}
		if len(mine) == 0 {
			return nil, nil, nil, fieldErr(f+".promotion_id", "promotion gives no gift for this order")
		}
		var approver int64
		if canBypass(p.Role) {
			approver = p.UserID
		} else if tok := strings.TrimSpace(ov.ApprovalToken); tok != "" {
			ap, err := consumeApproval(ctx, tx, tok, ActionGiftRemove)
			switch {
			case err == nil:
				approver = ap
			case errors.Is(err, errApprovalInvalid):
			default:
				return nil, nil, nil, err
			}
		}
		if approver == 0 {
			e := httpx.New(403, CodeApprovalRequired, "Cần quản lý duyệt",
				fmt.Sprintf("approval_token for %s required to %s the gift", ActionGiftRemove, strings.ToLower(ov.Action)))
			e.Meta = map[string]any{"actions": []string{ActionGiftRemove}, "promotion_id": ov.PromotionID}
			return nil, nil, nil, e
		}
		switch ov.Action {
		case "REMOVE":
			gifts = rest
			kept := applied[:0]
			for _, a := range applied {
				if a.PromotionID != ov.PromotionID {
					kept = append(kept, a)
				}
			}
			applied = kept
			audits = append(audits, approvalAudit{action: "order.gift_remove", approver: approver, itemIdx: -1})
		case "SWAP":
			u := swap[ov.UnitID]
			var oldValue int64
			for _, g := range mine {
				oldValue += g.Qty * g.RetailPrice
			}
			qty := ov.Qty
			if qty == 0 && u.Price > 0 && oldValue%u.Price == 0 {
				qty = oldValue / u.Price
			}
			if qty <= 0 || qty*u.Price != oldValue {
				e := httpx.Validation(httpx.FieldError{Field: f + ".qty", Message: fmt.Sprintf("swapped gift must keep the same retail value (%d)", oldValue)})
				e.Code = CodeGiftSwapMismatch
				return nil, nil, nil, e
			}
			gifts = append(rest, promo.GiftLine{PromotionID: ov.PromotionID, PromotionName: mine[0].PromotionName, ProductID: u.ProductID,
				ProductName: u.Product, UnitID: u.ID, UnitName: u.UnitName, Factor: u.Factor, Qty: qty, Times: mine[0].Times, RetailPrice: u.Price})
			audits = append(audits, approvalAudit{action: "order.gift_swap", approver: approver, itemIdx: -1})
		}
	}
	return gifts, applied, audits, nil
}
