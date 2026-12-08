package campaign

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/store"
)

// Chương trình A "Vòng quay may mắn" (P-04). Lượt quay tính lúc bấm Quay (không cấp trước); mỗi lượt dùng 1 đơn đủ điều kiện
// (một đơn có thể cho nhiều lượt theo bậc earn_tiers: UNIQUE(campaign_id, order_id, spin_no)).

// Mã lỗi riêng của vòng quay.
const (
	CodeNoSpin = "NO_SPIN_AVAILABLE"
)

const (
	pickupAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789" // bỏ I, L, O, 0, 1 cho dễ đọc
	voucherAlpha   = pickupAlphabet
	pickupLen      = 8
	voucherLen     = 8
	defaultVoucher = 30 // ngày hiệu lực voucher nếu giải không đặt
)

// ictZone là múi giờ Asia/Ho_Chi_Minh (UTC+7, không DST) dùng để tính "ngày" mà không phụ thuộc tzdata.
var ictZone = time.FixedZone("ICT", 7*3600)

// DayStart trả 00:00 (ICT) của ngày chứa t.
func DayStart(t time.Time) time.Time {
	l := t.In(ictZone)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, ictZone)
}

// ---------------------------------------------------------------- hàm thuần (có unit test)

// EarnTier là một bậc: đơn có giá trị tính lượt ≥ MinOrder được Spins lượt.
type EarnTier struct {
	MinOrder int64 `json:"min_order"`
	Spins    int   `json:"spins"`
}

// ParseTiers đọc earn_tiers JSON.
func ParseTiers(raw []byte) ([]EarnTier, error) {
	var t []EarnTier
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, err
	}
	return t, nil
}

// TierSpins trả số lượt của đơn có giá trị amount (bậc cao nhất đạt được); 0 nếu không đạt bậc nào.
func TierSpins(tiers []EarnTier, amount int64) int {
	best := 0
	for _, t := range tiers {
		if amount >= t.MinOrder && t.Spins > best {
			best = t.Spins
		}
	}
	return best
}

// SpinsAvailable gộp: tổng lượt còn của các đơn, trần lượt/SĐT và trần lượt/ngày.
func SpinsAvailable(orderRemaining int, maxTotal, usedTotal int, maxDay *int, usedDay int) int {
	n := orderRemaining
	if r := maxTotal - usedTotal; r < n {
		n = r
	}
	if maxDay != nil {
		if r := *maxDay - usedDay; r < n {
			n = r
		}
	}
	if n < 0 {
		return 0
	}
	return n
}

// BudgetState là ngân sách tại thời điểm quay.
type BudgetState struct {
	Spent, Total int64
	DailySpent   int64
	Daily        *int64
}

// PrizeAvailable: giải còn quay được (có weight, còn tồn, còn ngân sách tổng/ngày). NONE luôn còn nếu có weight.
func PrizeAvailable(p Prize, b BudgetState) bool {
	if p.Weight <= 0 {
		return false
	}
	if p.Stock != nil && p.Used >= *p.Stock {
		return false
	}
	if p.Kind != "NONE" && p.ValueVND > 0 {
		if b.Spent+p.ValueVND > b.Total {
			return false
		}
		if b.Daily != nil && b.DailySpent+p.ValueVND > *b.Daily {
			return false
		}
	}
	return true
}

// PickPrize gieo theo trọng số trên TOÀN BỘ giải (giữ đúng tỉ lệ đã công bố cho các giải khác); nếu giải gieo trúng đã hết tồn
// hoặc vượt ngân sách thì rơi về giải NONE. Trả chỉ số trong prizes và cờ fellBack. Lỗi nếu không có giải NONE để rơi về.
func PickPrize(prizes []Prize, b BudgetState, rnd func(n int64) (int64, error)) (idx int, fellBack bool, err error) {
	var sum int64
	for _, p := range prizes {
		if p.Weight > 0 {
			sum += int64(p.Weight)
		}
	}
	none := -1
	for i, p := range prizes {
		if p.Kind == "NONE" {
			none = i
			break
		}
	}
	if sum <= 0 {
		if none < 0 {
			return -1, false, errors.New("campaign: no prize with weight")
		}
		return none, true, nil
	}
	r, err := rnd(sum)
	if err != nil {
		return -1, false, err
	}
	chosen := -1
	var acc int64
	for i, p := range prizes {
		if p.Weight <= 0 {
			continue
		}
		acc += int64(p.Weight)
		if r < acc {
			chosen = i
			break
		}
	}
	if chosen >= 0 && PrizeAvailable(prizes[chosen], b) {
		return chosen, false, nil
	}
	if none < 0 {
		return -1, false, errors.New("campaign: prize exhausted and no NONE prize")
	}
	return none, true, nil
}

// ExpectedCostPerSpin = Σ weight×value/100 (làm tròn), đơn vị VND.
func ExpectedCostPerSpin(prizes []Prize) int64 {
	var s int64
	for _, p := range prizes {
		if p.Kind != "NONE" {
			s += int64(p.Weight) * p.ValueVND
		}
	}
	return (s + 50) / 100
}

// ActivationWarnings: cảnh báo (không chặn) khi kích hoạt WHEEL.
func ActivationWarnings(c *Campaign, prizes []Prize, expectedSpins int64) []string {
	var w []string
	cost := ExpectedCostPerSpin(prizes)
	if cost > 0 && c.TotalBudget > 0 {
		if cost > c.TotalBudget {
			w = append(w, fmt.Sprintf("Chi phí kỳ vọng mỗi lượt (%d đ) lớn hơn tổng ngân sách (%d đ)", cost, c.TotalBudget))
		}
		if expectedSpins > 0 && cost*expectedSpins > c.TotalBudget {
			w = append(w, fmt.Sprintf("Chi phí kỳ vọng %d đ × %d lượt dự kiến = %d đ vượt ngân sách %d đ", cost, expectedSpins, cost*expectedSpins, c.TotalBudget))
		}
	}
	return w
}

// RandCode sinh mã gồm n ký tự từ alphabet bằng rnd (CSPRNG).
func RandCode(n int, alphabet string, rnd func(n int64) (int64, error)) (string, error) {
	var b strings.Builder
	for i := 0; i < n; i++ {
		k, err := rnd(int64(len(alphabet)))
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[k])
	}
	return b.String(), nil
}

// ---------------------------------------------------------------- đơn đủ điều kiện

type eligibleOrder struct {
	OrderID    int64
	CustomerID *int64
	Name       *string
	Amount     int64 // tổng đơn trừ tiền SP promo_excluded
	RefAt      time.Time
	Spins      int // theo bậc
	Used       int // đã quay
}

func (e eligibleOrder) Remaining() int { return e.Spins - e.Used }

type wheelState struct {
	Orders    []eligibleOrder // chỉ đơn còn lượt, cũ nhất trước
	Available int
	WindowEnd *time.Time // hạn sớm nhất trong các đơn còn lượt
	UsedTotal int
	UsedDay   int
	DayStart  time.Time
}

// excludedPhone: SĐT chủ shop (settings.shop_phone) hoặc của người dùng hệ thống (nhân viên) bị loại.
func (s *Service) excludedPhone(ctx context.Context, q queryer, phone string) (bool, error) {
	rows, err := q.Query(ctx, `SELECT phone FROM users WHERE phone IS NOT NULL AND phone <> ''
		UNION ALL SELECT value #>> '{}' FROM settings WHERE key = 'shop_phone'`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var p *string
		if err := rows.Scan(&p); err != nil {
			return false, err
		}
		if p == nil {
			continue
		}
		if n, ok := customer.NormalizePhone(*p); ok && n == phone {
			return true, nil
		}
	}
	return false, rows.Err()
}

// hasPromoExcluded: cột products.promo_excluded (TASK-P-02, nhánh khác) có thể chưa tồn tại: kiểm lúc chạy, nhớ kết quả dương.
func (s *Service) hasPromoExcluded(ctx context.Context, q queryer) (bool, error) {
	if s.promoExcl.Load() {
		return true, nil
	}
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'products' AND column_name = 'promo_excluded')`).Scan(&ok); err != nil {
		return false, err
	}
	if ok {
		s.promoExcl.Store(true)
	}
	return ok, nil
}

// wheelStateFor tính đơn đủ điều kiện + số lượt còn của SĐT. Gọi trong transaction đã khóa (campaign, phone) khi quay.
func (s *Service) wheelStateFor(ctx context.Context, q queryer, c *Campaign, phone string, now time.Time) (*wheelState, error) {
	st := &wheelState{DayStart: DayStart(now)}
	if ex, err := s.excludedPhone(ctx, q, phone); err != nil || ex {
		return st, err
	}
	tiers, err := ParseTiers(c.EarnTiers)
	if err != nil {
		return nil, err
	}
	excl, err := s.hasPromoExcluded(ctx, q)
	if err != nil {
		return nil, err
	}
	lateral := `SELECT 0::bigint AS amt`
	if excl {
		lateral = `SELECT COALESCE(SUM(oi.line_total), 0)::bigint AS amt FROM order_items oi JOIN products p ON p.id = oi.product_id
			WHERE oi.order_id = o.id AND p.promo_excluded`
	}
	windowStart := now.Add(-time.Duration(c.OrderWindowHours) * time.Hour)
	if c.StartsAt.After(windowStart) {
		windowStart = c.StartsAt
	}
	rows, err := q.Query(ctx, `SELECT o.id, o.customer_id, o.customer_name, o.total - ex.amt, COALESCE(o.completed_at, o.created_at) AS ref_at,
			(SELECT count(*) FROM campaign_spins s WHERE s.campaign_id = $2 AND s.order_id = o.id)::int
		FROM orders o LEFT JOIN LATERAL (`+lateral+`) ex ON true
		WHERE (o.customer_phone = $1 OR o.customer_id IN (SELECT id FROM customers WHERE phone = $1))
		  AND o.channel::text = ANY($3::text[])
		  AND ((o.channel = 'POS' AND o.payment_status = 'PAID' AND o.status NOT IN ('CANCELLED','RETURNED'))
		    OR (o.channel = 'WEB' AND o.status = 'COMPLETED'))
		  AND COALESCE(o.completed_at, o.created_at) >= $4 AND COALESCE(o.completed_at, o.created_at) <= $5
		ORDER BY ref_at, o.id LIMIT 100`, phone, c.ID, c.Channels, windowStart, now)
	if err != nil {
		return nil, err
	}
	var all []eligibleOrder
	for rows.Next() {
		var e eligibleOrder
		if err := rows.Scan(&e.OrderID, &e.CustomerID, &e.Name, &e.Amount, &e.RefAt, &e.Used); err != nil {
			rows.Close()
			return nil, err
		}
		e.Spins = TierSpins(tiers, e.Amount)
		all = append(all, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	remaining := 0
	for _, e := range all {
		if e.Remaining() > 0 {
			st.Orders = append(st.Orders, e)
			remaining += e.Remaining()
			end := e.RefAt.Add(time.Duration(c.OrderWindowHours) * time.Hour)
			if st.WindowEnd == nil || end.Before(*st.WindowEnd) {
				v := end
				st.WindowEnd = &v
			}
		}
	}
	if err := q.QueryRow(ctx, `SELECT count(*)::int, count(*) FILTER (WHERE created_at >= $3)::int FROM campaign_spins
		WHERE campaign_id = $1 AND phone = $2`, c.ID, phone, st.DayStart).Scan(&st.UsedTotal, &st.UsedDay); err != nil {
		return nil, err
	}
	st.Available = SpinsAvailable(remaining, c.MaxSpinsPerPhone, st.UsedTotal, c.MaxSpinsPerPhoneDay, st.UsedDay)
	return st, nil
}

func (s *Service) activeWheel(c *Campaign, now time.Time) bool {
	return c.Kind == KindWheel && c.Status == StatusActive && !now.Before(c.StartsAt) && now.Before(c.EndsAt)
}

// ---------------------------------------------------------------- POST /store/campaigns/{id}/check

type wheelInput struct {
	Phone          string `json:"phone"`
	TurnstileToken string `json:"turnstile_token"`
}

type checkResult struct {
	SpinsAvailable int        `json:"spins_available"`
	WindowEndsAt   *time.Time `json:"window_ends_at"`
	Message        string     `json:"message"`
}

// wheelGate: giải mã body, rate limit, chuẩn hóa SĐT, Turnstile. Dùng chung cho check và spin.
func (s *Service) wheelGate(w http.ResponseWriter, r *http.Request, bucket string) (campaignID int64, phone, ip string, err error) {
	campaignID, err = pathID(r, "id")
	if err != nil {
		return
	}
	var in wheelInput
	if err = httpx.DecodeJSON(w, r, &in); err != nil {
		return
	}
	if err = s.limitIP(r, bucket); err != nil {
		return
	}
	ph, ok := customer.NormalizePhone(in.Phone)
	if !ok {
		err = bad("phone", "invalid Vietnamese phone number")
		return
	}
	phone = ph
	if err = s.limitPhone(bucket, phone); err != nil {
		return
	}
	ip = store.ClientIP(r)
	if s.guard != nil {
		if err = s.guard.VerifyTurnstile(r.Context(), in.TurnstileToken, ip); err != nil {
			return
		}
	}
	return
}

func (s *Service) handleWheelCheck(w http.ResponseWriter, r *http.Request) error {
	id, phone, _, err := s.wheelGate(w, r, "wcheck")
	if err != nil {
		return err
	}
	res, err := s.Check(r.Context(), id, phone)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

// Check trả số lượt khả dụng của SĐT (đã chuẩn hóa). Không nêu lý do khi không có lượt.
func (s *Service) Check(ctx context.Context, campaignID int64, phone string) (*checkResult, error) {
	c, err := s.getCampaign(ctx, s.pool, campaignID, false)
	if err != nil {
		return nil, err
	}
	if c.Kind != KindWheel || c.Status == StatusDraft {
		return nil, httpx.NotFound("campaign not found")
	}
	now := s.Now()
	res := &checkResult{Message: "Hiện chưa có lượt quay phù hợp cho số điện thoại này."}
	if !s.activeWheel(c, now) {
		res.Message = "Chương trình hiện chưa mở hoặc đã kết thúc."
		return res, nil
	}
	st, err := s.wheelStateFor(ctx, s.pool, c, phone, now)
	if err != nil {
		return nil, err
	}
	if st.Available > 0 {
		res.SpinsAvailable, res.WindowEndsAt = st.Available, st.WindowEnd
		res.Message = fmt.Sprintf("Bạn có %d lượt quay.", st.Available)
	}
	return res, nil
}

// ---------------------------------------------------------------- POST /store/campaigns/{id}/spin

// SpinPrize là giải trả cho client.
type SpinPrize struct {
	ID       int64   `json:"id"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	ImageURL *string `json:"image_url"`
}

// SpinResult là kết quả một lượt quay.
type SpinResult struct {
	Result            string     `json:"result"` // WIN | LOSE
	Prize             SpinPrize  `json:"prize"`
	VoucherCode       *string    `json:"voucher_code,omitempty"`
	VoucherValidUntil *time.Time `json:"voucher_valid_until,omitempty"`
	Points            *int       `json:"points,omitempty"`
	PickupCode        *string    `json:"pickup_code,omitempty"`
	PickupExpiresAt   *time.Time `json:"pickup_expires_at,omitempty"`
	WheelIndex        int        `json:"wheel_index"`
	Message           string     `json:"message"`
}

func (s *Service) handleWheelSpin(w http.ResponseWriter, r *http.Request) error {
	id, phone, ip, err := s.wheelGate(w, r, "wspin")
	if err != nil {
		return err
	}
	res, err := s.Spin(r.Context(), id, phone, hashIP(ip, id))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

// Spin thực hiện một lượt quay trong 1 transaction. Thứ tự khóa: advisory (campaign, phone) -> campaign FOR UPDATE ->
// campaign_prizes FOR UPDATE (id tăng dần). Kết quả quyết định hoàn toàn ở server bằng CSPRNG.
func (s *Service) Spin(ctx context.Context, campaignID int64, phone, ipHash string) (*SpinResult, error) {
	var res *SpinResult
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		res, err = s.spinOnce(ctx, campaignID, phone, ipHash)
		if err == nil || !isUnique(err, "ux_spins_pickup_code") {
			break
		}
	}
	return res, err
}

func (s *Service) spinOnce(ctx context.Context, campaignID int64, phone, ipHash string) (*SpinResult, error) {
	var res *SpinResult
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("campaign:%d:%s", campaignID, phone)); err != nil {
			return err
		}
		c, err := s.getCampaign(ctx, tx, campaignID, true)
		if err != nil {
			return err
		}
		if c.Kind != KindWheel || c.Status == StatusDraft {
			return httpx.NotFound("campaign not found")
		}
		now := s.Now()
		if !s.activeWheel(c, now) {
			return conflict(CodeNotActive, "Chương trình chưa mở hoặc đã đóng", "campaign is not active")
		}
		st, err := s.wheelStateFor(ctx, tx, c, phone, now)
		if err != nil {
			return err
		}
		if st.Available <= 0 || len(st.Orders) == 0 {
			return conflict(CodeNoSpin, "Chưa có lượt quay phù hợp", "no spin available for this phone number")
		}
		order := st.Orders[0] // đơn cũ nhất còn lượt
		spinNo := order.Used + 1

		// khóa giải theo id tăng dần
		rows, err := tx.Query(ctx, `SELECT `+prizeCols+` FROM campaign_prizes WHERE campaign_id = $1 ORDER BY id FOR UPDATE`, campaignID)
		if err != nil {
			return err
		}
		locked := map[int64]Prize{}
		for rows.Next() {
			var p Prize
			if err := rows.Scan(&p.ID, &p.Kind, &p.Name, &p.ImageKey, &p.Rank, &p.Weight, &p.Winners, &p.Stock, &p.Used, &p.ValueVND,
				&p.VoucherKind, &p.VoucherValue, &p.VoucherMinOrder, &p.VoucherValidDays, &p.Points, &p.SortOrder); err != nil {
				rows.Close()
				return err
			}
			locked[p.ID] = p
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		prizes := make([]Prize, 0, len(locked))
		for _, p := range locked {
			prizes = append(prizes, p)
		}
		sort.Slice(prizes, func(i, j int) bool { // thứ tự ô trên vòng = sort_order, id (giống GET /active)
			if prizes[i].SortOrder != prizes[j].SortOrder {
				return prizes[i].SortOrder < prizes[j].SortOrder
			}
			return prizes[i].ID < prizes[j].ID
		})
		var dailySpent int64
		if c.DailyBudget != nil {
			if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(p.value_vnd), 0)::bigint FROM campaign_spins s JOIN campaign_prizes p ON p.id = s.prize_id
				WHERE s.campaign_id = $1 AND s.created_at >= $2`, campaignID, st.DayStart).Scan(&dailySpent); err != nil {
				return err
			}
		}
		idx, _, err := PickPrize(prizes, BudgetState{Spent: c.SpentBudget, Total: c.TotalBudget, DailySpent: dailySpent, Daily: c.DailyBudget}, s.rnd)
		if err != nil {
			return err
		}
		prize := prizes[idx]

		if prize.Kind != "NONE" || prize.Stock != nil {
			if _, err := tx.Exec(ctx, `UPDATE campaign_prizes SET used = used + 1 WHERE id = $1`, prize.ID); err != nil {
				return err
			}
		}
		if prize.Kind != "NONE" && prize.ValueVND > 0 {
			if _, err := tx.Exec(ctx, `UPDATE campaigns SET spent_budget = spent_budget + $2 WHERE id = $1`, campaignID, prize.ValueVND); err != nil {
				return err
			}
		}

		out := &SpinResult{Result: "LOSE", WheelIndex: idx,
			Prize: SpinPrize{ID: prize.ID, Kind: prize.Kind, Name: prize.Name, ImageURL: s.mediaURL(prize.ImageKey)}}
		state := StateFulfilled // NONE/VOUCHER/POINTS đã trao tự động; PHYSICAL chờ nhận tại shop
		var voucherID *int64
		var pickupCode *string
		var pickupExp *time.Time
		var pointsGranted *int
		custID := order.CustomerID

		switch prize.Kind {
		case "VOUCHER":
			code, vid, until, err := s.issueVoucher(ctx, tx, prize, phone, now)
			if err != nil {
				return err
			}
			voucherID, out.VoucherCode, out.VoucherValidUntil = &vid, &code, &until
		case "POINTS":
			pts := derefInt(prize.Points)
			cid, err := s.grantPoints(ctx, tx, custID, phone, order, pts, "Vòng quay: "+prize.Name)
			if err != nil {
				return err
			}
			custID, pointsGranted, out.Points = &cid, &pts, &pts
		case "PHYSICAL":
			code, err := RandCode(pickupLen, pickupAlphabet, s.rnd)
			if err != nil {
				return err
			}
			exp := now.AddDate(0, 0, c.PickupDays)
			state, pickupCode, pickupExp = StatePending, &code, &exp
			out.PickupCode, out.PickupExpiresAt = &code, &exp
		}
		if prize.Kind != "NONE" {
			out.Result = "WIN"
		}
		var fulfilledAt *time.Time
		if state == StateFulfilled {
			fulfilledAt = &now
		}
		if _, err := tx.Exec(ctx, `INSERT INTO campaign_spins (campaign_id, phone, customer_id, order_id, spin_no, prize_id, state, voucher_id,
				pickup_code, pickup_expires_at, points_granted, ip_hash, fulfilled_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7::prize_state,$8,$9,$10,$11,NULLIF($12,''),$13,$14)`,
			campaignID, phone, custID, order.OrderID, spinNo, prize.ID, state, voucherID, pickupCode, pickupExp, pointsGranted, ipHash, fulfilledAt, now); err != nil {
			return err
		}
		out.Message = spinMessage(c, out)
		res = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func spinMessage(c *Campaign, r *SpinResult) string {
	if r.Result == "WIN" {
		if c.WinMessage != nil && *c.WinMessage != "" {
			return *c.WinMessage
		}
		return "Chúc mừng! Bạn đã trúng " + r.Prize.Name + "."
	}
	if c.LoseMessage != nil && *c.LoseMessage != "" {
		return *c.LoseMessage
	}
	return "Chúc bạn may mắn lần sau!"
}

// issueVoucher tạo voucher dùng 1 lần, gắn SĐT (vouchers.allowed_phone). Trả mã, id, hạn.
func (s *Service) issueVoucher(ctx context.Context, tx pgx.Tx, p Prize, phone string, now time.Time) (string, int64, time.Time, error) {
	days := defaultVoucher
	if p.VoucherValidDays != nil && *p.VoucherValidDays > 0 {
		days = *p.VoucherValidDays
	}
	until := now.AddDate(0, 0, days)
	var maxDiscount *int64
	if derefStr(p.VoucherKind) == "PERCENT" && p.ValueVND > 0 {
		v := p.ValueVND
		maxDiscount = &v
	}
	var minOrder int64
	if p.VoucherMinOrder != nil {
		minOrder = *p.VoucherMinOrder
	}
	for i := 0; i < 8; i++ {
		code, err := RandCode(voucherLen, voucherAlpha, s.rnd)
		if err != nil {
			return "", 0, time.Time{}, err
		}
		code = "VQ" + code
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO vouchers (code, name, kind, value, max_discount, min_order, usage_limit, per_phone_limit, channels,
				is_public, starts_at, ends_at, is_active, allowed_phone)
			VALUES ($1, $2, $3::discount_kind, $4, $5, $6, 1, 1, '{WEB,POS}'::order_channel[], false, $7, $8, true, $9)
			ON CONFLICT (code) DO NOTHING RETURNING id`,
			code, p.Name, derefStr(p.VoucherKind), derefInt64(p.VoucherValue), maxDiscount, minOrder, now, until, phone).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", 0, time.Time{}, err
		}
		return code, id, until, nil
	}
	return "", 0, time.Time{}, errors.New("campaign: cannot allocate voucher code")
}

// grantPoints cộng điểm vào loyalty_ledger (ADJUST) + customers.points_balance cùng transaction; tạo khách tối thiểu nếu SĐT chưa có hồ sơ.
func (s *Service) grantPoints(ctx context.Context, tx pgx.Tx, custID *int64, phone string, o eligibleOrder, pts int, note string) (int64, error) {
	var id int64
	if custID != nil {
		id = *custID
	} else {
		err := tx.QueryRow(ctx, `SELECT id FROM customers WHERE phone = $1`, phone).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			name := "Khách " + phone
			if o.Name != nil && strings.TrimSpace(*o.Name) != "" {
				name = strings.TrimSpace(*o.Name)
			}
			err = tx.QueryRow(ctx, `INSERT INTO customers (phone, name) VALUES ($1, $2)
				ON CONFLICT (phone) DO UPDATE SET phone = EXCLUDED.phone RETURNING id`, phone, name).Scan(&id)
		}
		if err != nil {
			return 0, err
		}
	}
	if pts <= 0 {
		return id, nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO loyalty_ledger (customer_id, type, points, order_id, note) VALUES ($1,'ADJUST',$2,$3,$4)`,
		id, pts, o.OrderID, note); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE customers SET points_balance = points_balance + $2 WHERE id = $1`, id, pts); err != nil {
		return 0, err
	}
	return id, nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// ---------------------------------------------------------------- GET /store/campaigns/{id}/my-prize (WHEEL)

type mySpin struct {
	ID                int64      `json:"id"`
	Result            string     `json:"result"`
	Prize             SpinPrize  `json:"prize"`
	State             string     `json:"state"`
	VoucherCode       *string    `json:"voucher_code"`
	VoucherValidUntil *time.Time `json:"voucher_valid_until"`
	Points            *int       `json:"points"`
	PickupCode        *string    `json:"pickup_code"`
	PickupExpiresAt   *time.Time `json:"pickup_expires_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (s *Service) wheelMyPrize(ctx context.Context, w http.ResponseWriter, c *Campaign, phone string) error {
	rows, err := s.pool.Query(ctx, `SELECT s.id, p.id, p.kind::text, p.name, p.image_key, s.state::text, v.code::text, v.ends_at,
			s.points_granted, s.pickup_code, s.pickup_expires_at, s.created_at
		FROM campaign_spins s JOIN campaign_prizes p ON p.id = s.prize_id LEFT JOIN vouchers v ON v.id = s.voucher_id
		WHERE s.campaign_id = $1 AND s.phone = $2 ORDER BY s.id DESC LIMIT 50`, c.ID, phone)
	if err != nil {
		return err
	}
	defer rows.Close()
	spins := []mySpin{}
	for rows.Next() {
		var m mySpin
		var key *string
		if err := rows.Scan(&m.ID, &m.Prize.ID, &m.Prize.Kind, &m.Prize.Name, &key, &m.State, &m.VoucherCode, &m.VoucherValidUntil,
			&m.Points, &m.PickupCode, &m.PickupExpiresAt, &m.CreatedAt); err != nil {
			return err
		}
		m.Prize.ImageURL = s.mediaURL(key)
		m.Result = "WIN"
		if m.Prize.Kind == "NONE" {
			m.Result = "LOSE"
		}
		// hết hạn nhận nhưng job chưa chạy
		if (m.State == StatePending || m.State == StateWon) && m.PickupExpiresAt != nil && s.Now().After(*m.PickupExpiresAt) {
			m.State = StateExpired
		}
		spins = append(spins, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"kind": KindWheel, "spins": spins})
	return nil
}

// ---------------------------------------------------------------- admin: danh sách lượt quay + thống kê

type adminSpin struct {
	ID          int64      `json:"id"`
	Phone       string     `json:"phone"`
	OrderID     int64      `json:"order_id"`
	OrderCode   string     `json:"order_code"`
	SpinNo      int        `json:"spin_no"`
	PrizeID     int64      `json:"prize_id"`
	PrizeKind   string     `json:"prize_kind"`
	PrizeName   string     `json:"prize_name"`
	ValueVND    int64      `json:"value_vnd"`
	State       string     `json:"state"`
	VoucherCode *string    `json:"voucher_code"`
	Points      *int       `json:"points_granted"`
	PickupCode  *string    `json:"pickup_code"`
	ExpiresAt   *time.Time `json:"pickup_expires_at"`
	FulfilledAt *time.Time `json:"fulfilled_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// hSpins: GET /admin/campaigns/{id}/spins?phone=&state=&limit=&cursor= (cursor = id cuối của trang trước).
func (s *Service) hSpins(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	q := r.URL.Query()
	phone := ""
	if v := strings.TrimSpace(q.Get("phone")); v != "" {
		ph, ok := customer.NormalizePhone(v)
		if !ok {
			return bad("phone", "invalid Vietnamese phone number")
		}
		phone = ph
	}
	state := q.Get("state")
	switch state {
	case "", StateWon, StatePending, StateFulfilled, StateExpired, StateVoid:
	default:
		return bad("state", "invalid state")
	}
	limit := 50
	if v := q.Get("limit"); v != "" {
		n, err := atoiRange(v, 1, 200)
		if err != nil {
			return bad("limit", "must be 1..200")
		}
		limit = n
	}
	var cursor int64
	if v := q.Get("cursor"); v != "" {
		n, err := atoiRange(v, 1, 1<<62)
		if err != nil {
			return bad("cursor", "invalid cursor")
		}
		cursor = int64(n)
	}
	ctx := r.Context()
	c, err := s.getCampaign(ctx, s.pool, id, false)
	if err != nil {
		return err
	}
	if c.Kind != KindWheel {
		return httpx.NotFound("campaign not found")
	}
	rows, err := s.pool.Query(ctx, `SELECT s.id, s.phone, s.order_id, o.code, s.spin_no, p.id, p.kind::text, p.name, p.value_vnd, s.state::text,
			v.code::text, s.points_granted, s.pickup_code, s.pickup_expires_at, s.fulfilled_at, s.created_at
		FROM campaign_spins s JOIN campaign_prizes p ON p.id = s.prize_id JOIN orders o ON o.id = s.order_id LEFT JOIN vouchers v ON v.id = s.voucher_id
		WHERE s.campaign_id = $1 AND ($2 = '' OR s.phone = $2) AND ($3 = '' OR s.state::text = $3) AND ($4::bigint = 0 OR s.id < $4)
		ORDER BY s.id DESC LIMIT $5`, id, phone, state, cursor, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []adminSpin{}
	for rows.Next() {
		var a adminSpin
		if err := rows.Scan(&a.ID, &a.Phone, &a.OrderID, &a.OrderCode, &a.SpinNo, &a.PrizeID, &a.PrizeKind, &a.PrizeName, &a.ValueVND, &a.State,
			&a.VoucherCode, &a.Points, &a.PickupCode, &a.ExpiresAt, &a.FulfilledAt, &a.CreatedAt); err != nil {
			return err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *int64
	if len(items) > limit {
		items = items[:limit]
		v := items[len(items)-1].ID
		next = &v
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	return nil
}

func atoiRange(v string, lo, hi int) (int, error) {
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil || n < lo || n > hi || fmt.Sprint(n) != v {
		return 0, errors.New("range")
	}
	return n, nil
}

// wheelStats bổ sung số liệu WHEEL vào out của /stats.
func (s *Service) wheelStats(ctx context.Context, out map[string]any, c *Campaign, prizes []Prize) error {
	var spins, wins, phones int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE p.kind <> 'NONE'), count(DISTINCT s.phone)
		FROM campaign_spins s JOIN campaign_prizes p ON p.id = s.prize_id WHERE s.campaign_id = $1`, c.ID).Scan(&spins, &wins, &phones); err != nil {
		return err
	}
	rate := 0.0
	if spins > 0 {
		rate = float64(wins) / float64(spins)
	}
	out["spins"], out["wins"], out["distinct_phones"], out["win_rate"] = spins, wins, phones, rate
	out["spent_budget"], out["total_budget"], out["remaining_budget"] = c.SpentBudget, c.TotalBudget, c.TotalBudget-c.SpentBudget
	out["expected_cost_per_spin"] = ExpectedCostPerSpin(prizes)
	return nil
}
