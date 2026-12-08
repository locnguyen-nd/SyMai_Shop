// Package promo: chương trình C "Tặng quà khi mua" (TASK-P-01, spec promo-gifts-lucky-draw.md mục 4 và 12).
//
// Engine Apply dùng chung cho store quote/order và POS quote/checkout. Server là nguồn đúng: client chỉ hiển thị.
//
// Thứ tự khóa khi Apply chạy trong TX tạo đơn (người gọi giữ đúng thứ tự):
// product_stock (id tăng dần, kể cả sản phẩm quà: dùng GiftProductIDs trước) -> promotions (FOR UPDATE, id tăng dần,
// chỉ các KM thực sự áp) -> promotion_items (store) -> ... -> daily_counters.
package promo

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Mã lỗi/cảnh báo.
const (
	CodeGiftOutOfStock     = "GIFT_OUT_OF_STOCK" // 409: on_gift_out=BLOCK mà hết quà
	CodePromotionInUse     = "PROMOTION_IN_USE"  // 409
	CodePromoExcludedProd  = "PROMO_EXCLUDED_PRODUCT"
	WarnGiftOut            = "GIFT_OUT"
	WarnGiftValueOver50Pct = "GIFT_VALUE_OVER_50PCT"
)

// Querier là phần chung của pool và tx.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CartLine là một dòng giỏ (đơn vị bán). Thành tiền = Qty*UnitPrice - Discount.
type CartLine struct {
	UnitID    int64
	Qty       int64
	UnitPrice int64
	Discount  int64
}

func (l CartLine) amount() int64 { return l.Qty*l.UnitPrice - l.Discount }

// GiftLine là một dòng quà do engine tính.
type GiftLine struct {
	PromotionID   int64
	PromotionName string
	ProductID     int64
	ProductName   string
	UnitID        int64
	UnitName      string
	Factor        int64
	Qty           int64 // số lượng theo đơn vị quà (đã nhân k)
	Times         int64 // k: số lần áp KM
	RetailPrice   int64 // giá bán lẻ 1 đơn vị quà (để trừ khi không trả quà, đổi quà)
	ImageKey      string
}

// Hint gợi ý "mua thêm để nhận quà".
type Hint struct {
	PromotionID   int64  `json:"promotion_id"`
	PromotionName string `json:"promotion_name"`
	Message       string `json:"message"`
	MissingQty    *int64 `json:"missing_qty"`
	MissingAmount *int64 `json:"missing_amount"`
	UnitID        *int64 `json:"unit_id"`
}

// Warning cảnh báo không chặn (GIFT_OUT).
type Warning struct {
	Code        string `json:"code"`
	PromotionID int64  `json:"promotion_id"`
	Message     string `json:"message"`
}

// Applied là một KM đã áp (để Record cộng gift_given).
type Applied struct {
	PromotionID int64
	Times       int64
}

// Result là kết quả Apply.
type Result struct {
	Gifts    []GiftLine
	Hints    []Hint
	Warnings []Warning
	Applied  []Applied
}

// GiftBaseQty trả tổng số lượng đơn vị gốc cần cho từng sản phẩm quà.
func (r *Result) GiftBaseQty() map[int64]int64 {
	out := map[int64]int64{}
	for _, g := range r.Gifts {
		out[g.ProductID] += g.Qty * g.Factor
	}
	return out
}

type options struct {
	ignoreStock bool
	lock        bool
	noReserved  bool
}

// Option tùy chỉnh Apply.
type Option func(*options)

// IgnoreStock bỏ qua kiểm tồn/quota (dùng để dò danh sách sản phẩm quà ứng viên trước khi khóa kho).
func IgnoreStock() Option { return func(o *options) { o.ignoreStock = true } }

// WithLock khóa promotions FOR UPDATE (id tăng dần) cho các KM thực sự áp; chỉ dùng trong TX tạo đơn.
func WithLock() Option { return func(o *options) { o.lock = true } }

// IgnoreReserved không trừ hàng đang giữ chỗ khi kiểm tồn quà (POS bán xuất kho ngay, không qua giữ chỗ).
func IgnoreReserved() Option { return func(o *options) { o.noReserved = true } }

type cond struct {
	unitID, minQty        int64
	productName, unitName string
}

type giftDef struct {
	unitID, qty, productID, factor, price int64
	unitName, productName, imageKey       string
	excluded, active                      bool
}

type promoDef struct {
	id         int64
	name       string
	priority   int64
	minOrder   int64
	repeatable bool
	maxRepeat  int64
	quota      *int64
	given      int64
	onOut      string
	conds      []cond
	gifts      []giftDef
}

type unitInfo struct {
	productID, factor int64
	excluded          bool
}

const promoCols = `p.id, p.name, p.priority, p.min_order_amount, p.repeatable, p.max_repeat, p.gift_quota, p.gift_given, p.on_gift_out`

func scanPromo(rows pgx.Rows) (*promoDef, error) {
	var d promoDef
	var prio, maxRep int32
	var quota *int32
	var given int32
	if err := rows.Scan(&d.id, &d.name, &prio, &d.minOrder, &d.repeatable, &maxRep, &quota, &given, &d.onOut); err != nil {
		return nil, err
	}
	d.priority, d.maxRepeat, d.given = int64(prio), int64(maxRep), int64(given)
	if quota != nil {
		v := int64(*quota)
		d.quota = &v
	}
	return &d, nil
}

// loadDefs nạp điều kiện + quà cho các KM (3 truy vấn cố định, không N+1).
func loadDefs(ctx context.Context, q Querier, defs []*promoDef) error {
	if len(defs) == 0 {
		return nil
	}
	ids := make([]int64, len(defs))
	byID := map[int64]*promoDef{}
	for i, d := range defs {
		ids[i] = d.id
		byID[d.id] = d
	}
	rows, err := q.Query(ctx,
		`SELECT c.promotion_id, c.unit_id, c.min_qty, pr.name, u.name
		   FROM promotion_buy_conditions c JOIN product_units u ON u.id = c.unit_id JOIN products pr ON pr.id = u.product_id
		  WHERE c.promotion_id = ANY($1) ORDER BY c.id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid int64
		var c cond
		var mq int32
		if err := rows.Scan(&pid, &c.unitID, &mq, &c.productName, &c.unitName); err != nil {
			rows.Close()
			return err
		}
		c.minQty = int64(mq)
		byID[pid].conds = append(byID[pid].conds, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = q.Query(ctx,
		`SELECT g.promotion_id, g.unit_id, g.qty, u.product_id, u.factor, u.price, u.name, pr.name,
		        COALESCE(pr.images -> 0 ->> 'key', ''), pr.promo_excluded, pr.is_active
		   FROM promotion_gifts g JOIN product_units u ON u.id = g.unit_id JOIN products pr ON pr.id = u.product_id
		  WHERE g.promotion_id = ANY($1) ORDER BY g.id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var pid int64
		var g giftDef
		var qty, factor int32
		if err := rows.Scan(&pid, &g.unitID, &qty, &g.productID, &factor, &g.price, &g.unitName, &g.productName, &g.imageKey, &g.excluded, &g.active); err != nil {
			rows.Close()
			return err
		}
		g.qty, g.factor = int64(qty), int64(factor)
		byID[pid].gifts = append(byID[pid].gifts, g)
	}
	rows.Close()
	return rows.Err()
}

func loadUnits(ctx context.Context, q Querier, cart []CartLine) (map[int64]unitInfo, error) {
	ids := make([]int64, 0, len(cart))
	for _, l := range cart {
		ids = append(ids, l.UnitID)
	}
	out := map[int64]unitInfo{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx,
		`SELECT u.id, u.product_id, u.factor, p.promo_excluded FROM product_units u JOIN products p ON p.id = u.product_id WHERE u.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var ui unitInfo
		var f int32
		if err := rows.Scan(&id, &ui.productID, &f, &ui.excluded); err != nil {
			return nil, err
		}
		ui.factor = int64(f)
		out[id] = ui
	}
	return out, rows.Err()
}

// cartStats gom số lượng theo unit và tổng tiền hàng của các dòng không bị promo_excluded.
func cartStats(cart []CartLine, units map[int64]unitInfo) (qty map[int64]int64, total int64) {
	qty = map[int64]int64{}
	for _, l := range cart {
		if l.Qty <= 0 || units[l.UnitID].excluded {
			continue
		}
		qty[l.UnitID] += l.Qty
		total += l.amount()
	}
	return qty, total
}

// repeats tính k = số lần áp KM và điều kiện còn thiếu (đầu tiên) khi k = 0.
func (d *promoDef) repeats(qty map[int64]int64, total int64) (k int64, missQty *int64, missUnit *int64, missAmount *int64, partial bool) {
	if len(d.conds) == 0 && d.minOrder <= 0 {
		return 0, nil, nil, nil, false // KM không có điều kiện: không bao giờ áp
	}
	k = -1
	atMost := func(v int64) {
		if k < 0 || v < k {
			k = v
		}
	}
	for _, c := range d.conds {
		have := qty[c.unitID]
		if have > 0 {
			partial = true
		}
		atMost(have / c.minQty)
		if have < c.minQty && missQty == nil {
			m, u := c.minQty-have, c.unitID
			missQty, missUnit = &m, &u
		}
	}
	if d.minOrder > 0 {
		if len(d.conds) == 0 && total > 0 {
			partial = true
		}
		atMost(total / d.minOrder)
		if total < d.minOrder {
			m := d.minOrder - total
			missAmount = &m
		}
	}
	limit := int64(1)
	if d.repeatable && d.maxRepeat > 1 {
		limit = d.maxRepeat
	}
	if k > limit {
		k = limit
	}
	if k < 0 {
		k = 0
	}
	return k, missQty, missUnit, missAmount, partial
}

func fmtVND(v int64) string {
	s := fmt.Sprintf("%d", v)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return b.String() + "đ"
}

// GiftSummary mô tả quà: "1 Khăn + 2 Túi".
func (d *promoDef) giftSummary() string {
	parts := make([]string, 0, len(d.gifts))
	for _, g := range d.gifts {
		parts = append(parts, fmt.Sprintf("%d %s", g.qty, g.productName))
	}
	return strings.Join(parts, " + ")
}

func (d *promoDef) hintMessage(missQty, missAmount *int64, unitName, productName string) string {
	switch {
	case missQty != nil && missAmount != nil:
		return fmt.Sprintf("Mua thêm %d %s %s và đủ %s để nhận %s", *missQty, unitName, productName, fmtVND(d.minOrder), d.giftSummary())
	case missQty != nil:
		return fmt.Sprintf("Mua thêm %d %s %s để nhận %s", *missQty, unitName, productName, d.giftSummary())
	case missAmount != nil:
		return fmt.Sprintf("Mua thêm %s để nhận %s", fmtVND(*missAmount), d.giftSummary())
	}
	return ""
}

func (d *promoDef) unitLabel(unitID int64) (unit, product string) {
	for _, c := range d.conds {
		if c.unitID == unitID {
			return c.unitName, c.productName
		}
	}
	return "", ""
}

func (d *promoDef) usable() bool {
	if len(d.gifts) == 0 {
		return false
	}
	for _, g := range d.gifts {
		if g.excluded || !g.active {
			return false
		}
	}
	return true
}

// Apply tính quà cho giỏ ở kênh channel ("WEB" | "POS"). Lỗi 409 GIFT_OUT_OF_STOCK nếu KM BLOCK mà hết quà.
func Apply(ctx context.Context, q Querier, channel string, cart []CartLine, opts ...Option) (*Result, error) {
	var o options
	for _, f := range opts {
		f(&o)
	}
	res := &Result{}
	rows, err := q.Query(ctx,
		`SELECT `+promoCols+` FROM promotions p
		  WHERE p.type = 'GIFT' AND p.is_active AND $1::order_channel = ANY(p.channels) AND p.starts_at <= now() AND p.ends_at > now()
		  ORDER BY p.priority DESC, p.id`, channel)
	if err != nil {
		return nil, err
	}
	var defs []*promoDef
	for rows.Next() {
		d, err := scanPromo(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		defs = append(defs, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(defs) == 0 || len(cart) == 0 {
		return res, nil
	}
	if err := loadDefs(ctx, q, defs); err != nil {
		return nil, err
	}
	units, err := loadUnits(ctx, q, cart)
	if err != nil {
		return nil, err
	}
	qty, total := cartStats(cart, units)

	// 1. KM đủ điều kiện, xử lý xung đột (cùng unit điều kiện: priority cao nhất thắng)
	type cand struct {
		d *promoDef
		k int64
	}
	var cands []cand
	usedUnits := map[int64]bool{}
	for _, d := range defs {
		if !d.usable() {
			continue
		}
		k, mq, mu, ma, partial := d.repeats(qty, total)
		if k == 0 {
			if partial {
				var un, pn string
				var uid *int64
				if mq != nil {
					un, pn = d.unitLabel(*mu)
					uid = mu
				}
				res.Hints = append(res.Hints, Hint{PromotionID: d.id, PromotionName: d.name, MissingQty: mq, MissingAmount: ma, UnitID: uid,
					Message: d.hintMessage(mq, ma, un, pn)})
			}
			continue
		}
		conflict := false
		for _, c := range d.conds {
			if usedUnits[c.unitID] {
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		for _, c := range d.conds {
			usedUnits[c.unitID] = true
		}
		cands = append(cands, cand{d, k})
	}
	if len(cands) == 0 {
		return res, nil
	}

	// 2. khóa promotions (id tăng dần) và đọc lại quota
	if o.lock {
		ids := make([]int64, len(cands))
		for i, c := range cands {
			ids[i] = c.d.id
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		lrows, err := q.Query(ctx, `SELECT id, gift_quota, gift_given FROM promotions WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids)
		if err != nil {
			return nil, err
		}
		fresh := map[int64]*promoDef{}
		for lrows.Next() {
			var id int64
			var quota *int32
			var given int32
			if err := lrows.Scan(&id, &quota, &given); err != nil {
				lrows.Close()
				return nil, err
			}
			fd := &promoDef{given: int64(given)}
			if quota != nil {
				v := int64(*quota)
				fd.quota = &v
			}
			fresh[id] = fd
		}
		lrows.Close()
		if err := lrows.Err(); err != nil {
			return nil, err
		}
		for _, c := range cands {
			if f := fresh[c.d.id]; f != nil {
				c.d.quota, c.d.given = f.quota, f.given
			}
		}
	}

	// 3. tồn khả dụng của sản phẩm quà, trừ phần giỏ đã cần
	avail := map[int64]int64{}
	demand := map[int64]int64{}
	if !o.ignoreStock {
		var pids []int64
		seen := map[int64]bool{}
		for _, c := range cands {
			for _, g := range c.d.gifts {
				if !seen[g.productID] {
					seen[g.productID] = true
					pids = append(pids, g.productID)
				}
			}
		}
		srows, err := q.Query(ctx,
			`SELECT i.id,
			        COALESCE((SELECT sum(b.qty_on_hand) FROM stock_batches b
			                   WHERE b.product_id = i.id AND NOT b.is_blocked
			                     AND (b.expiry_date IS NULL OR b.expiry_date >= (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date)), 0)
			      - CASE WHEN $2 THEN 0 ELSE COALESCE((SELECT sum(s.qty_reserved) FROM product_stock s WHERE s.product_id = i.id), 0) END
			   FROM unnest($1::bigint[]) AS i(id)`, pids, o.noReserved)
		if err != nil {
			return nil, err
		}
		for srows.Next() {
			var id, a int64
			if err := srows.Scan(&id, &a); err != nil {
				srows.Close()
				return nil, err
			}
			avail[id] = a
		}
		srows.Close()
		if err := srows.Err(); err != nil {
			return nil, err
		}
		for _, l := range cart {
			if ui, ok := units[l.UnitID]; ok && l.Qty > 0 {
				demand[ui.productID] += l.Qty * ui.factor
			}
		}
	}

	// 4. cấp quà theo thứ tự ưu tiên; hết quota/tồn -> SKIP hoặc BLOCK
	for _, c := range cands {
		d := c.d
		out := false
		if !o.ignoreStock {
			if d.quota != nil && *d.quota-d.given < c.k {
				out = true
			}
			need := map[int64]int64{}
			for _, g := range d.gifts {
				need[g.productID] += c.k * g.qty * g.factor
			}
			for pid, n := range need {
				if avail[pid]-demand[pid] < n {
					out = true
				}
			}
			if out {
				if d.onOut == "BLOCK" {
					e := httpx.Conflict(CodeGiftOutOfStock, "Quà tặng đã hết", "promotion "+d.name+" is out of gifts and blocks the order")
					e.Meta = map[string]any{"promotion_id": d.id, "promotion_name": d.name}
					return nil, e
				}
				res.Warnings = append(res.Warnings, Warning{Code: WarnGiftOut, PromotionID: d.id, Message: "Quà đã hết: " + d.name})
				continue
			}
			for pid, n := range need {
				demand[pid] += n
			}
		}
		for _, g := range d.gifts {
			res.Gifts = append(res.Gifts, GiftLine{PromotionID: d.id, PromotionName: d.name, ProductID: g.productID, ProductName: g.productName,
				UnitID: g.unitID, UnitName: g.unitName, Factor: g.factor, Qty: c.k * g.qty, Times: c.k, RetailPrice: g.price, ImageKey: g.imageKey})
		}
		res.Applied = append(res.Applied, Applied{PromotionID: d.id, Times: c.k})
	}
	return res, nil
}

// GiftProductIDs trả (tăng dần) product_id của mọi quà ứng viên cho giỏ, không kiểm tồn/quota: dùng để khóa
// product_stock trước khi gọi Apply chính thức trong TX.
func GiftProductIDs(ctx context.Context, q Querier, channel string, cart []CartLine) ([]int64, error) {
	res, err := Apply(ctx, q, channel, cart, IgnoreStock())
	if err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var out []int64
	for _, g := range res.Gifts {
		if !seen[g.ProductID] {
			seen[g.ProductID] = true
			out = append(out, g.ProductID)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// RepeatCount tính k của một KM cho giỏ (bỏ qua trạng thái hoạt động/quota/tồn): dùng khi trả hàng để biết đơn còn đủ
// điều kiện KM hay không.
func RepeatCount(ctx context.Context, q Querier, promotionID int64, cart []CartLine) (int64, error) {
	rows, err := q.Query(ctx, `SELECT `+promoCols+` FROM promotions p WHERE p.id = $1`, promotionID)
	if err != nil {
		return 0, err
	}
	var d *promoDef
	if rows.Next() {
		if d, err = scanPromo(rows); err != nil {
			rows.Close()
			return 0, err
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || d == nil {
		return 0, err
	}
	if err := loadDefs(ctx, q, []*promoDef{d}); err != nil {
		return 0, err
	}
	units, err := loadUnits(ctx, q, cart)
	if err != nil {
		return 0, err
	}
	qty, total := cartStats(cart, units)
	k, _, _, _, _ := d.repeats(qty, total)
	return k, nil
}

// Record cộng gift_given cho các KM đã áp (trong TX tạo đơn; promotions đã khóa bởi Apply(WithLock)). Id tăng dần.
func Record(ctx context.Context, tx pgx.Tx, applied []Applied) error {
	sorted := append([]Applied(nil), applied...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].PromotionID < sorted[j].PromotionID })
	for _, a := range sorted {
		if a.Times <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE promotions SET gift_given = gift_given + $2 WHERE id = $1`, a.PromotionID, a.Times); err != nil {
			return err
		}
	}
	return nil
}
