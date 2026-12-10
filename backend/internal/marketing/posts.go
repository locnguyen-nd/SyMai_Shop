package marketing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const maxBodyMD = 200_000

var ageRanges = map[string]bool{"0_6M": true, "6_12M": true, "1_3Y": true, "3Y_PLUS": true, "ALL": true}

// PostOut là bài viết cho admin (có body_md, mọi trạng thái).
type PostOut struct {
	ID             int64      `json:"id"`
	Slug           string     `json:"slug"`
	Title          string     `json:"title"`
	Excerpt        *string    `json:"excerpt"`
	CoverKey       *string    `json:"cover_key"`
	CoverURL       *string    `json:"cover_url"`
	BodyMD         string     `json:"body_md"`
	CategoryID     *int64     `json:"category_id"`
	CategorySlug   *string    `json:"category_slug"`
	CategoryName   *string    `json:"category_name"`
	Tags           []string   `json:"tags"`
	AgeRanges      []string   `json:"age_ranges"`
	Status         string     `json:"status"`
	PublishedAt    *time.Time `json:"published_at"`
	ReadingMinutes *int       `json:"reading_minutes"`
	SEOTitle       *string    `json:"seo_title"`
	SEODescription *string    `json:"seo_description"`
	ProductIDs     []int64    `json:"product_ids"`
	ViewCount      int64      `json:"view_count"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type postIn struct {
	Slug           *string  `json:"slug"`
	Title          *string  `json:"title"`
	Excerpt        *string  `json:"excerpt"`
	CoverKey       *string  `json:"cover_key"`
	BodyMD         *string  `json:"body_md"`
	CategoryID     *int64   `json:"category_id"`
	Tags           []string `json:"tags"`
	AgeRanges      []string `json:"age_ranges"`
	Status         *string  `json:"status"` // DRAFT | PUBLISHED | ARCHIVED (SCHEDULED chỉ qua /publish)
	SEOTitle       *string  `json:"seo_title"`
	SEODescription *string  `json:"seo_description"`
	ProductIDs     []int64  `json:"product_ids"`
}

func (in *postIn) validate() error {
	if in.Title == nil || strings.TrimSpace(*in.Title) == "" || len([]rune(*in.Title)) > 200 {
		return bad("title", "required, max 200 characters")
	}
	t := strings.TrimSpace(*in.Title)
	in.Title = &t
	if in.BodyMD == nil || strings.TrimSpace(*in.BodyMD) == "" {
		return bad("body_md", "required")
	}
	if len(*in.BodyMD) > maxBodyMD {
		return bad("body_md", "too long")
	}
	in.Excerpt = trimPtr(in.Excerpt)
	if in.Excerpt != nil && len([]rune(*in.Excerpt)) > 500 {
		return bad("excerpt", "max 500 characters")
	}
	in.CoverKey = trimPtr(in.CoverKey)
	in.SEOTitle, in.SEODescription = trimPtr(in.SEOTitle), trimPtr(in.SEODescription)
	if in.SEOTitle != nil && len([]rune(*in.SEOTitle)) > 120 || in.SEODescription != nil && len([]rune(*in.SEODescription)) > 300 {
		return bad("seo_title", "seo_title max 120, seo_description max 300 characters")
	}
	if in.Slug != nil {
		sl := strings.TrimSpace(*in.Slug)
		switch {
		case sl == "":
			in.Slug = nil
		case sl != catalog.Slugify(sl) || len(sl) > 150:
			return bad("slug", "lowercase letters, digits and dashes only")
		default:
			in.Slug = &sl
		}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	if len(in.Tags) > 20 {
		return bad("tags", "max 20 tags")
	}
	for _, tg := range in.Tags {
		if strings.TrimSpace(tg) == "" || len([]rune(tg)) > 40 {
			return bad("tags", "each tag 1..40 characters")
		}
	}
	if in.AgeRanges == nil {
		in.AgeRanges = []string{}
	}
	for _, a := range in.AgeRanges {
		if !ageRanges[a] {
			return bad("age_ranges", "unknown age range "+a)
		}
	}
	if len(in.ProductIDs) > 20 {
		return bad("product_ids", "max 20 products")
	}
	if in.Status != nil && *in.Status != "DRAFT" && *in.Status != "PUBLISHED" && *in.Status != "ARCHIVED" {
		return bad("status", "must be DRAFT, PUBLISHED or ARCHIVED (use /publish to schedule)")
	}
	return nil
}

// readingMinutes ước lượng ~200 từ/phút, tối thiểu 1.
func readingMinutes(body string) int {
	m := (len(strings.Fields(body)) + 199) / 200
	return max(m, 1)
}

const postSelect = `SELECT p.id, p.slug, p.title, p.excerpt, p.cover_key, p.body_md, p.category_id, p.tags, p.age_ranges::text[], p.status::text,
	p.published_at, p.reading_minutes, p.seo_title, p.seo_description, p.view_count, p.created_at, p.updated_at,
	COALESCE((SELECT array_agg(pp.product_id ORDER BY pp.sort_order, pp.product_id) FROM post_products pp WHERE pp.post_id = p.id), '{}'),
	c.slug, c.name FROM posts p LEFT JOIN post_categories c ON c.id = p.category_id`

func (s *Service) scanPost(row pgx.Row) (PostOut, error) {
	var p PostOut
	var cat *int32
	var rm *int16
	err := row.Scan(&p.ID, &p.Slug, &p.Title, &p.Excerpt, &p.CoverKey, &p.BodyMD, &cat, &p.Tags, &p.AgeRanges, &p.Status,
		&p.PublishedAt, &rm, &p.SEOTitle, &p.SEODescription, &p.ViewCount, &p.CreatedAt, &p.UpdatedAt, &p.ProductIDs, &p.CategorySlug, &p.CategoryName)
	if cat != nil {
		v := int64(*cat)
		p.CategoryID = &v
	}
	if rm != nil {
		v := int(*rm)
		p.ReadingMinutes = &v
	}
	p.CoverURL = s.media(p.CoverKey)
	return p, err
}

func (s *Service) listPosts(w http.ResponseWriter, r *http.Request) error {
	limit, offset := listLimit(r)
	q := r.URL.Query()
	var catFilter *int32
	if v := q.Get("category_id"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n <= 0 {
			return bad("category_id", "must be a positive integer")
		}
		c := int32(n)
		catFilter = &c
	}
	rows, err := s.pool.Query(r.Context(), postSelect+` WHERE ($1 = '' OR p.status::text = $1) AND ($2 = '' OR p.title ILIKE '%' || $2 || '%') AND ($5::int IS NULL OR p.category_id = $5)
	   ORDER BY p.updated_at DESC, p.id DESC LIMIT $3 OFFSET $4`, strings.ToUpper(q.Get("status")), likeEscape(q.Get("q")), limit, offset, catFilter)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []PostOut{}
	for rows.Next() {
		p, err := s.scanPost(rows)
		if err != nil {
			return err
		}
		p.BodyMD = "" // danh sách không cần thân bài
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(s))
}

func (s *Service) getPostByID(ctx context.Context, q dbq, id int64) (PostOut, error) {
	p, err := s.scanPost(q.QueryRow(ctx, postSelect+` WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, httpx.NotFound("post not found")
	}
	return p, err
}

func (s *Service) getPost(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	p, err := s.getPostByID(r.Context(), s.pool, id)
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, p)
	return nil
}

func postSlug(ctx context.Context, tx pgx.Tx, in *postIn, self int64) (string, error) {
	taken := func(sl string) (bool, error) {
		var n int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM posts WHERE slug=$1 AND id <> $2`, sl, self).Scan(&n)
		return n > 0, err
	}
	if in.Slug != nil {
		t, err := taken(*in.Slug)
		if err != nil {
			return "", err
		}
		if t {
			return "", conflict("SLUG_EXISTS", "slug already used")
		}
		return *in.Slug, nil
	}
	base := catalog.Slugify(*in.Title)
	if base == "" {
		base = "bai-viet"
	}
	sl := base
	for i := 2; ; i++ {
		t, err := taken(sl)
		if err != nil {
			return "", err
		}
		if !t {
			return sl, nil
		}
		sl = fmt.Sprintf("%s-%d", base, i)
	}
}

func setPostProducts(ctx context.Context, tx pgx.Tx, id int64, ids []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM post_products WHERE post_id=$1`, id); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for i, pid := range ids {
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if _, err := tx.Exec(ctx, `INSERT INTO post_products (post_id, product_id, sort_order) VALUES ($1,$2,$3)`, id, pid, i); err != nil {
			if strings.Contains(err.Error(), "post_products_product_id_fkey") {
				return bad("product_ids", fmt.Sprintf("product %d not found", pid))
			}
			return err
		}
	}
	return nil
}

func categoryErr(err error) error {
	if err != nil && strings.Contains(err.Error(), "posts_category_id_fkey") {
		return bad("category_id", "category not found")
	}
	return err
}

func (s *Service) createPost(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in postIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	status := "DRAFT"
	if in.Status != nil {
		status = *in.Status
	}
	var out PostOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		slug, err := postSlug(r.Context(), tx, &in, 0)
		if err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO posts (slug, title, excerpt, cover_key, body_md, category_id, tags, age_ranges, status, published_at, reading_minutes, seo_title, seo_description, author_id)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8::text[]::age_range[],$9::post_status, CASE WHEN $9 = 'PUBLISHED' THEN now() END, $10,$11,$12,$13) RETURNING id`,
			slug, *in.Title, in.Excerpt, in.CoverKey, *in.BodyMD, in.CategoryID, in.Tags, in.AgeRanges, status, readingMinutes(*in.BodyMD), in.SEOTitle, in.SEODescription, p.UserID).Scan(&id); err != nil {
			return categoryErr(err)
		}
		if err := setPostProducts(r.Context(), tx, id, in.ProductIDs); err != nil {
			return err
		}
		if out, err = s.getPostByID(r.Context(), tx, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "post.create", "post", id, map[string]any{"slug": slug, "status": status})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) putPost(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in postIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var out PostOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var cur string
		if err := tx.QueryRow(r.Context(), `SELECT status::text FROM posts WHERE id=$1 FOR UPDATE`, id).Scan(&cur); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpx.NotFound("post not found")
			}
			return err
		}
		status := cur
		if in.Status != nil {
			status = *in.Status
		} else if cur == "SCHEDULED" {
			status = "SCHEDULED"
		}
		slug := ""
		if in.Slug != nil {
			var err error
			if slug, err = postSlug(r.Context(), tx, &in, id); err != nil {
				return err
			}
		}
		// published_at: giữ nếu đã có; lần đầu sang PUBLISHED thì đặt now()
		if _, err := tx.Exec(r.Context(),
			`UPDATE posts SET slug = COALESCE(NULLIF($2,''), slug), title=$3, excerpt=$4, cover_key=$5, body_md=$6, category_id=$7, tags=$8, age_ranges=$9::text[]::age_range[],
			        status=$10::post_status, published_at = CASE WHEN $10 = 'PUBLISHED' THEN COALESCE(CASE WHEN status = 'SCHEDULED' THEN NULL ELSE published_at END, now()) ELSE published_at END,
			        reading_minutes=$11, seo_title=$12, seo_description=$13, updated_at=now()
			  WHERE id=$1`,
			id, slug, *in.Title, in.Excerpt, in.CoverKey, *in.BodyMD, in.CategoryID, in.Tags, in.AgeRanges, status, readingMinutes(*in.BodyMD), in.SEOTitle, in.SEODescription); err != nil {
			return categoryErr(err)
		}
		if in.ProductIDs != nil {
			if err := setPostProducts(r.Context(), tx, id, in.ProductIDs); err != nil {
				return err
			}
		}
		var err error
		if out, err = s.getPostByID(r.Context(), tx, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "post.update", "post", id, map[string]any{"from": cur, "to": status})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// deletePost chuyển ARCHIVED (không xóa cứng; storefront trả 404/410 cho URL cũ).
func (s *Service) deletePost(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		ct, err := tx.Exec(r.Context(), `UPDATE posts SET status='ARCHIVED', updated_at=now() WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return httpx.NotFound("post not found")
		}
		return audit(r.Context(), tx, r, p.UserID, "post.archive", "post", id, map[string]any{})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// publishPost: không publish_at (hoặc <= now) → PUBLISHED ngay; tương lai → SCHEDULED (job RunPublishScheduled chuyển sang PUBLISHED).
func (s *Service) publishPost(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		PublishAt *time.Time `json:"publish_at"`
	}
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	now := s.Now().UTC()
	status, at := "PUBLISHED", now
	if in.PublishAt != nil && in.PublishAt.After(now) {
		status, at = "SCHEDULED", in.PublishAt.UTC()
	}
	var out PostOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		ct, err := tx.Exec(r.Context(), `UPDATE posts SET status=$2::post_status, published_at=$3, updated_at=now() WHERE id=$1`, id, status, at)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return httpx.NotFound("post not found")
		}
		if out, err = s.getPostByID(r.Context(), tx, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "post.publish", "post", id, map[string]any{"status": status, "at": at})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// RunPublishScheduled chuyển SCHEDULED đến hạn sang PUBLISHED; trả số bài. Idempotent.
func (s *Service) RunPublishScheduled(ctx context.Context) (int64, error) {
	var n int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE posts SET status='PUBLISHED', updated_at=now() WHERE status='SCHEDULED' AND published_at <= $1`, s.Now().UTC())
		if err != nil {
			return err
		}
		if n = ct.RowsAffected(); n > 0 {
			return outbox.EnqueueSiteRebuild(ctx, tx, "post.scheduled_publish")
		}
		return nil
	})
	return n, err
}

// RunScheduler gọi RunPublishScheduled định kỳ đến khi ctx hủy.
func (s *Service) RunScheduler(ctx context.Context, every time.Duration, onErr func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := s.RunPublishScheduled(ctx); err != nil && onErr != nil && ctx.Err() == nil {
			onErr(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ---------------------------------------------------------------- trang tĩnh

var pageSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,59}$`)

// PageOut là trang tĩnh.
type PageOut struct {
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	BodyMD         string    `json:"body_md"`
	SEODescription *string   `json:"seo_description"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (s *Service) listPages(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.pool.Query(r.Context(), `SELECT slug, title, body_md, seo_description, updated_at FROM pages ORDER BY slug`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []PageOut{}
	for rows.Next() {
		var p PageOut
		if err := rows.Scan(&p.Slug, &p.Title, &p.BodyMD, &p.SEODescription, &p.UpdatedAt); err != nil {
			return err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

// putPage upsert trang tĩnh theo slug.
func (s *Service) putPage(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	slug := chi.URLParam(r, "slug")
	if !pageSlugRe.MatchString(slug) {
		return httpx.NotFound("invalid page slug")
	}
	var in struct {
		Title          *string `json:"title"`
		BodyMD         *string `json:"body_md"`
		SEODescription *string `json:"seo_description"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Title == nil || strings.TrimSpace(*in.Title) == "" || len([]rune(*in.Title)) > 200 {
		return bad("title", "required, max 200 characters")
	}
	if in.BodyMD == nil || len(*in.BodyMD) > maxBodyMD {
		return bad("body_md", "required, max 200000 bytes")
	}
	title := strings.TrimSpace(*in.Title)
	seo := trimPtr(in.SEODescription)
	var out PageOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(),
			`INSERT INTO pages (slug, title, body_md, seo_description, updated_by) VALUES ($1,$2,$3,$4,$5)
			 ON CONFLICT (slug) DO UPDATE SET title=EXCLUDED.title, body_md=EXCLUDED.body_md, seo_description=EXCLUDED.seo_description, updated_by=EXCLUDED.updated_by, updated_at=now()
			 RETURNING slug, title, body_md, seo_description, updated_at`, slug, title, *in.BodyMD, seo, p.UserID).
			Scan(&out.Slug, &out.Title, &out.BodyMD, &out.SEODescription, &out.UpdatedAt); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "page.update", "page", 0, map[string]any{"slug": slug})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}
