package receiptscan

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/receiptscan/provider"
)

type matchResult struct {
	productID *int64
	unitID    *int64
	score     *float64
	status    string
	cost      int64
	expiry    string
	warnings  []string
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// match khớp 1 dòng OCR với sản phẩm: mã vạch trước, rồi pg_trgm trên tên (cộng điểm nếu SP đã nhập từ NCC này).
func (s *Service) match(ctx context.Context, db querier, supplierID *int64, l provider.Line, pct int64, today time.Time) (matchResult, error) {
	r := matchResult{status: "UNMATCHED", cost: l.UnitCost, warnings: append([]string{}, l.Warnings...)}
	var pid, uid int64
	var score float64
	found := false
	if bc := strings.TrimSpace(l.Barcode); bc != "" {
		err := db.QueryRow(ctx, `SELECT pu.product_id, pu.id FROM barcodes b JOIN product_units pu ON pu.id=b.unit_id WHERE b.code=$1`, bc).Scan(&pid, &uid)
		if err == nil {
			found, score = true, 1
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return r, err
		}
	}
	if !found {
		err := db.QueryRow(ctx, `
WITH q AS (SELECT lower(f_unaccent($1::text)) AS n)
SELECT p.id,
       LEAST(1.0, (similarity(p.search_text, q.n) + word_similarity(q.n, p.search_text)) / 2
             + CASE WHEN $2::bigint IS NOT NULL AND EXISTS (SELECT 1 FROM v_last_receipt_item li WHERE li.product_id=p.id AND li.supplier_id=$2) THEN 0.1 ELSE 0 END)::float8 AS sc
FROM products p, q
WHERE p.is_active AND p.search_text % q.n OR p.search_text ILIKE '%' || q.n || '%'
ORDER BY sc DESC, p.id LIMIT 1`, l.Name, supplierID).Scan(&pid, &score)
		if err == nil {
			found = true
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return r, err
		}
	}
	if !found {
		return r, nil
	}
	r.productID = &pid
	sc := math.Round(score*100) / 100
	r.score = &sc
	if score >= matchedScore {
		r.status = "MATCHED"
	}
	// Đơn vị: theo mã vạch → theo chữ ĐVT trên phiếu → đơn vị lần nhập trước → đơn vị gốc.
	if uid == 0 && l.Unit != "" {
		_ = db.QueryRow(ctx, `SELECT id FROM product_units WHERE product_id=$1 AND lower(f_unaccent(name)) = lower(f_unaccent($2)) LIMIT 1`, pid, l.Unit).Scan(&uid)
	}
	last, err := s.lastReceipt(ctx, db, pid, supplierID)
	if err != nil {
		return r, err
	}
	if uid == 0 && last != nil {
		uid = last.unitID
	}
	if uid == 0 {
		if err := db.QueryRow(ctx, `SELECT id FROM product_units WHERE product_id=$1 ORDER BY is_base DESC, id LIMIT 1`, pid).Scan(&uid); err != nil {
			return r, err
		}
	}
	r.unitID = &uid
	if last != nil && last.unitID == uid {
		if r.cost <= 0 {
			r.cost = last.cost
		}
		if l.ExpiryDate == "" && last.shelfDays != nil {
			var track bool
			if err := db.QueryRow(ctx, `SELECT track_expiry FROM products WHERE id=$1`, pid).Scan(&track); err != nil {
				return r, err
			}
			if track {
				r.expiry = today.AddDate(0, 0, *last.shelfDays).Format("2006-01-02")
				r.warnings = append(r.warnings, "EXPIRY_SUGGESTED")
			}
		}
	}
	if l.ExpiryDate != "" {
		r.expiry = l.ExpiryDate
	}
	r.warnings = append(r.warnings, assess(last, uid, l.Qty, r.cost, pct)...)
	return r, nil
}

type lastRow struct {
	unitID    int64
	qty       int64
	cost      int64
	shelfDays *int
}

func (s *Service) lastReceipt(ctx context.Context, db querier, productID int64, supplierID *int64) (*lastRow, error) {
	var l lastRow
	err := db.QueryRow(ctx, `SELECT unit_id, qty::bigint, unit_cost, shelf_days FROM v_last_receipt_item
		WHERE product_id=$1 AND ($2::bigint IS NULL OR supplier_id=$2)
		ORDER BY (supplier_id IS NOT DISTINCT FROM $2::bigint) DESC, completed_at DESC LIMIT 1`, productID, supplierID).Scan(&l.unitID, &l.qty, &l.cost, &l.shelfDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

// assess trả cờ cảnh báo: giá lệch > pct% so với lần nhập trước (cùng đơn vị), số lượng bất thường.
func assess(last *lastRow, unitID int64, qty float64, cost int64, pct int64) []string {
	var w []string
	if last != nil && last.unitID == unitID && last.cost > 0 && cost > 0 {
		if math.Abs(float64(cost-last.cost))*100 > float64(last.cost)*float64(pct) {
			w = append(w, "PRICE_VARIANCE")
		}
	}
	if qty != math.Trunc(qty) {
		w = append(w, "QTY_FRACTION")
	}
	if qty > 10000 || (last != nil && last.unitID == unitID && last.qty > 0 && qty > 5*float64(last.qty)) {
		w = append(w, "QTY_ABNORMAL")
	}
	return w
}

// syncDraft tạo/cập nhật phiếu nhập DRAFT từ các dòng MATCHED/CONFIRMED (không bao giờ COMPLETED, BR-23).
func (s *Service) syncDraft(ctx context.Context, tx pgx.Tx, scanID, userID int64) error {
	var receiptID *int64
	var supplierID *int64
	if err := tx.QueryRow(ctx, `SELECT receipt_id, supplier_id FROM receipt_scans WHERE id=$1`, scanID).Scan(&receiptID, &supplierID); err != nil {
		return err
	}
	if receiptID == nil {
		code, err := nextCode(ctx, tx, s.Now())
		if err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(ctx, `INSERT INTO goods_receipts (code, supplier_id, note, created_by, scan_id) VALUES ($1,$2,$3,$4,$5) RETURNING id`,
			code, supplierID, fmt.Sprintf("Từ ảnh phiếu NCC #%d (OCR, cần rà soát)", scanID), userID, scanID).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE receipt_scans SET receipt_id=$2 WHERE id=$1`, scanID, id); err != nil {
			return err
		}
		receiptID = &id
	} else {
		var st string
		if err := tx.QueryRow(ctx, `SELECT status::text FROM goods_receipts WHERE id=$1 FOR UPDATE`, *receiptID).Scan(&st); err != nil {
			return err
		}
		if st != "DRAFT" {
			return httpx.Conflict("RECEIPT_NOT_DRAFT", "Phiếu nhập đã xử lý", "phiếu nháp từ ảnh đã được xác nhận hoặc hủy, không sửa được")
		}
		if _, err := tx.Exec(ctx, `UPDATE goods_receipts SET supplier_id=$2 WHERE id=$1`, *receiptID, supplierID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM goods_receipt_items WHERE receipt_id=$1`, *receiptID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO goods_receipt_items (receipt_id, product_id, unit_id, qty, base_qty, unit_cost, batch_code, expiry_date)
SELECT $1, l.product_id, l.unit_id, x.q, x.q * u.factor, COALESCE(l.unit_cost,0), COALESCE(NULLIF(trim(l.batch_code),''),'NOLOT'), l.expiry_date
FROM receipt_scan_lines l
JOIN product_units u ON u.id = l.unit_id AND u.product_id = l.product_id
CROSS JOIN LATERAL (SELECT GREATEST(1, round(COALESCE(l.qty,1))::int) AS q) x
WHERE l.scan_id=$2 AND l.status IN ('MATCHED','CONFIRMED') AND l.product_id IS NOT NULL
  AND x.q::bigint * u.factor <= 2147483647
ORDER BY l.line_no`, *receiptID, scanID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE goods_receipts SET total_amount = COALESCE((SELECT SUM(qty*unit_cost) FROM goods_receipt_items WHERE receipt_id=$1),0) WHERE id=$1`, *receiptID)
	return err
}

// nextCode sinh mã PN<yyMMdd><NNNN> an toàn đồng thời (cùng khóa advisory với inventory).
func nextCode(ctx context.Context, tx pgx.Tx, now time.Time) (string, error) {
	day := "PN" + now.In(vnZone).Format("060102")
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "code:"+day); err != nil {
		return "", err
	}
	var n int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MAX(substring(code from %d)::int), 0) + 1 FROM goods_receipts WHERE code LIKE $1 AND code ~ $2`, len(day)+1),
		day+"%", "^"+day+`\d+$`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", day, n), nil
}
