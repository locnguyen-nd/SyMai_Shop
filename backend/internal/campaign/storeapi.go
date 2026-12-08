package campaign

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/customer"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/store"
)

const cacheActive = "public, s-maxage=30, stale-while-revalidate=60"

// ---------------------------------------------------------------- GET /store/campaigns/active

type publicPrize struct {
	ID       int64   `json:"id"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	ImageURL *string `json:"image_url"`
	Rank     *int    `json:"rank"`
	Winners  int     `json:"winners"`
}

type publicCampaign struct {
	ID          int64         `json:"id"`
	Kind        string        `json:"kind"`
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	Intro       *string       `json:"intro"`
	BannerURL   *string       `json:"banner_url"`
	RulesText   string        `json:"rules_text"`
	LegalRef    *string       `json:"legal_ref"`
	StartsAt    time.Time     `json:"starts_at"`
	EndsAt      time.Time     `json:"ends_at"`
	AnnounceAt  *time.Time    `json:"announce_at"`
	AnnouncedAt *time.Time    `json:"announced_at"`
	NumberMin   *int          `json:"number_min"`
	NumberMax   *int          `json:"number_max"`
	Prizes      []publicPrize `json:"prizes"`
}

// handleActive: chương trình đang chạy (trong khung thời gian), cộng chương trình NUMBER đã công bố trong 30 ngày để trang kết quả tìm được id.
// Không lộ weight/stock/ngân sách.
func (s *Service) handleActive(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	now := s.Now()
	rows, err := s.pool.Query(ctx, `SELECT `+campaignCols+` FROM campaigns
		WHERE (status = 'ACTIVE' AND starts_at <= $1 AND ends_at > $1)
		   OR (kind = 'NUMBER' AND status IN ('ACTIVE','ENDED') AND announced_at IS NOT NULL AND announced_at > $1 - interval '30 days')
		ORDER BY starts_at DESC, id DESC LIMIT 50`, now)
	if err != nil {
		return err
	}
	var cs []*Campaign
	for rows.Next() {
		c, err := s.scanCampaign(rows)
		if err != nil {
			rows.Close()
			return err
		}
		cs = append(cs, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	items := make([]publicCampaign, 0, len(cs))
	idx := map[int64]int{}
	ids := make([]int64, 0, len(cs))
	for _, c := range cs {
		idx[c.ID] = len(items)
		ids = append(ids, c.ID)
		items = append(items, publicCampaign{ID: c.ID, Kind: c.Kind, Slug: c.Slug, Name: c.Name, Intro: c.Intro, BannerURL: c.BannerURL,
			RulesText: c.RulesText, LegalRef: c.LegalRef, StartsAt: c.StartsAt, EndsAt: c.EndsAt, AnnounceAt: c.AnnounceAt,
			AnnouncedAt: c.AnnouncedAt, NumberMin: c.NumberMin, NumberMax: c.NumberMax, Prizes: []publicPrize{}})
	}
	if len(ids) > 0 {
		// WHEEL: trả cả ô "Không trúng" (theo sort_order, id) để client chia ô và dùng wheel_index; NUMBER: chỉ giải thật.
		pr, err := s.pool.Query(ctx, `SELECT p.campaign_id, p.id, p.kind::text, p.name, p.image_key, p.rank, p.winners
			FROM campaign_prizes p JOIN campaigns c ON c.id = p.campaign_id
			WHERE p.campaign_id = ANY($1) AND (p.kind <> 'NONE' OR c.kind = 'WHEEL') ORDER BY p.campaign_id, p.sort_order, p.id`, ids)
		if err != nil {
			return err
		}
		defer pr.Close()
		for pr.Next() {
			var cid int64
			var p publicPrize
			var key *string
			if err := pr.Scan(&cid, &p.ID, &p.Kind, &p.Name, &key, &p.Rank, &p.Winners); err != nil {
				return err
			}
			p.ImageURL = s.mediaURL(key)
			items[idx[cid]].Prizes = append(items[idx[cid]].Prizes, p)
		}
		if err := pr.Err(); err != nil {
			return err
		}
	}
	w.Header().Set("Cache-Control", cacheActive)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// ---------------------------------------------------------------- POST /store/campaigns/{id}/take-number

type takeNumberInput struct {
	FullName       string `json:"full_name"`
	Phone          string `json:"phone"`
	Consent        bool   `json:"consent"`
	TurnstileToken string `json:"turnstile_token"`
}

type takeNumberResult struct {
	Number     int        `json:"number"`
	NumberText string     `json:"number_text"`
	AnnounceAt *time.Time `json:"announce_at"`
	Already    bool       `json:"already"`
	Message    string     `json:"message"`
}

func (s *Service) limitIP(r *http.Request, bucket string) error {
	ip := store.ClientIP(r)
	if ip != "" && !s.lim.Hit(bucket+":ip:"+ip, s.cfg.IPLimit, s.cfg.IPWindow, s.Now()) {
		return tooMany("too many requests from this address, try again later")
	}
	return nil
}

func (s *Service) limitPhone(bucket, phone string) error {
	if !s.lim.Hit(bucket+":phone:"+phone, s.cfg.PhoneDayLimit, 24*time.Hour, s.Now()) {
		return tooMany("too many requests for this phone number today")
	}
	return nil
}

func (s *Service) handleTakeNumber(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var in takeNumberInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := s.limitIP(r, "take"); err != nil {
		return err
	}
	var errs []httpx.FieldError
	name, fe := ValidateFullName(in.FullName)
	if fe != nil {
		errs = append(errs, *fe)
	}
	phone, ok := customer.NormalizePhone(in.Phone)
	if !ok {
		errs = append(errs, httpx.FieldError{Field: "phone", Message: "invalid Vietnamese phone number"})
	}
	if !in.Consent {
		errs = append(errs, httpx.FieldError{Field: "consent", Message: "must accept the rules and personal data processing"})
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	if err := s.limitPhone("take", phone); err != nil {
		return err
	}
	ip := store.ClientIP(r)
	if s.guard != nil {
		if err := s.guard.VerifyTurnstile(r.Context(), in.TurnstileToken, ip); err != nil {
			return err
		}
	}
	res, err := s.TakeNumber(r.Context(), id, name, phone, hashIP(ip, id))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, res)
	return nil
}

// TakeNumber cấp số cho SĐT (đã chuẩn hóa) trong 1 transaction: advisory lock theo (chương trình, SĐT) để mỗi SĐT đúng 1 số,
// số chọn bằng CSPRNG, trùng UNIQUE(campaign_id, number) thì thử lại. Gọi lại cùng SĐT trả số cũ (already=true).
func (s *Service) TakeNumber(ctx context.Context, campaignID int64, fullName, phone, ipHash string) (*takeNumberResult, error) {
	var res *takeNumberResult
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("campaign:%d:%s", campaignID, phone)); err != nil {
			return err
		}
		c, err := s.getCampaign(ctx, tx, campaignID, false)
		if err != nil {
			return err
		}
		if c.Kind != KindNumber {
			return httpx.NotFound("campaign not found")
		}
		existing, err := s.existingNumber(ctx, tx, campaignID, phone)
		if err != nil {
			return err
		}
		if existing != nil {
			res = s.numberResult(c, *existing, true)
			return nil
		}
		now := s.Now()
		if c.Status != StatusActive || now.Before(c.StartsAt) || !now.Before(c.EndsAt) || c.NumberMin == nil || c.NumberMax == nil {
			return conflict(CodeNotActive, "Chương trình chưa mở hoặc đã đóng", "campaign is not active")
		}
		lo, hi := *c.NumberMin, *c.NumberMax
		total := int64(hi - lo + 1)
		for attempt := 0; attempt < maxAttempts; attempt++ {
			var issued int64
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM campaign_numbers WHERE campaign_id = $1`, campaignID).Scan(&issued); err != nil {
				return err
			}
			free := total - issued
			if free <= 0 {
				return conflict(CodeNumbersExhausted, "Đã hết số", "no numbers left")
			}
			var cand int
			if issued*2 < total && attempt < 6 {
				// còn thưa: bốc ngẫu nhiên trong dải
				k, err := s.rnd(total)
				if err != nil {
					return err
				}
				cand = lo + int(k)
			} else {
				// đã dày hoặc va chạm liên tiếp: bốc thứ tự k trong các số còn trống
				k, err := s.rnd(free)
				if err != nil {
					return err
				}
				err = tx.QueryRow(ctx, `SELECT g FROM generate_series($2::int, $3::int) g
					WHERE NOT EXISTS (SELECT 1 FROM campaign_numbers n WHERE n.campaign_id = $1 AND n.number = g)
					ORDER BY g OFFSET $4 LIMIT 1`, campaignID, lo, hi, k).Scan(&cand)
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				if err != nil {
					return err
				}
			}
			tag, err := tx.Exec(ctx, `INSERT INTO campaign_numbers (campaign_id, number, full_name, phone, consent_at, ip_hash)
				VALUES ($1,$2,$3,$4,$5,NULLIF($6,'')) ON CONFLICT DO NOTHING`, campaignID, cand, fullName, phone, now, ipHash)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				res = s.numberResult(c, cand, false)
				return nil
			}
			// ON CONFLICT: số đã bị người khác lấy (hoặc SĐT đã có, trường hợp hiếm) -> kiểm lại rồi thử số khác
			if existing, err := s.existingNumber(ctx, tx, campaignID, phone); err != nil {
				return err
			} else if existing != nil {
				res = s.numberResult(c, *existing, true)
				return nil
			}
		}
		return conflict(httpx.CodeConflict, "Hệ thống đang bận, vui lòng thử lại", "could not allocate a number, retry")
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) existingNumber(ctx context.Context, q queryer, campaignID int64, phone string) (*int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT number FROM campaign_numbers WHERE campaign_id = $1 AND phone = $2`, campaignID, phone).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (s *Service) numberResult(c *Campaign, n int, already bool) *takeNumberResult {
	msg := "Hãy chụp màn hình lại số này để nhận giải khi shop công bố."
	if already {
		msg = "Bạn đã lấy số rồi, đây là số của bạn. Hãy chụp màn hình lại số này."
	}
	return &takeNumberResult{Number: n, NumberText: FormatNumber(n, derefInt(c.NumberMax)), AnnounceAt: c.AnnounceAt, Already: already, Message: msg}
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// ---------------------------------------------------------------- GET /store/campaigns/{id}/my-prize

func (s *Service) handleMyPrize(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err := s.limitIP(r, "my"); err != nil {
		return err
	}
	phone, ok := customer.NormalizePhone(r.URL.Query().Get("phone"))
	if !ok {
		return bad("phone", "invalid Vietnamese phone number")
	}
	if err := s.limitPhone("my", phone); err != nil {
		return err
	}
	ctx := r.Context()
	c, err := s.getCampaign(ctx, s.pool, id, false)
	if err != nil {
		return err
	}
	if c.Status == StatusDraft {
		return httpx.NotFound("campaign not found")
	}
	if c.Kind == KindWheel {
		return s.wheelMyPrize(ctx, w, c, phone)
	}
	out := map[string]any{"number": nil, "number_text": nil, "prize": nil, "state": nil, "announced": c.AnnouncedAt != nil, "announce_at": c.AnnounceAt}
	var number int
	var state, pname, pkind *string
	var pid *int64
	var prank *int
	var pimg *string
	err = s.pool.QueryRow(ctx, `SELECT n.number, n.state::text, p.id, p.kind::text, p.name, p.rank, p.image_key
		FROM campaign_numbers n LEFT JOIN campaign_prizes p ON p.id = n.prize_id
		WHERE n.campaign_id = $1 AND n.phone = $2`, id, phone).Scan(&number, &state, &pid, &pkind, &pname, &prank, &pimg)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil {
		out["number"], out["number_text"] = number, FormatNumber(number, derefInt(c.NumberMax))
		if pid != nil && state != nil && *state != StateVoid {
			out["state"] = *state
			out["prize"] = map[string]any{"id": *pid, "kind": *pkind, "name": *pname, "rank": prank, "image_url": s.mediaURL(pimg)}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// ---------------------------------------------------------------- GET /store/campaigns/{id}/winners

type winnerOut struct {
	Rank           *int   `json:"rank"`
	PrizeName      string `json:"prize_name"`
	NumberText     string `json:"number_text"`
	PhoneMasked    string `json:"phone_masked"`
	FullNameMasked string `json:"full_name_masked"`
}

func (s *Service) handleWinners(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	c, err := s.getCampaign(ctx, s.pool, id, false)
	if err != nil {
		return err
	}
	if c.Kind != KindNumber || c.Status == StatusDraft {
		return httpx.NotFound("campaign not found")
	}
	rows, err := s.pool.Query(ctx, `SELECT p.rank, p.name, n.number, n.phone, n.full_name
		FROM campaign_numbers n JOIN campaign_prizes p ON p.id = n.prize_id
		WHERE n.campaign_id = $1 AND n.state IS DISTINCT FROM 'VOID'
		ORDER BY p.rank NULLS LAST, p.sort_order, n.id`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []winnerOut{}
	for rows.Next() {
		var o winnerOut
		var num int
		var phone, name string
		if err := rows.Scan(&o.Rank, &o.PrizeName, &num, &phone, &name); err != nil {
			return err
		}
		o.NumberText, o.PhoneMasked, o.FullNameMasked = FormatNumber(num, derefInt(c.NumberMax)), MaskPhone(phone), MaskName(name)
		list = append(list, o)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "public, s-maxage=30")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"announced": c.AnnouncedAt != nil, "winners": list})
	return nil
}
