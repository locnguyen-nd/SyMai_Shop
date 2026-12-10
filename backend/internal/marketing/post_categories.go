package marketing

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// PostCategoryOut là danh mục bài viết.
type PostCategoryOut struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	SortOrder int    `json:"sort_order"`
	PostCount int64  `json:"post_count"`
}

type postCategoryIn struct {
	Name      *string `json:"name"`
	Slug      *string `json:"slug"`
	SortOrder *int    `json:"sort_order"`
}

func (in *postCategoryIn) validate() (name, slug string, sort int, err error) {
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" || len([]rune(*in.Name)) > 80 {
		return "", "", 0, bad("name", "required, max 80 characters")
	}
	name = strings.TrimSpace(*in.Name)
	slug = catalog.Slugify(name)
	if in.Slug != nil && strings.TrimSpace(*in.Slug) != "" {
		slug = strings.TrimSpace(*in.Slug)
		if slug != catalog.Slugify(slug) {
			return "", "", 0, bad("slug", "lowercase letters, digits and dashes only")
		}
	}
	if slug == "" || len(slug) > 80 {
		return "", "", 0, bad("slug", "invalid slug")
	}
	if in.SortOrder != nil {
		sort = *in.SortOrder
	}
	return name, slug, sort, nil
}

const postCatSelect = `SELECT c.id, c.name, c.slug, c.sort_order, (SELECT count(*) FROM posts p WHERE p.category_id = c.id) FROM post_categories c`

func scanPostCat(row pgx.Row) (PostCategoryOut, error) {
	var c PostCategoryOut
	var id int32
	var so int32
	err := row.Scan(&id, &c.Name, &c.Slug, &so, &c.PostCount)
	c.ID, c.SortOrder = int64(id), int(so)
	return c, err
}

func slugTaken(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return conflict("SLUG_EXISTS", "slug already used")
	}
	return err
}

func (s *Service) listPostCategories(w http.ResponseWriter, r *http.Request) error {
	rows, err := s.pool.Query(r.Context(), postCatSelect+` ORDER BY c.sort_order, c.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []PostCategoryOut{}
	for rows.Next() {
		c, err := scanPostCat(rows)
		if err != nil {
			return err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}

func (s *Service) createPostCategory(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	var in postCategoryIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	name, slug, sort, err := in.validate()
	if err != nil {
		return err
	}
	var out PostCategoryOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var id int32
		if err := tx.QueryRow(r.Context(), `INSERT INTO post_categories (name, slug, sort_order) VALUES ($1,$2,$3) RETURNING id`, name, slug, sort).Scan(&id); err != nil {
			return slugTaken(err)
		}
		var err error
		if out, err = scanPostCat(tx.QueryRow(r.Context(), postCatSelect+` WHERE c.id=$1`, id)); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "post_category.create", "post_category", out.ID, map[string]any{"slug": slug})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Service) putPostCategory(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in postCategoryIn
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	name, slug, sort, err := in.validate()
	if err != nil {
		return err
	}
	var out PostCategoryOut
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		ct, err := tx.Exec(r.Context(), `UPDATE post_categories SET name=$2, slug=$3, sort_order=$4 WHERE id=$1`, id, name, slug, sort)
		if err != nil {
			return slugTaken(err)
		}
		if ct.RowsAffected() == 0 {
			return httpx.NotFound("category not found")
		}
		if out, err = scanPostCat(tx.QueryRow(r.Context(), postCatSelect+` WHERE c.id=$1`, id)); err != nil {
			return err
		}
		return audit(r.Context(), tx, r, p.UserID, "post_category.update", "post_category", id, map[string]any{"slug": slug})
	})
	if err != nil {
		return err
	}
	httpx.WriteJSON(w, http.StatusOK, out)
	return nil
}

// deletePostCategory xóa cứng; còn bài viết dùng → 409 CATEGORY_IN_USE.
func (s *Service) deletePostCategory(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r)
	if err != nil {
		return err
	}
	id, err := pathID(r)
	if err != nil {
		return err
	}
	err = s.withTx(r.Context(), func(tx pgx.Tx) error {
		var n int64
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM posts WHERE category_id=$1`, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return conflict("CATEGORY_IN_USE", "category still has posts")
		}
		ct, err := tx.Exec(r.Context(), `DELETE FROM post_categories WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return httpx.NotFound("category not found")
		}
		return audit(r.Context(), tx, r, p.UserID, "post_category.delete", "post_category", id, map[string]any{})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
