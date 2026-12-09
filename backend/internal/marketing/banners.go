package marketing

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

var placements = map[string]bool{"HOME_HERO": true, "HOME_STRIP": true, "PROMO_PAGE": true, "CATEGORY": true}

// BannerOut là banner cho admin (có image_key + image_url).
type BannerOut struct {
	ID        int64      `json:"id"`
	Title     string     `json:"title"`
	Subtitle  *string    `json:"subtitle"`
	ImageKey  string     `json:"image_key"`
	ImageURL  *string    `json:"image_url"`
	LinkURL   *string    `json:"link_url"`
	Placement string     `json:"placement"`
	SortOrder int        `json:"sort_order"`
	StartsAt  *time.Time `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
}

type bannerIn struct {
	Title     *string    `json:"title"`
	Subtitle  *string    `json:"subtitle"`
	ImageKey  *string    `json:"image_key"`
	LinkURL   *string    `json:"link_url"`
	Placement *string    `json:"placement"`
	SortOrder *int       `json:"sort_order"`
	StartsAt  *time.Time `json:"starts_at"`
	EndsAt    *time.Time `json:"ends_at"`
	IsActive  *bool      `json:"is_active"`
}

const bannerCols = `id, title, subtitle, image_key, link_url, placement::text, sort_order, starts_at, ends_at, is_active, created_at`

func (s *Service) scanBanner(row pgx.Row) (BannerOut, error) {
	var b BannerOut
	err := row.Scan(&b.ID, &b.Title, &b.Subtitle, &b.ImageKey, &b.LinkURL, &b.Placement, &b.SortOrder, &b.StartsAt, &b.EndsAt, &b.IsActive, &b.CreatedAt)
	b.ImageURL = s.media(&b.ImageKey)
	return b, err
}

func (in *bannerIn) validate() error {
	if in.Title == nil || strings.TrimSpace(*in.Title) == "" || len([]rune(*in.Title)) > 120 {
		return bad("title", "required, max 120 characters")
	}
	t := strings.TrimSpace(*in.Title)
	in.Title = &t
	if in.ImageKey == nil || strings.TrimSpace(*in.ImageKey) == "" || len(*in.ImageKey) > 300 || strings.Contains(*in.ImageKey, "..") {
		return bad("image_key", "required")
	}
	if in.Placement == nil || !placements[*in.Placement] {
		return bad("placement", "must be HOME_HERO, HOME_STRIP, PROMO_PAGE or CATEGORY")
	}
	in.Subtitle = trimPtr(in.Subtitle)
	if in.Subtitle != nil && len([]rune(*in.Subtitle)) > 200 {
		return bad("subtitle", "max 200 characters")
	}
	in.LinkURL = trimPtr(in.LinkURL)
	if in.LinkURL != nil && !safeLink(*in.LinkURL) {
		return bad("link_url", "must be an internal path (/...) or https URL")
	}
	if in.StartsAt != nil && in.EndsAt != nil && !in.EndsAt.After(*in.StartsAt) {
		return bad("ends_at", "must be after starts_at")
	}
	return nil
}

func (s *Service) listBanners(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.pool.Query(r.Context(), `SELECT `+bannerCols+` FROM banners WHERE ($1 = '' OR placement::text = $1) ORDER BY placement, sort_order, id`, r.URL.Query().Get("placement"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []BannerOut{}
	for rows.Next() {
		b, err := s.scanBanner(rows)
		if err != nil {
			return err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Service) getBanner(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	b, err := s.scanBanner(s.pool.QueryRow(r.Context(), `SELECT `+bannerCols+` FROM banners WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("banner not found")
	}
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, b)
	return nil
}

func (s *Service) createBanner(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in bannerIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	active, sort := true, 0
	if in.IsActive != nil {
		active = *in.IsActive
	}
	if in.SortOrder != nil {
		sort = *in.SortOrder
	}
	var out BannerOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		out, err = s.scanBanner(tx.QueryRow(r.Context(),
			`INSERT INTO banners (title, subtitle, image_key, link_url, placement, sort_order, starts_at, ends_at, is_active)
			 VALUES ($1,$2,$3,$4,$5::banner_placement,$6,$7,$8,$9) RETURNING `+bannerCols,
			*in.Title, in.Subtitle, strings.TrimSpace(*in.ImageKey), in.LinkURL, *in.Placement, sort, in.StartsAt, in.EndsAt, active))
		if err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "banner.create", "banner", out.ID, out)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) putBanner(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in bannerIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var out BannerOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		out, err = s.scanBanner(tx.QueryRow(r.Context(),
			`UPDATE banners SET title=$2, subtitle=$3, image_key=$4, link_url=$5, placement=$6::banner_placement,
			        sort_order=COALESCE($7, sort_order), starts_at=$8, ends_at=$9, is_active=COALESCE($10, is_active)
			  WHERE id=$1 RETURNING `+bannerCols,
			id, *in.Title, in.Subtitle, strings.TrimSpace(*in.ImageKey), in.LinkURL, *in.Placement, in.SortOrder, in.StartsAt, in.EndsAt, in.IsActive))
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("banner not found")
		}
		if err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "banner.update", "banner", id, out)
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) deleteBanner(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		ct, err := tx.Exec(r.Context(), `UPDATE banners SET is_active = false WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return httpx.NotFound("banner not found")
		}
		return audit(r.Context(), tx, r, p.UserID, "banner.delete", "banner", id, map[string]any{"soft": true})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
