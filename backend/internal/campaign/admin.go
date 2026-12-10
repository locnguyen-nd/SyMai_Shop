package campaign

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// ---------------------------------------------------------------- model

// Campaign là chương trình (admin thấy đủ trường).
type Campaign struct {
	ID                  int64           `json:"id"`
	Kind                string          `json:"kind"`
	Status              string          `json:"status"`
	Name                string          `json:"name"`
	Slug                string          `json:"slug"`
	BannerKey           *string         `json:"banner_key"`
	BannerURL           *string         `json:"banner_url"`
	Intro               *string         `json:"intro"`
	RulesText           string          `json:"rules_text"`
	LegalRef            *string         `json:"legal_ref"`
	StartsAt            time.Time       `json:"starts_at"`
	EndsAt              time.Time       `json:"ends_at"`
	OrderWindowHours    int             `json:"order_window_hours"`
	Channels            []string        `json:"channels"`
	EarnTiers           json.RawMessage `json:"earn_tiers"`
	MaxSpinsPerPhone    int             `json:"max_spins_per_phone"`
	MaxSpinsPerPhoneDay *int            `json:"max_spins_per_phone_day"`
	TotalBudget         int64           `json:"total_budget"`
	DailyBudget         *int64          `json:"daily_budget"`
	SpentBudget         int64           `json:"spent_budget"`
	NumberMin           *int            `json:"number_min"`
	NumberMax           *int            `json:"number_max"`
	AnnounceAt          *time.Time      `json:"announce_at"`
	AnnouncedAt         *time.Time      `json:"announced_at"`
	PickupDays          int             `json:"pickup_days"`
	WinMessage          *string         `json:"win_message"`
	LoseMessage         *string         `json:"lose_message"`
	RequireOTP          bool            `json:"require_otp"`
	CreatedBy           *int64          `json:"created_by"`
	CreatedAt           time.Time       `json:"created_at"`
	Prizes              []Prize         `json:"prizes,omitempty"`
	Warnings            []string        `json:"warnings,omitempty"` // cảnh báo không chặn khi activate
}

// Prize là giải thưởng của chương trình (admin).
type Prize struct {
	ID               int64   `json:"id"`
	Kind             string  `json:"kind"`
	Name             string  `json:"name"`
	ImageKey         *string `json:"image_key"`
	ImageURL         *string `json:"image_url"`
	Rank             *int    `json:"rank"`
	Weight           int     `json:"weight"`
	Winners          int     `json:"winners"`
	Stock            *int    `json:"stock"`
	Used             int     `json:"used"`
	ValueVND         int64   `json:"value_vnd"`
	VoucherKind      *string `json:"voucher_kind"`
	VoucherValue     *int64  `json:"voucher_value"`
	VoucherMinOrder  *int64  `json:"voucher_min_order"`
	VoucherValidDays *int    `json:"voucher_valid_days"`
	Points           *int    `json:"points"`
	SortOrder        int     `json:"sort_order"`
}

// PrizeInput là một giải trong PUT /prizes (id có = sửa giải cũ, không có = thêm mới).
type PrizeInput struct {
	ID               *int64  `json:"id"`
	Kind             string  `json:"kind"`
	Name             string  `json:"name"`
	ImageKey         *string `json:"image_key"`
	Rank             *int    `json:"rank"`
	Weight           int     `json:"weight"`
	Winners          *int    `json:"winners"`
	Stock            *int    `json:"stock"`
	ValueVND         int64   `json:"value_vnd"`
	VoucherKind      *string `json:"voucher_kind"`
	VoucherValue     *int64  `json:"voucher_value"`
	VoucherMinOrder  *int64  `json:"voucher_min_order"`
	VoucherValidDays *int    `json:"voucher_valid_days"`
	Points           *int    `json:"points"`
}

// CampaignInput dùng cho POST (tạo) và PATCH (trường nil = giữ nguyên; chuỗi rỗng ở trường text tùy chọn = xóa).
type CampaignInput struct {
	Kind                *string          `json:"kind"`
	Name                *string          `json:"name"`
	Slug                *string          `json:"slug"`
	BannerKey           *string          `json:"banner_key"`
	Intro               *string          `json:"intro"`
	RulesText           *string          `json:"rules_text"`
	LegalRef            *string          `json:"legal_ref"`
	StartsAt            *time.Time       `json:"starts_at"`
	EndsAt              *time.Time       `json:"ends_at"`
	OrderWindowHours    *int             `json:"order_window_hours"`
	Channels            []string         `json:"channels"`
	EarnTiers           *json.RawMessage `json:"earn_tiers"`
	MaxSpinsPerPhone    *int             `json:"max_spins_per_phone"`
	MaxSpinsPerPhoneDay *int             `json:"max_spins_per_phone_day"`
	TotalBudget         *int64           `json:"total_budget"`
	DailyBudget         *int64           `json:"daily_budget"`
	NumberMin           *int             `json:"number_min"`
	NumberMax           *int             `json:"number_max"`
	AnnounceAt          *time.Time       `json:"announce_at"`
	PickupDays          *int             `json:"pickup_days"`
	WinMessage          *string          `json:"win_message"`
	LoseMessage         *string          `json:"lose_message"`
	RequireOTP          *bool            `json:"require_otp"`
}

// onlyDescriptive: input chỉ chứa trường mô tả được sửa khi chương trình đang ACTIVE.
func (in *CampaignInput) onlyDescriptive() bool {
	return in.Kind == nil && in.Slug == nil && in.RulesText == nil && in.StartsAt == nil && in.EndsAt == nil &&
		in.OrderWindowHours == nil && in.Channels == nil && in.EarnTiers == nil && in.MaxSpinsPerPhone == nil &&
		in.MaxSpinsPerPhoneDay == nil && in.TotalBudget == nil && in.DailyBudget == nil && in.NumberMin == nil &&
		in.NumberMax == nil && in.PickupDays == nil && in.RequireOTP == nil
}

func optText(p *string) *string {
	if p == nil {
		return nil
	}
	v := strings.TrimSpace(*p)
	if v == "" {
		return nil
	}
	return &v
}

// apply gộp input vào c. Chỉ ghi đè khi input có giá trị.
func (in *CampaignInput) apply(c *Campaign) {
	if in.Name != nil {
		c.Name = strings.TrimSpace(*in.Name)
	}
	if in.Slug != nil {
		c.Slug = strings.TrimSpace(*in.Slug)
	}
	if in.BannerKey != nil {
		c.BannerKey = optText(in.BannerKey)
	}
	if in.Intro != nil {
		c.Intro = optText(in.Intro)
	}
	if in.RulesText != nil {
		c.RulesText = strings.TrimSpace(*in.RulesText)
	}
	if in.LegalRef != nil {
		c.LegalRef = optText(in.LegalRef)
	}
	if in.StartsAt != nil {
		c.StartsAt = *in.StartsAt
	}
	if in.EndsAt != nil {
		c.EndsAt = *in.EndsAt
	}
	if in.OrderWindowHours != nil {
		c.OrderWindowHours = *in.OrderWindowHours
	}
	if in.Channels != nil {
		c.Channels = in.Channels
	}
	if in.EarnTiers != nil {
		c.EarnTiers = *in.EarnTiers
	}
	if in.MaxSpinsPerPhone != nil {
		c.MaxSpinsPerPhone = *in.MaxSpinsPerPhone
	}
	if in.MaxSpinsPerPhoneDay != nil {
		c.MaxSpinsPerPhoneDay = in.MaxSpinsPerPhoneDay
	}
	if in.TotalBudget != nil {
		c.TotalBudget = *in.TotalBudget
	}
	if in.DailyBudget != nil {
		c.DailyBudget = in.DailyBudget
	}
	if in.NumberMin != nil {
		c.NumberMin = in.NumberMin
	}
	if in.NumberMax != nil {
		c.NumberMax = in.NumberMax
	}
	if in.AnnounceAt != nil {
		c.AnnounceAt = in.AnnounceAt
	}
	if in.PickupDays != nil {
		c.PickupDays = *in.PickupDays
	}
	if in.WinMessage != nil {
		c.WinMessage = optText(in.WinMessage)
	}
	if in.LoseMessage != nil {
		c.LoseMessage = optText(in.LoseMessage)
	}
	if in.RequireOTP != nil {
		c.RequireOTP = *in.RequireOTP
	}
}

// ValidateCampaign kiểm các trường chung (cả khi lưu nháp).
func ValidateCampaign(c *Campaign) []httpx.FieldError {
	var errs []httpx.FieldError
	add := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }
	if n := len([]rune(c.Name)); n < 1 || n > 200 {
		add("name", "required, max 200 characters")
	}
	if c.Kind != KindWheel && c.Kind != KindNumber {
		add("kind", "must be WHEEL or NUMBER")
	}
	if c.Slug != "" && (len(c.Slug) > 80 || !slugRe.MatchString(c.Slug)) {
		add("slug", "lowercase letters, digits and hyphens, max 80")
	}
	if c.StartsAt.IsZero() {
		add("starts_at", "required")
	}
	if c.EndsAt.IsZero() {
		add("ends_at", "required")
	}
	if !c.StartsAt.IsZero() && !c.EndsAt.IsZero() && !c.EndsAt.After(c.StartsAt) {
		add("ends_at", "must be after starts_at")
	}
	if c.PickupDays < 1 || c.PickupDays > 365 {
		add("pickup_days", "must be 1..365")
	}
	if c.OrderWindowHours < 1 || c.OrderWindowHours > 24*30 {
		add("order_window_hours", "must be 1..720")
	}
	if c.MaxSpinsPerPhone < 1 {
		add("max_spins_per_phone", "must be >= 1")
	}
	if c.MaxSpinsPerPhoneDay != nil && *c.MaxSpinsPerPhoneDay < 1 {
		add("max_spins_per_phone_day", "must be >= 1")
	}
	if c.TotalBudget < 0 || (c.DailyBudget != nil && *c.DailyBudget < 0) {
		add("total_budget", "must be >= 0")
	}
	for _, ch := range c.Channels {
		if ch != "WEB" && ch != "POS" {
			add("channels", "must contain WEB or POS only")
			break
		}
	}
	if len(c.Channels) == 0 {
		add("channels", "at least one channel")
	}
	if len(c.EarnTiers) > 0 {
		var tiers []struct {
			MinOrder int64 `json:"min_order"`
			Spins    int   `json:"spins"`
		}
		if err := json.Unmarshal(c.EarnTiers, &tiers); err != nil || len(tiers) == 0 {
			add("earn_tiers", "must be a non-empty array of {min_order, spins}")
		} else {
			for _, t := range tiers {
				if t.MinOrder < 0 || t.Spins < 1 {
					add("earn_tiers", "min_order >= 0 and spins >= 1")
					break
				}
			}
		}
	}
	if c.NumberMin != nil && *c.NumberMin < 0 {
		add("number_min", "must be >= 0")
	}
	if c.NumberMin != nil && c.NumberMax != nil {
		if *c.NumberMax < *c.NumberMin {
			add("number_max", "must be >= number_min")
		} else if *c.NumberMax-*c.NumberMin+1 > maxRange {
			add("number_max", fmt.Sprintf("range too large (max %d numbers)", maxRange))
		}
	}
	return errs
}

// ActivationErrors kiểm điều kiện kích hoạt (mục 2.2 và 13). Rỗng = đủ điều kiện.
func ActivationErrors(c *Campaign, prizes []Prize, now time.Time) []httpx.FieldError {
	errs := ValidateCampaign(c)
	add := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }
	if strings.TrimSpace(c.RulesText) == "" {
		add("rules_text", "required before activation")
	}
	if !c.EndsAt.After(now) {
		add("ends_at", "must be in the future")
	}
	switch c.Kind {
	case KindNumber:
		if c.NumberMin == nil || c.NumberMax == nil {
			add("number_min", "number range is required")
		} else if *c.NumberMin >= *c.NumberMax {
			add("number_max", "must be greater than number_min")
		}
		real, totalWinners := 0, 0
		for _, p := range prizes {
			if p.Kind != "NONE" {
				real++
				totalWinners += p.Winners
			}
		}
		if real < 1 {
			add("prizes", "at least one prize is required")
		}
		if c.NumberMin != nil && c.NumberMax != nil && totalWinners > *c.NumberMax-*c.NumberMin+1 {
			add("prizes", "total winners exceeds the number range")
		}
	case KindWheel:
		sum, hasNone := 0, false
		for _, p := range prizes {
			sum += p.Weight
			if p.Kind == "NONE" {
				hasNone = true
			}
		}
		if len(prizes) == 0 || sum != 100 {
			add("prizes", fmt.Sprintf("weights must sum to 100 (current %d)", sum))
		}
		if !hasNone {
			add("prizes", "a NONE (no win) prize is required")
		}
		if c.TotalBudget <= 0 {
			add("total_budget", "must be > 0")
		}
	}
	return errs
}

// ValidatePrizes kiểm danh sách giải theo loại chương trình.
func ValidatePrizes(kind string, in []PrizeInput) []httpx.FieldError {
	var errs []httpx.FieldError
	if len(in) > 50 {
		return []httpx.FieldError{{Field: "prizes", Message: "max 50 prizes"}}
	}
	ranks := map[int]bool{}
	for i, p := range in {
		f := fmt.Sprintf("prizes[%d]", i)
		add := func(sub, m string) { errs = append(errs, httpx.FieldError{Field: f + "." + sub, Message: m}) }
		switch p.Kind {
		case "NONE", "VOUCHER", "POINTS", "PHYSICAL":
		default:
			add("kind", "must be NONE, VOUCHER, POINTS or PHYSICAL")
		}
		if n := len([]rune(strings.TrimSpace(p.Name))); n < 1 || n > 200 {
			add("name", "required, max 200 characters")
		}
		if p.Weight < 0 || p.Weight > 100 {
			add("weight", "must be 0..100")
		}
		if p.Stock != nil && *p.Stock < 0 {
			add("stock", "must be >= 0")
		}
		if p.ValueVND < 0 {
			add("value_vnd", "must be >= 0")
		}
		if p.Kind == "VOUCHER" {
			if p.VoucherKind == nil || (*p.VoucherKind != "PERCENT" && *p.VoucherKind != "AMOUNT") {
				add("voucher_kind", "must be PERCENT or AMOUNT")
			}
			if p.VoucherValue == nil || *p.VoucherValue <= 0 {
				add("voucher_value", "must be > 0")
			} else if p.VoucherKind != nil && *p.VoucherKind == "PERCENT" && *p.VoucherValue > 100 {
				add("voucher_value", "percent must be <= 100")
			}
		}
		if p.Kind == "POINTS" && (p.Points == nil || *p.Points <= 0) {
			add("points", "must be > 0")
		}
		if kind == KindNumber {
			if p.Kind == "NONE" {
				add("kind", "NONE prize is not used in NUMBER campaigns")
			}
			if p.Rank == nil || *p.Rank < 1 {
				add("rank", "required, >= 1")
			} else if ranks[*p.Rank] {
				add("rank", "duplicate rank")
			} else {
				ranks[*p.Rank] = true
			}
			if p.Winners == nil || *p.Winners < 1 || *p.Winners > 1000 {
				add("winners", "required, 1..1000")
			}
		}
	}
	return errs
}

// ---------------------------------------------------------------- truy vấn

const campaignCols = `id, kind::text, status::text, name, slug::text, banner_key, intro, rules_text, legal_ref, starts_at, ends_at,
	order_window_hours, channels::text[], earn_tiers, max_spins_per_phone, max_spins_per_phone_day, total_budget, daily_budget,
	spent_budget, number_min, number_max, announce_at, announced_at, pickup_days, win_message, lose_message, require_otp,
	created_by, created_at`

func (s *Service) scanCampaign(row pgx.Row) (*Campaign, error) {
	var c Campaign
	var tiers []byte
	err := row.Scan(&c.ID, &c.Kind, &c.Status, &c.Name, &c.Slug, &c.BannerKey, &c.Intro, &c.RulesText, &c.LegalRef, &c.StartsAt, &c.EndsAt,
		&c.OrderWindowHours, &c.Channels, &tiers, &c.MaxSpinsPerPhone, &c.MaxSpinsPerPhoneDay, &c.TotalBudget, &c.DailyBudget,
		&c.SpentBudget, &c.NumberMin, &c.NumberMax, &c.AnnounceAt, &c.AnnouncedAt, &c.PickupDays, &c.WinMessage, &c.LoseMessage, &c.RequireOTP,
		&c.CreatedBy, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("campaign not found")
	}
	if err != nil {
		return nil, err
	}
	c.EarnTiers = tiers
	c.BannerURL = s.mediaURL(c.BannerKey)
	return &c, nil
}

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (s *Service) getCampaign(ctx context.Context, q queryer, id int64, lock bool) (*Campaign, error) {
	sql := `SELECT ` + campaignCols + ` FROM campaigns WHERE id = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	return s.scanCampaign(q.QueryRow(ctx, sql, id))
}

const prizeCols = `id, kind::text, name, image_key, rank, weight, winners, stock, used, value_vnd, voucher_kind::text, voucher_value,
	voucher_min_order, voucher_valid_days, points, sort_order`

func (s *Service) loadPrizes(ctx context.Context, q queryer, campaignID int64) ([]Prize, error) {
	rows, err := q.Query(ctx, `SELECT `+prizeCols+` FROM campaign_prizes WHERE campaign_id = $1 ORDER BY sort_order, id`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Prize{}
	for rows.Next() {
		var p Prize
		if err := rows.Scan(&p.ID, &p.Kind, &p.Name, &p.ImageKey, &p.Rank, &p.Weight, &p.Winners, &p.Stock, &p.Used, &p.ValueVND,
			&p.VoucherKind, &p.VoucherValue, &p.VoucherMinOrder, &p.VoucherValidDays, &p.Points, &p.SortOrder); err != nil {
			return nil, err
		}
		p.ImageURL = s.mediaURL(p.ImageKey)
		out = append(out, p)
	}
	return out, rows.Err()
}

func isUnique(err error, constraint string) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505" && (constraint == "" || pe.ConstraintName == constraint)
}

// ---------------------------------------------------------------- handlers

func (s *Service) hList(w http.ResponseWriter, r *http.Request) error {
	kind, status := r.URL.Query().Get("kind"), r.URL.Query().Get("status")
	if kind != "" && kind != KindWheel && kind != KindNumber {
		return bad("kind", "must be WHEEL or NUMBER")
	}
	switch status {
	case "", StatusDraft, StatusActive, StatusPaused, StatusEnded:
	default:
		return bad("status", "invalid status")
	}
	rows, err := s.pool.Query(r.Context(), `SELECT `+campaignCols+` FROM campaigns
		WHERE ($1 = '' OR kind::text = $1) AND ($2 = '' OR status::text = $2) ORDER BY id DESC LIMIT 200`, kind, status)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []*Campaign{}
	for rows.Next() {
		c, err := s.scanCampaign(rows)
		if err != nil {
			return err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Service) respondCampaign(ctx context.Context, w http.ResponseWriter, status int, id int64, warnings ...string) error {
	c, err := s.getCampaign(ctx, s.pool, id, false)
	if err != nil {
		return err
	}
	c.Warnings = warnings
	if c.Prizes, err = s.loadPrizes(ctx, s.pool, id); err != nil {
		return err
	}
	httpx.WriteJSON(w, status, c)
	return nil
}

func (s *Service) hGet(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return s.respondCampaign(r.Context(), w, http.StatusOK, id)
}

func (s *Service) hCreate(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in CampaignInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	c := &Campaign{Status: StatusDraft, OrderWindowHours: 24, Channels: []string{"WEB", "POS"},
		EarnTiers: json.RawMessage(`[{"min_order":0,"spins":1}]`), MaxSpinsPerPhone: 1, PickupDays: 30}
	if in.Kind != nil {
		c.Kind = *in.Kind
	}
	in.apply(c)
	if errs := ValidateCampaign(c); len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	autoSlug := c.Slug == ""
	var id int64
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var ierr error
		for try := 0; try < 4; try++ {
			if autoSlug {
				suffix := ""
				if try > 0 {
					n, _ := cryptoRand(65536)
					suffix = fmt.Sprintf("-%04x", n)
				}
				if ierr = tx.QueryRow(r.Context(), `SELECT left(trim(both '-' from regexp_replace(f_unaccent($1), '[^a-z0-9]+', '-', 'g')), 70)`, c.Name).Scan(&c.Slug); ierr != nil {
					return ierr
				}
				if c.Slug == "" {
					c.Slug = "chuong-trinh"
				}
				c.Slug += suffix
			}
			sp := "sp_slug"
			if _, ierr = tx.Exec(r.Context(), "SAVEPOINT "+sp); ierr != nil {
				return ierr
			}
			ierr = tx.QueryRow(r.Context(), `INSERT INTO campaigns (kind, status, name, slug, banner_key, intro, rules_text, legal_ref, starts_at, ends_at,
				order_window_hours, channels, earn_tiers, max_spins_per_phone, max_spins_per_phone_day, total_budget, daily_budget,
				number_min, number_max, announce_at, pickup_days, win_message, lose_message, require_otp, created_by)
				VALUES ($1::campaign_kind,'DRAFT',$2,$3::text,$4,$5,$6,$7,$8,$9,$10,$11::text[]::order_channel[],$12::jsonb,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24)
				RETURNING id`,
				c.Kind, c.Name, c.Slug, c.BannerKey, c.Intro, c.RulesText, c.LegalRef, c.StartsAt, c.EndsAt,
				c.OrderWindowHours, c.Channels, string(c.EarnTiers), c.MaxSpinsPerPhone, c.MaxSpinsPerPhoneDay, c.TotalBudget, c.DailyBudget,
				c.NumberMin, c.NumberMax, c.AnnounceAt, c.PickupDays, c.WinMessage, c.LoseMessage, c.RequireOTP, p.UserID).Scan(&id)
			if ierr == nil {
				_, _ = tx.Exec(r.Context(), "RELEASE SAVEPOINT "+sp)
				break
			}
			if _, rerr := tx.Exec(r.Context(), "ROLLBACK TO SAVEPOINT "+sp); rerr != nil {
				return rerr
			}
			if !isUnique(ierr, "") || !autoSlug {
				if isUnique(ierr, "") {
					return conflict(httpx.CodeConflict, "Slug đã tồn tại", "slug already exists")
				}
				return ierr
			}
		}
		if ierr != nil {
			return ierr
		}
		return audit(r.Context(), tx, r, p.UserID, "campaign.create", "campaign", id, map[string]any{"kind": c.Kind, "name": c.Name})
	})
	if err != nil {
		return err
	}
	return s.respondCampaign(r.Context(), w, http.StatusCreated, id)
}

func (s *Service) hPatch(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in CampaignInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		c, err := s.getCampaign(r.Context(), tx, id, true)
		if err != nil {
			return err
		}
		switch {
		case c.Status == StatusEnded:
			return conflict(httpx.CodeConflict, "Chương trình đã kết thúc", "campaign ended: not editable")
		case c.Status == StatusActive && !in.onlyDescriptive():
			return conflict(httpx.CodeConflict, "Chương trình đang chạy", "only name, intro, banner, legal_ref, messages and announce_at can be edited while ACTIVE; pause first")
		}
		in.apply(c)
		if errs := ValidateCampaign(c); len(errs) > 0 {
			return httpx.Validation(errs...)
		}
		_, err = tx.Exec(r.Context(), `UPDATE campaigns SET name=$2, slug=$3::text, banner_key=$4, intro=$5, rules_text=$6, legal_ref=$7, starts_at=$8, ends_at=$9,
			order_window_hours=$10, channels=$11::text[]::order_channel[], earn_tiers=$12::jsonb, max_spins_per_phone=$13, max_spins_per_phone_day=$14,
			total_budget=$15, daily_budget=$16, number_min=$17, number_max=$18, announce_at=$19, pickup_days=$20, win_message=$21, lose_message=$22,
			require_otp=$23 WHERE id=$1`,
			id, c.Name, c.Slug, c.BannerKey, c.Intro, c.RulesText, c.LegalRef, c.StartsAt, c.EndsAt,
			c.OrderWindowHours, c.Channels, string(c.EarnTiers), c.MaxSpinsPerPhone, c.MaxSpinsPerPhoneDay,
			c.TotalBudget, c.DailyBudget, c.NumberMin, c.NumberMax, c.AnnounceAt, c.PickupDays, c.WinMessage, c.LoseMessage, c.RequireOTP)
		if err != nil {
			if isUnique(err, "") {
				return conflict(httpx.CodeConflict, "Slug đã tồn tại", "slug already exists")
			}
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "campaign.update", "campaign", id, map[string]any{"status": c.Status})
	})
	if err != nil {
		return err
	}
	return s.respondCampaign(r.Context(), w, http.StatusOK, id)
}

// transition đổi trạng thái trong transaction, khóa dòng chương trình.
func (s *Service) transition(w http.ResponseWriter, r *http.Request, action string, from []string, to string, check bool, expectedSpins int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	var warnings []string
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		c, err := s.getCampaign(r.Context(), tx, id, true)
		if err != nil {
			return err
		}
		ok := false
		for _, f := range from {
			ok = ok || c.Status == f
		}
		if !ok {
			return conflict(httpx.CodeConflict, "Trạng thái không hợp lệ", fmt.Sprintf("cannot %s a campaign in status %s", action, c.Status))
		}
		if check {
			prizes, err := s.loadPrizes(r.Context(), tx, id)
			if err != nil {
				return err
			}
			if errs := ActivationErrors(c, prizes, s.Now()); len(errs) > 0 {
				e := httpx.New(http.StatusUnprocessableEntity, CodeInvalid, "Chương trình chưa đủ điều kiện kích hoạt", "")
				e.Errors = errs
				return e
			}
			if c.Kind == KindWheel {
				warnings = ActivationWarnings(c, prizes, expectedSpins)
			}
		}
		if _, err := tx.Exec(r.Context(), `UPDATE campaigns SET status = $2::campaign_status WHERE id = $1`, id, to); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "campaign."+action, "campaign", id, map[string]any{"from": c.Status, "to": to})
	})
	if err != nil {
		return err
	}
	return s.respondCampaign(r.Context(), w, http.StatusOK, id, warnings...)
}

// hActivate: body tùy chọn {"expected_spins":N} để cảnh báo khi chi phí kỳ vọng × N vượt ngân sách (WHEEL).
func (s *Service) hActivate(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		ExpectedSpins int64 `json:"expected_spins"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
		if in.ExpectedSpins < 0 {
			return bad("expected_spins", "must be >= 0")
		}
	}
	return s.transition(w, r, "activate", []string{StatusDraft, StatusPaused}, StatusActive, true, in.ExpectedSpins)
}

func (s *Service) hPause(w http.ResponseWriter, r *http.Request) error {
	return s.transition(w, r, "pause", []string{StatusActive}, StatusPaused, false, 0)
}

func (s *Service) hEnd(w http.ResponseWriter, r *http.Request) error {
	return s.transition(w, r, "end", []string{StatusActive, StatusPaused}, StatusEnded, false, 0)
}

// hPutPrizes thay toàn bộ giải: có id = cập nhật (giữ used), không id = thêm, giải cũ vắng mặt = xóa (409 PRIZE_IN_USE nếu đã có người trúng).
func (s *Service) hPutPrizes(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in struct {
		Prizes []PrizeInput `json:"prizes"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		c, err := s.getCampaign(r.Context(), tx, id, true)
		if err != nil {
			return err
		}
		if c.Status != StatusDraft && c.Status != StatusPaused {
			return conflict(httpx.CodeConflict, "Chương trình không sửa được giải", "prizes are editable only in DRAFT or PAUSED")
		}
		if errs := ValidatePrizes(c.Kind, in.Prizes); len(errs) > 0 {
			return httpx.Validation(errs...)
		}
		old, err := s.loadPrizes(r.Context(), tx, id)
		if err != nil {
			return err
		}
		oldByID := map[int64]Prize{}
		for _, o := range old {
			oldByID[o.ID] = o
		}
		keep := map[int64]bool{}
		for i, pi := range in.Prizes {
			winners := 1
			if pi.Winners != nil {
				winners = *pi.Winners
			}
			if pi.ID != nil {
				o, ok := oldByID[*pi.ID]
				if !ok {
					return bad(fmt.Sprintf("prizes[%d].id", i), "prize does not belong to this campaign")
				}
				if pi.Stock != nil && *pi.Stock < o.Used {
					return bad(fmt.Sprintf("prizes[%d].stock", i), "stock is below used")
				}
				keep[*pi.ID] = true
				if _, err := tx.Exec(r.Context(), `UPDATE campaign_prizes SET kind=$2::prize_kind, name=$3, image_key=$4, rank=$5, weight=$6, winners=$7, stock=$8,
					value_vnd=$9, voucher_kind=$10::discount_kind, voucher_value=$11, voucher_min_order=$12, voucher_valid_days=$13, points=$14, sort_order=$15
					WHERE id=$1 AND campaign_id=$16`,
					*pi.ID, pi.Kind, strings.TrimSpace(pi.Name), optText(pi.ImageKey), pi.Rank, pi.Weight, winners, pi.Stock,
					pi.ValueVND, pi.VoucherKind, pi.VoucherValue, pi.VoucherMinOrder, pi.VoucherValidDays, pi.Points, i, id); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(r.Context(), `INSERT INTO campaign_prizes (campaign_id, kind, name, image_key, rank, weight, winners, stock, value_vnd,
				voucher_kind, voucher_value, voucher_min_order, voucher_valid_days, points, sort_order)
				VALUES ($1,$2::prize_kind,$3,$4,$5,$6,$7,$8,$9,$10::discount_kind,$11,$12,$13,$14,$15)`,
				id, pi.Kind, strings.TrimSpace(pi.Name), optText(pi.ImageKey), pi.Rank, pi.Weight, winners, pi.Stock, pi.ValueVND,
				pi.VoucherKind, pi.VoucherValue, pi.VoucherMinOrder, pi.VoucherValidDays, pi.Points, i); err != nil {
				return err
			}
		}
		for _, o := range old {
			if keep[o.ID] {
				continue
			}
			if _, err := tx.Exec(r.Context(), `DELETE FROM campaign_prizes WHERE id = $1`, o.ID); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23503" {
					return conflict(CodePrizeInUse, "Giải đã có người trúng", fmt.Sprintf("prize %d is referenced and cannot be removed", o.ID))
				}
				return err
			}
		}
		return audit(r.Context(), tx, r, p.UserID, "campaign.prizes.put", "campaign", id, map[string]any{"count": len(in.Prizes)})
	})
	if err != nil {
		return err
	}
	return s.respondCampaign(r.Context(), w, http.StatusOK, id)
}

func (s *Service) hStats(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	ctx := r.Context()
	c, err := s.getCampaign(ctx, s.pool, id, false)
	if err != nil {
		return err
	}
	prizes, err := s.loadPrizes(ctx, s.pool, id)
	if err != nil {
		return err
	}
	out := map[string]any{"campaign_id": id, "kind": c.Kind, "status": c.Status, "prizes": prizes}
	if c.Kind == KindNumber {
		var issued, won, pending, fulfilled, expired, voided, suspicious int64
		if err := s.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE prize_id IS NOT NULL),
			count(*) FILTER (WHERE state='PENDING_PICKUP'), count(*) FILTER (WHERE state='FULFILLED'),
			count(*) FILTER (WHERE state='EXPIRED'), count(*) FILTER (WHERE state='VOID')
			FROM campaign_numbers WHERE campaign_id=$1`, id).Scan(&issued, &won, &pending, &fulfilled, &expired, &voided); err != nil {
			return err
		}
		// Cảnh báo một IP lấy nhiều số (mục 5): từ 3 số trở lên.
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM campaign_numbers WHERE campaign_id=$1 AND ip_hash IS NOT NULL AND ip_hash <> ''
			GROUP BY ip_hash HAVING count(*) >= 3) x`, id).Scan(&suspicious); err != nil {
			return err
		}
		total := int64(0)
		if c.NumberMin != nil && c.NumberMax != nil {
			total = int64(*c.NumberMax - *c.NumberMin + 1)
		}
		out["numbers_issued"], out["numbers_total"], out["numbers_remaining"] = issued, total, total-issued
		out["winners_announced"], out["pending_pickup"], out["fulfilled"], out["expired"], out["voided"] = won, pending, fulfilled, expired, voided
		out["suspicious_ips"] = suspicious
	} else {
		if err := s.wheelStats(ctx, out, c, prizes); err != nil {
			return err
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
