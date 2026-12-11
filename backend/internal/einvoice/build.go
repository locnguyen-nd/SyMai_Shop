package einvoice

import (
	"context"
	"fmt"
)

// orderData là dữ liệu đơn đủ để dựng hóa đơn.
type orderData struct {
	ID            int64
	Code          string
	Total         int64
	ReturnedTotal int64
	Lines         []Line
	PaymentMethod string
}

// loadOrderData đọc đơn và dựng dòng hóa đơn theo số lượng CÒN LẠI sau các lần trả (BR-28/29).
// Tổng các dòng luôn bằng orders.total - orders.returned_amount; lệch thì trả lỗi (không gửi).
func loadOrderData(ctx context.Context, q querier, orderID int64) (*orderData, error) {
	d := &orderData{ID: orderID}
	if err := q.QueryRow(ctx, `SELECT code, total, returned_amount FROM orders WHERE id=$1`, orderID).Scan(&d.Code, &d.Total, &d.ReturnedTotal); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT p.sku, oi.product_name, oi.unit_name, oi.qty, oi.unit_price, oi.discount_amount,
		       COALESCE((SELECT sum(r.qty) FROM order_return_items r WHERE r.order_item_id = oi.id), 0)
		  FROM order_items oi JOIN products p ON p.id = oi.product_id
		 WHERE oi.order_id = $1 ORDER BY oi.id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []Line
	for rows.Next() {
		var l Line
		var qty, ret, disc int64
		if err := rows.Scan(&l.Code, &l.Name, &l.Unit, &qty, &l.UnitPrice, &disc, &ret); err != nil {
			return nil, err
		}
		rem := qty - ret
		if rem <= 0 {
			continue
		}
		l.Qty = rem
		l.Discount = disc * rem / qty // phần giảm giá dòng theo tỉ lệ số lượng còn lại
		gross := l.Qty * l.UnitPrice
		l.Amount = gross - l.Discount
		if l.UnitPrice == 0 || l.Amount <= 0 {
			l.Promo, l.UnitPrice, l.Discount, l.Amount = true, 0, 0, 0
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	target := d.Total - d.ReturnedTotal
	if target < 0 {
		target = 0
	}
	if err := allocate(lines, target); err != nil {
		return nil, fmt.Errorf("đơn %s: %w", d.Code, err)
	}
	d.Lines = lines
	d.PaymentMethod, err = paymentMethod(ctx, q, orderID)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// paymentMethod gộp phương thức thanh toán của đơn thành giá trị hóa đơn: TM | CK | TM/CK | KHAC (ghi nợ).
func paymentMethod(ctx context.Context, q querier, orderID int64) (string, error) {
	var m string
	err := q.QueryRow(ctx, `
		SELECT CASE
		  WHEN count(*) FILTER (WHERE method='DEBT') > 0 OR count(*) = 0 THEN 'KHAC'
		  WHEN count(*) FILTER (WHERE method='CASH') > 0 AND count(*) FILTER (WHERE method='BANK_TRANSFER') > 0 THEN 'TM/CK'
		  WHEN count(*) FILTER (WHERE method='BANK_TRANSFER') > 0 THEN 'CK'
		  ELSE 'TM' END
		  FROM payments WHERE order_id=$1 AND amount > 0`, orderID).Scan(&m)
	return m, err
}

// ErrAmountMismatch: tổng dòng không khớp tổng đơn sau khi phân bổ.
var ErrAmountMismatch = fmt.Errorf("tổng dòng hóa đơn không khớp tổng đơn")

// allocate phân bổ phần giảm giá cấp đơn (Σ net - target) vào các dòng tính tiền, tỉ lệ theo net, dư vào dòng lớn nhất.
func allocate(lines []Line, target int64) error {
	var sum int64
	for _, l := range lines {
		sum += l.Amount
	}
	extra := sum - target
	if extra < 0 {
		return ErrAmountMismatch
	}
	if extra == 0 {
		return nil
	}
	if sum == 0 {
		return ErrAmountMismatch
	}
	left, big := extra, -1
	for i := range lines {
		if lines[i].Promo {
			continue
		}
		if big < 0 || lines[i].Amount > lines[big].Amount {
			big = i
		}
		share := extra * lines[i].Amount / sum
		if share > lines[i].Amount {
			share = lines[i].Amount
		}
		lines[i].Discount += share
		lines[i].Amount -= share
		left -= share
	}
	if big < 0 || left > lines[big].Amount {
		return ErrAmountMismatch
	}
	lines[big].Discount += left
	lines[big].Amount -= left
	return nil
}

func sumLines(lines []Line) int64 {
	var s int64
	for _, l := range lines {
		s += l.Amount
	}
	return s
}

// loadFullLines dựng dòng theo toàn bộ đơn gốc (không trừ phần đã trả), dùng cho ADJUST giảm khi trả toàn bộ.
func loadFullLines(ctx context.Context, q querier, orderID int64) (*orderData, error) {
	d := &orderData{ID: orderID}
	if err := q.QueryRow(ctx, `SELECT code, total FROM orders WHERE id=$1`, orderID).Scan(&d.Code, &d.Total); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `
		SELECT p.sku, oi.product_name, oi.unit_name, oi.qty, oi.unit_price, oi.discount_amount
		  FROM order_items oi JOIN products p ON p.id = oi.product_id WHERE oi.order_id = $1 ORDER BY oi.id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l Line
		var disc int64
		if err := rows.Scan(&l.Code, &l.Name, &l.Unit, &l.Qty, &l.UnitPrice, &disc); err != nil {
			return nil, err
		}
		l.Discount = disc
		l.Amount = l.Qty*l.UnitPrice - disc
		if l.UnitPrice == 0 || l.Amount <= 0 {
			l.Promo, l.UnitPrice, l.Discount, l.Amount = true, 0, 0, 0
		}
		d.Lines = append(d.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := allocate(d.Lines, d.Total); err != nil {
		return nil, err
	}
	d.Total = sumLines(d.Lines)
	return d, nil
}
