package report

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const maxBatchProfitRows = 5000

// BatchProfitRow là 1 dòng /reports/batch-profit.
type BatchProfitRow struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	ProductID   *int64  `json:"product_id,omitempty"`
	BatchCode   *string `json:"batch_code"`
	ExpiryDate  *string `json:"expiry_date"`
	QtySoldBase int64   `json:"qty_sold_base"`
	Revenue     int64   `json:"revenue"`
	Cogs        int64   `json:"cogs"`
	GrossProfit int64   `json:"gross_profit"`
	MarginPct   float64 `json:"margin_pct"`
}

// BatchProfitTotals là tổng của các dòng trả về.
type BatchProfitTotals struct {
	Revenue     int64   `json:"revenue"`
	Cogs        int64   `json:"cogs"`
	GrossProfit int64   `json:"gross_profit"`
	MarginPct   float64 `json:"margin_pct"`
}

// BatchProfit là kết quả báo cáo.
type BatchProfit struct {
	Totals BatchProfitTotals `json:"totals"`
	Rows   []BatchProfitRow  `json:"rows"`

	// NextCursor chỉ có khi gọi với limit/cursor (offset trong danh sách dòng); totals luôn tính trên toàn bộ dòng.
	NextCursor *string `json:"next_cursor,omitempty"`
}

// BatchProfitQuery là tham số báo cáo.
type BatchProfitQuery struct {
	From, To     time.Time // ngày VN, gồm cả hai đầu
	GroupBy      string
	ProductID    int64 // 0 = tất cả
	NegativeOnly bool
}

func margin(gp, revenue int64) float64 {
	if revenue <= 0 {
		return 0
	}
	return float64(gp*10000/revenue) / 100 // làm tròn xuống 2 chữ số, tránh float hóa tiền
}

// BatchProfit tổng hợp v_batch_profit theo nhóm. Tiền là BIGINT VND; margin_pct chỉ là tỷ lệ hiển thị.
func (s *Service) BatchProfit(ctx context.Context, q BatchProfitQuery) (*BatchProfit, error) {
	var keyExpr, labelExpr, join, groupBy string
	extra := `NULL::text AS batch_code, NULL::text AS expiry_date, NULL::bigint AS product_id`
	switch q.GroupBy {
	case "batch":
		keyExpr, labelExpr = `v.batch_id::text`, `v.product_name`
		extra = `v.batch_code, to_char(v.expiry_date, 'YYYY-MM-DD'), v.product_id`
		groupBy = `v.batch_id, v.batch_code, v.expiry_date, v.product_id, v.product_name`
	case "product":
		keyExpr, labelExpr = `v.product_id::text`, `v.product_name`
		groupBy = `v.product_id, v.product_name`
	case "brand":
		keyExpr, labelExpr = `COALESCE(v.brand_id::text, '0')`, `COALESCE(br.name, '(Không thương hiệu)')`
		join = ` LEFT JOIN brands br ON br.id = v.brand_id`
		groupBy = `v.brand_id, br.name`
	case "supplier":
		keyExpr, labelExpr = `COALESCE(v.supplier_id::text, '0')`, `COALESCE(su.name, '(Không rõ NCC)')`
		join = ` LEFT JOIN suppliers su ON su.id = v.supplier_id`
		groupBy = `v.supplier_id, su.name`
	case "channel":
		keyExpr, labelExpr = `v.channel::text`, `v.channel::text`
		groupBy = `v.channel`
	case "promotion":
		keyExpr, labelExpr = `COALESCE(v.promotion_id::text, '0')`, `COALESCE(pr.name, '(Không khuyến mãi)')`
		join = ` LEFT JOIN promotions pr ON pr.id = v.promotion_id`
		groupBy = `v.promotion_id, pr.name`
	default:
		return nil, bad("group_by", "must be batch, product, brand, supplier, channel or promotion")
	}
	having, order := ``, ` ORDER BY SUM(v.revenue) DESC, 1`
	if q.NegativeOnly {
		having = ` HAVING SUM(v.revenue) - SUM(v.cogs) < 0`
		order = ` ORDER BY SUM(v.revenue) - SUM(v.cogs), 1`
	}
	sql := `SELECT ` + keyExpr + ` AS k, ` + labelExpr + ` AS label, ` + extra + `,
	               COALESCE(SUM(v.qty_sold_base),0)::bigint, COALESCE(SUM(v.revenue),0)::bigint, COALESCE(SUM(v.cogs),0)::bigint
	          FROM v_batch_profit v` + join + `
	         WHERE v.day BETWEEN $1 AND $2 AND ($3::bigint = 0 OR v.product_id = $3)
	         GROUP BY ` + groupBy + having + order + ` LIMIT ` + strconv.Itoa(maxBatchProfitRows)
	rows, err := s.pool.Query(ctx, sql, q.From, q.To, q.ProductID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &BatchProfit{Rows: []BatchProfitRow{}}
	for rows.Next() {
		var r BatchProfitRow
		if err := rows.Scan(&r.Key, &r.Label, &r.BatchCode, &r.ExpiryDate, &r.ProductID, &r.QtySoldBase, &r.Revenue, &r.Cogs); err != nil {
			return nil, err
		}
		r.GrossProfit = r.Revenue - r.Cogs
		r.MarginPct = margin(r.GrossProfit, r.Revenue)
		out.Totals.Revenue += r.Revenue
		out.Totals.Cogs += r.Cogs
		out.Rows = append(out.Rows, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out.Totals.GrossProfit = out.Totals.Revenue - out.Totals.Cogs
	out.Totals.MarginPct = margin(out.Totals.GrossProfit, out.Totals.Revenue)
	return out, nil
}

func parseRange(get func(string) string) (from, to time.Time, err error) {
	from, e := time.Parse("2006-01-02", get("from"))
	if e != nil {
		return from, to, bad("from", "required, YYYY-MM-DD")
	}
	to, e = time.Parse("2006-01-02", get("to"))
	if e != nil {
		return from, to, bad("to", "required, YYYY-MM-DD")
	}
	if to.Before(from) {
		return from, to, bad("to", "must not be before from")
	}
	if to.Sub(from) > maxRangeDays*24*time.Hour {
		return from, to, bad("to", "range too long (max 366 days)")
	}
	return from, to, nil
}

func bad(f, m string) error { return httpx.Validation(httpx.FieldError{Field: f, Message: m}) }

func (s *Service) handleBatchProfit(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	from, to, err := parseRange(q.Get)
	if err != nil {
		return err
	}
	bq := BatchProfitQuery{From: from, To: to, GroupBy: q.Get("group_by")}
	if bq.GroupBy == "" {
		bq.GroupBy = "batch"
	}
	if v := q.Get("product_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			return bad("product_id", "must be a positive integer")
		}
		bq.ProductID = id
	}
	if v := q.Get("negative_only"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return bad("negative_only", "must be true or false")
		}
		bq.NegativeOnly = b
	}
	format := q.Get("format")
	if format != "" && format != "json" && format != "xlsx" {
		return bad("format", "must be json or xlsx")
	}
	res, err := s.BatchProfit(r.Context(), bq)
	if err != nil {
		return err
	}
	if format != "xlsx" {
		pg, err := httpx.ParsePage(q, maxBatchProfitRows, 500)
		if err != nil {
			return err
		}
		lo, hi, next := pg.Window(len(res.Rows))
		res.Rows = res.Rows[lo:hi]
		res.NextCursor = next
		httpx.WriteJSON(w, http.StatusOK, res)
		return nil
	}
	header := []string{"Nhóm", "Tên", "Mã lô", "HSD", "SL bán (đơn vị gốc)", "Doanh thu", "Giá vốn", "Lãi gộp", "Biên lãi (%)"}
	data := [][]string{header}
	for _, row := range res.Rows {
		data = append(data, []string{row.Key, row.Label, deref(row.BatchCode), deref(row.ExpiryDate),
			strconv.FormatInt(row.QtySoldBase, 10), strconv.FormatInt(row.Revenue, 10), strconv.FormatInt(row.Cogs, 10),
			strconv.FormatInt(row.GrossProfit, 10), strconv.FormatFloat(row.MarginPct, 'f', 2, 64)})
	}
	data = append(data, []string{"TỔNG", "", "", "", "", strconv.FormatInt(res.Totals.Revenue, 10), strconv.FormatInt(res.Totals.Cogs, 10),
		strconv.FormatInt(res.Totals.GrossProfit, 10), strconv.FormatFloat(res.Totals.MarginPct, 'f', 2, 64)})
	buf, err := buildXLSX("Lãi theo lô", data, map[int]bool{4: true, 5: true, 6: true, 7: true, 8: true})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="batch-profit-`+bq.From.Format("20060102")+`-`+bq.To.Format("20060102")+`.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf)
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
