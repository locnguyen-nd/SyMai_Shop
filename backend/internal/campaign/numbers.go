package campaign

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// ---------------------------------------------------------------- danh sách số

type numberRow struct {
	ID          int64      `json:"id"`
	Number      int        `json:"number"`
	NumberText  string     `json:"number_text"`
	FullName    string     `json:"full_name"`
	Phone       string     `json:"phone"`
	CreatedAt   time.Time  `json:"created_at"`
	PrizeID     *int64     `json:"prize_id"`
	PrizeName   *string    `json:"prize_name"`
	PrizeRank   *int       `json:"prize_rank"`
	State       *string    `json:"state"`
	AnnouncedAt *time.Time `json:"announced_at"`
	FulfilledAt *time.Time `json:"fulfilled_at"`
}

// searchClause dựng điều kiện tìm: SĐT chuẩn hóa (khớp đúng), số (khớp đúng hoặc đuôi SĐT), hoặc tên (ILIKE).
func searchClause(q string, args []any) (string, []any) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", args
	}
	if phone, ok := customer.NormalizePhone(q); ok {
		args = append(args, phone)
		return fmt.Sprintf(" AND n.phone = $%d", len(args)), args
	}
	if num, err := strconv.Atoi(q); err == nil {
		args = append(args, num, "%"+q)
		return fmt.Sprintf(" AND (n.number = $%d OR n.phone LIKE $%d)", len(args)-1, len(args)), args
	}
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	args = append(args, "%"+esc+"%")
	return fmt.Sprintf(" AND n.full_name ILIKE $%d", len(args)), args
}

const numberSelect = `SELECT n.id, n.number, n.full_name, n.phone, n.created_at, n.prize_id, p.name, p.rank, n.state::text, n.announced_at, n.fulfilled_at
	FROM campaign_numbers n LEFT JOIN campaign_prizes p ON p.id = n.prize_id`

func (s *Service) numberCampaign(ctx context.Context, id int64) (*Campaign, error) {
	c, err := s.getCampaign(ctx, s.pool, id, false)
	if err != nil {
		return nil, err
	}
	if c.Kind != KindNumber {
		return nil, conflict(httpx.CodeConflict, "Không áp dụng", "campaign kind is not NUMBER")
	}
	return c, nil
}

func scanNumberRow(rows pgx.Rows, width int) (numberRow, error) {
	var o numberRow
	if err := rows.Scan(&o.ID, &o.Number, &o.FullName, &o.Phone, &o.CreatedAt, &o.PrizeID, &o.PrizeName, &o.PrizeRank, &o.State, &o.AnnouncedAt, &o.FulfilledAt); err != nil {
		return o, err
	}
	o.NumberText = FormatNumber(o.Number, width)
	return o, nil
}

func (s *Service) hNumbers(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	c, err := s.numberCampaign(r.Context(), id)
	if err != nil {
		return err
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return bad("limit", "must be 1..200")
		}
		limit = n
	}
	args := []any{id}
	sql := numberSelect + ` WHERE n.campaign_id = $1`
	if cur := r.URL.Query().Get("cursor"); cur != "" {
		cid, err := strconv.ParseInt(cur, 10, 64)
		if err != nil || cid < 0 {
			return bad("cursor", "invalid cursor")
		}
		args = append(args, cid)
		sql += fmt.Sprintf(" AND n.id > $%d", len(args))
	}
	clause, args := searchClause(r.URL.Query().Get("search"), args)
	sql += clause + fmt.Sprintf(" ORDER BY n.id LIMIT %d", limit+1)
	rows, err := s.pool.Query(r.Context(), sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []numberRow{}
	for rows.Next() {
		o, err := scanNumberRow(rows, derefInt(c.NumberMax))
		if err != nil {
			return err
		}
		items = append(items, o)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *string
	if len(items) > limit {
		items = items[:limit]
		v := strconv.FormatInt(items[limit-1].ID, 10)
		next = &v
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
	return nil
}

// csvSafe vô hiệu hóa công thức khi mở bằng Excel (ô bắt đầu bằng = + - @).
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *Service) hNumbersCSV(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	c, err := s.numberCampaign(r.Context(), id)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(r.Context(), numberSelect+` WHERE n.campaign_id = $1 ORDER BY n.number`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="campaign-%d-numbers.csv"`, id))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\xef\xbb\xbf")) // BOM để Excel đọc UTF-8
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"number", "full_name", "phone", "created_at", "prize", "state"})
	for rows.Next() {
		o, err := scanNumberRow(rows, derefInt(c.NumberMax))
		if err != nil {
			return err
		}
		prize, state := "", ""
		if o.PrizeName != nil {
			prize = *o.PrizeName
		}
		if o.State != nil {
			state = *o.State
		}
		_ = cw.Write([]string{o.NumberText, csvSafe(o.FullName), csvSafe(o.Phone), o.CreatedAt.In(vnZone).Format("2006-01-02 15:04:05"), csvSafe(prize), state})
	}
	cw.Flush()
	return rows.Err()
}

var vnZone = time.FixedZone("Asia/Ho_Chi_Minh", 7*3600)

// ---------------------------------------------------------------- công bố

type announceInput struct {
	PrizeID int64 `json:"prize_id"`
	Numbers []int `json:"numbers"`
	Random  int   `json:"random"`
}

type winnerAdmin struct {
	ID             int64  `json:"id"`
	Number         int    `json:"number"`
	NumberText     string `json:"number_text"`
	PhoneMasked    string `json:"phone_masked"`
	FullNameMasked string `json:"full_name_masked"`
}

func (s *Service) hAnnounce(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in announceInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.PrizeID <= 0 {
		return bad("prize_id", "required")
	}
	if (len(in.Numbers) > 0) == (in.Random > 0) {
		return bad("numbers", "provide either numbers[] or random:n")
	}
	var resp map[string]any
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		c, err := s.getCampaign(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if c.Kind != KindNumber {
			return conflict(httpx.CodeConflict, "Không áp dụng", "campaign kind is not NUMBER")
		}
		if c.Status == StatusDraft {
			return conflict(httpx.CodeConflict, "Chương trình chưa kích hoạt", "campaign is still DRAFT")
		}
		var pr Prize
		err = tx.QueryRow(ctx, `SELECT id, name, rank, winners, used FROM campaign_prizes WHERE id = $1 AND campaign_id = $2 FOR UPDATE`, in.PrizeID, id).
			Scan(&pr.ID, &pr.Name, &pr.Rank, &pr.Winners, &pr.Used)
		if errors.Is(err, pgx.ErrNoRows) {
			return bad("prize_id", "prize does not belong to this campaign")
		}
		if err != nil {
			return err
		}
		var taken int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM campaign_numbers WHERE prize_id = $1`, pr.ID).Scan(&taken); err != nil {
			return err
		}
		if taken > 0 || pr.Used > 0 {
			return conflict(CodeAlreadyAnnounced, "Giải này đã được công bố", "prize already announced")
		}
		want := in.Random
		if len(in.Numbers) > 0 {
			want = len(in.Numbers)
		}
		if want != pr.Winners {
			return bad("numbers", fmt.Sprintf("prize has %d winner(s); %d given", pr.Winners, want))
		}
		var chosen []int64 // id campaign_numbers
		if len(in.Numbers) > 0 {
			chosen, err = s.pickManual(ctx, tx, id, in.Numbers)
		} else {
			chosen, err = s.pickRandom(ctx, tx, id, in.Random)
		}
		if err != nil {
			return err
		}
		now := s.Now()
		if _, err := tx.Exec(ctx, `UPDATE campaign_numbers SET prize_id = $2, state = 'PENDING_PICKUP', announced_at = $3 WHERE id = ANY($1)`, chosen, pr.ID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE campaign_prizes SET used = used + $2 WHERE id = $1`, pr.ID, len(chosen)); err != nil {
			return err
		}
		var pending int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM campaign_prizes p WHERE p.campaign_id = $1 AND p.kind <> 'NONE'
			AND NOT EXISTS (SELECT 1 FROM campaign_numbers n WHERE n.prize_id = p.id)`, id).Scan(&pending); err != nil {
			return err
		}
		allDone := pending == 0
		if allDone && c.AnnouncedAt == nil {
			if _, err := tx.Exec(ctx, `UPDATE campaigns SET announced_at = $2 WHERE id = $1`, id, now); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT id, number, phone, full_name FROM campaign_numbers WHERE id = ANY($1) ORDER BY number`, chosen)
		if err != nil {
			return err
		}
		winners := []winnerAdmin{}
		for rows.Next() {
			var wa winnerAdmin
			var phone, name string
			if err := rows.Scan(&wa.ID, &wa.Number, &phone, &name); err != nil {
				rows.Close()
				return err
			}
			wa.NumberText, wa.PhoneMasked, wa.FullNameMasked = FormatNumber(wa.Number, derefInt(c.NumberMax)), MaskPhone(phone), MaskName(name)
			winners = append(winners, wa)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		mode := "manual"
		if in.Random > 0 {
			mode = "random"
		}
		nums := make([]int, 0, len(winners))
		for _, wa := range winners {
			nums = append(nums, wa.Number)
		}
		if err := audit(ctx, tx, r, p.UserID, "campaign.announce", "campaign", id, map[string]any{"prize_id": pr.ID, "mode": mode, "numbers": nums}); err != nil {
			return err
		}
		resp = map[string]any{"prize_id": pr.ID, "prize_name": pr.Name, "rank": pr.Rank, "winners": winners, "campaign_announced": allDone || c.AnnouncedAt != nil}
		return nil
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
	return nil
}

// pickManual: mọi số phải đã được cấp và chưa trúng giải khác; không trùng nhau. Khóa dòng theo id tăng dần.
func (s *Service) pickManual(ctx context.Context, tx pgx.Tx, campaignID int64, numbers []int) ([]int64, error) {
	seen := map[int]bool{}
	for _, n := range numbers {
		if seen[n] {
			return nil, bad("numbers", fmt.Sprintf("duplicate number %d", n))
		}
		seen[n] = true
	}
	rows, err := tx.Query(ctx, `SELECT id, number, prize_id IS NOT NULL FROM campaign_numbers
		WHERE campaign_id = $1 AND number = ANY($2) ORDER BY id FOR UPDATE`, campaignID, numbers)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	found := map[int]bool{}
	for rows.Next() {
		var id int64
		var n int
		var won bool
		if err := rows.Scan(&id, &n, &won); err != nil {
			return nil, err
		}
		if won {
			return nil, conflict(CodeAlreadyAnnounced, "Số này đã trúng giải khác", fmt.Sprintf("number %d already has a prize", n))
		}
		found[n] = true
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var missing []string
	for _, n := range numbers {
		if !found[n] {
			missing = append(missing, strconv.Itoa(n))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		e := httpx.New(http.StatusUnprocessableEntity, CodeNumberNotIssued, "Số chưa được cấp", "numbers not issued: "+strings.Join(missing, ", "))
		return nil, e
	}
	return ids, nil
}

// pickRandom: chọn n số đã cấp, chưa trúng, bằng CSPRNG.
func (s *Service) pickRandom(ctx context.Context, tx pgx.Tx, campaignID int64, n int) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM campaign_numbers WHERE campaign_id = $1 AND prize_id IS NULL AND state IS DISTINCT FROM 'VOID' ORDER BY id FOR UPDATE`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) < n {
		return nil, conflict(CodeNumbersExhausted, "Không đủ số đã cấp để quay", fmt.Sprintf("only %d eligible numbers, need %d", len(ids), n))
	}
	return PickDistinct(ids, n, s.rnd)
}

// ---------------------------------------------------------------- tra cứu / trao / hủy

// LookupItem là kết quả tra giải ở quầy.
type LookupItem struct {
	Kind         string     `json:"kind"` // number | spin
	ID           int64      `json:"id"`
	CampaignID   int64      `json:"campaign_id"`
	CampaignName string     `json:"campaign_name"`
	Number       *int       `json:"number"`
	NumberText   *string    `json:"number_text"`
	FullName     *string    `json:"full_name"`
	Phone        string     `json:"phone"`
	PhoneMasked  string     `json:"phone_masked"`
	PrizeName    *string    `json:"prize_name"`
	PrizeKind    *string    `json:"prize_kind"`
	PickupCode   *string    `json:"pickup_code"`
	State        *string    `json:"state"`
	AnnouncedAt  *time.Time `json:"announced_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	FulfilledAt  *time.Time `json:"fulfilled_at"`
}

type lookupInput struct {
	Number     *int   `json:"number"`
	Phone      string `json:"phone"`
	Code       string `json:"code"`
	CampaignID *int64 `json:"campaign_id"`
}

func (s *Service) hLookup(w http.ResponseWriter, r *http.Request) error {
	var in lookupInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	phone := ""
	if strings.TrimSpace(in.Phone) != "" {
		ph, ok := customer.NormalizePhone(in.Phone)
		if !ok {
			return bad("phone", "invalid Vietnamese phone number")
		}
		phone = ph
	}
	switch {
	case code != "":
	case phone != "":
	default:
		return bad("phone", "phone (with optional number) or code is required")
	}
	if in.Number != nil && phone == "" {
		return bad("phone", "phone is required together with number")
	}
	ctx := r.Context()
	items := []LookupItem{}
	if code == "" {
		rows, err := s.pool.Query(ctx, `SELECT n.id, c.id, c.name, n.number, c.number_max, n.full_name, n.phone, p.name, p.kind::text,
				n.state::text, n.announced_at, n.announced_at + make_interval(days => c.pickup_days), n.fulfilled_at
			FROM campaign_numbers n JOIN campaigns c ON c.id = n.campaign_id LEFT JOIN campaign_prizes p ON p.id = n.prize_id
			WHERE n.phone = $1 AND ($2::int IS NULL OR n.number = $2) AND ($3::bigint IS NULL OR n.campaign_id = $3)
			ORDER BY n.id DESC LIMIT 20`, phone, in.Number, in.CampaignID)
		if err != nil {
			return err
		}
		for rows.Next() {
			it := LookupItem{Kind: "number"}
			var num, nmax int
			var name string
			var nmaxP *int
			if err := rows.Scan(&it.ID, &it.CampaignID, &it.CampaignName, &num, &nmaxP, &name, &it.Phone, &it.PrizeName, &it.PrizeKind,
				&it.State, &it.AnnouncedAt, &it.ExpiresAt, &it.FulfilledAt); err != nil {
				rows.Close()
				return err
			}
			nmax = derefInt(nmaxP)
			txt := FormatNumber(num, nmax)
			it.Number, it.NumberText, it.FullName, it.PhoneMasked = &num, &txt, &name, MaskPhone(it.Phone)
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if in.Number == nil {
		rows, err := s.pool.Query(ctx, `SELECT s.id, c.id, c.name, s.phone, p.name, p.kind::text, s.pickup_code, s.state::text, s.created_at, s.pickup_expires_at, s.fulfilled_at
			FROM campaign_spins s JOIN campaigns c ON c.id = s.campaign_id JOIN campaign_prizes p ON p.id = s.prize_id
			WHERE ($1 <> '' AND s.pickup_code = $1) OR ($1 = '' AND s.phone = $2 AND p.kind <> 'NONE' AND ($3::bigint IS NULL OR s.campaign_id = $3))
			ORDER BY s.id DESC LIMIT 20`, code, phone, in.CampaignID)
		if err != nil {
			return err
		}
		for rows.Next() {
			it := LookupItem{Kind: "spin"}
			if err := rows.Scan(&it.ID, &it.CampaignID, &it.CampaignName, &it.Phone, &it.PrizeName, &it.PrizeKind, &it.PickupCode, &it.State,
				&it.AnnouncedAt, &it.ExpiresAt, &it.FulfilledAt); err != nil {
				rows.Close()
				return err
			}
			it.PhoneMasked = MaskPhone(it.Phone)
			items = append(items, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if len(items) == 0 {
		return httpx.NotFound("no prize found")
	}
	// Trạng thái hiển thị: quá hạn nhận nhưng job chưa chạy thì báo EXPIRED.
	now := s.Now()
	for i := range items {
		if st := items[i].State; st != nil && (*st == StatePending || *st == StateWon) && items[i].ExpiresAt != nil && now.After(*items[i].ExpiresAt) {
			v := StateExpired
			items[i].State = &v
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Service) hFulfill(w http.ResponseWriter, r *http.Request) error { return s.settle(w, r, true) }
func (s *Service) hVoid(w http.ResponseWriter, r *http.Request) error    { return s.settle(w, r, false) }

// settle trao (fulfill) hoặc hủy (void) giải của số/lượt quay; khóa dòng, kiểm trạng thái, ghi audit.
func (s *Service) settle(w http.ResponseWriter, r *http.Request, fulfill bool) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	kind := chi.URLParam(r, "kind")
	var selSQL, updSQL, entity string
	switch kind {
	case "number":
		selSQL = `SELECT n.state::text, n.announced_at + make_interval(days => c.pickup_days) FROM campaign_numbers n
			JOIN campaigns c ON c.id = n.campaign_id WHERE n.id = $1 FOR UPDATE OF n`
		updSQL = `UPDATE campaign_numbers SET state = $2::prize_state, fulfilled_by = $3, fulfilled_at = $4 WHERE id = $1`
		entity = "campaign_number"
	case "spin":
		selSQL = `SELECT state::text, pickup_expires_at FROM campaign_spins WHERE id = $1 FOR UPDATE`
		updSQL = `UPDATE campaign_spins SET state = $2::prize_state, fulfilled_by = $3, fulfilled_at = $4 WHERE id = $1`
		entity = "campaign_spin"
	default:
		return httpx.NotFound("kind must be number or spin")
	}
	var reason struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &reason); err != nil {
			return err
		}
	}
	var newState string
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var state *string
		var expires *time.Time
		if err := tx.QueryRow(r.Context(), selSQL, id).Scan(&state, &expires); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("prize not found")
			}
			return err
		}
		st := ""
		if state != nil {
			st = *state
		}
		now := s.Now()
		if fulfill {
			switch {
			case st == StateFulfilled:
				return conflict(httpx.CodeConflict, "Giải đã được trao", "prize already fulfilled")
			case st == StateExpired || ((st == StatePending || st == StateWon) && expires != nil && now.After(*expires)):
				return conflict(CodePrizeExpired, "Giải đã hết hạn nhận", "prize pickup window has expired")
			case st != StatePending && st != StateWon:
				return conflict(httpx.CodeConflict, "Giải không ở trạng thái chờ nhận", "prize state is "+st)
			}
			newState = StateFulfilled
		} else {
			if st != StatePending && st != StateWon && st != StateExpired {
				return conflict(httpx.CodeConflict, "Không thể hủy giải ở trạng thái này", "prize state is "+st)
			}
			newState = StateVoid
		}
		var by any
		var at any
		if fulfill {
			by, at = p.UserID, now
		}
		if _, err := tx.Exec(r.Context(), updSQL, id, newState, by, at); err != nil {
			return err
		}
		action := "campaign.prize.void"
		if fulfill {
			action = "campaign.prize.fulfill"
		}
		return audit(r.Context(), tx, r, p.UserID, action, entity, id, map[string]any{"from": st, "to": newState, "reason": strings.TrimSpace(reason.Reason)})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"kind": kind, "id": id, "state": newState})
	return nil
}

// ---------------------------------------------------------------- job hết hạn nhận quà

// ExpirePickups chuyển PENDING_PICKUP/WON quá hạn sang EXPIRED; trả số dòng đổi.
func (s *Service) ExpirePickups(ctx context.Context) (int64, error) {
	now := s.Now()
	t1, err := s.pool.Exec(ctx, `UPDATE campaign_numbers n SET state = 'EXPIRED' FROM campaigns c
		WHERE c.id = n.campaign_id AND n.state = 'PENDING_PICKUP' AND n.announced_at IS NOT NULL
		  AND n.announced_at + make_interval(days => c.pickup_days) < $1`, now)
	if err != nil {
		return 0, err
	}
	t2, err := s.pool.Exec(ctx, `UPDATE campaign_spins SET state = 'EXPIRED'
		WHERE state IN ('WON','PENDING_PICKUP') AND pickup_expires_at IS NOT NULL AND pickup_expires_at < $1`, now)
	if err != nil {
		return 0, err
	}
	return t1.RowsAffected() + t2.RowsAffected(), nil
}

// RunExpiry chạy ExpirePickups ngay rồi mỗi interval (mặc định 1 giờ) tới khi ctx kết thúc.
func (s *Service) RunExpiry(ctx context.Context, interval time.Duration, onErr func(error), onDone func(int64)) {
	if interval <= 0 {
		interval = time.Hour
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		n, err := s.ExpirePickups(ctx)
		switch {
		case err != nil && ctx.Err() == nil && onErr != nil:
			onErr(err)
		case err == nil && n > 0 && onDone != nil:
			onDone(n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
