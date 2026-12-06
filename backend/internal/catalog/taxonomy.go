package catalog

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Brand theo bảng brands.
type Brand struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	LogoURL   *string `json:"logo_url"`
	SortOrder int     `json:"sort_order"`
}

// Category theo bảng categories.
type Category struct {
	ID        int    `json:"id"`
	ParentID  *int   `json:"parent_id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	SortOrder int    `json:"sort_order"`
}

// BrandInput / CategoryInput: body POST (endpoint chưa có trong openapi v0.3, xem Spec issue).
type BrandInput struct {
	Name      string  `json:"name"`
	LogoURL   *string `json:"logo_url"`
	SortOrder int     `json:"sort_order"`
}

type CategoryInput struct {
	Name      string `json:"name"`
	ParentID  *int   `json:"parent_id"`
	SortOrder int    `json:"sort_order"`
}

func (s *Store) ListBrands(ctx context.Context) ([]Brand, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, name, slug, logo_url, sort_order FROM brands ORDER BY sort_order, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Brand{}
	for rows.Next() {
		var b Brand
		if err := rows.Scan(&b.ID, &b.Name, &b.Slug, &b.LogoURL, &b.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) CreateBrand(ctx context.Context, in BrandInput) (Brand, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Brand{}, httpx.Validation(httpx.FieldError{Field: "name", Message: "required"})
	}
	var b Brand
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		base := Slugify(in.Name)
		taken, err := takenSlugs(ctx, tx, "brands", base)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO brands (name, slug, logo_url, sort_order) VALUES ($1,$2,$3,$4)
			 RETURNING id, name, slug, logo_url, sort_order`,
			in.Name, uniqueSlug(base, taken), in.LogoURL, in.SortOrder).
			Scan(&b.ID, &b.Name, &b.Slug, &b.LogoURL, &b.SortOrder)
	})
	return b, err
}

func (s *Store) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.pool.Query(ctx, "SELECT id, parent_id, name, slug, sort_order FROM categories ORDER BY sort_order, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Name, &c.Slug, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CreateCategory(ctx context.Context, in CategoryInput) (Category, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Category{}, httpx.Validation(httpx.FieldError{Field: "name", Message: "required"})
	}
	var c Category
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		base := Slugify(in.Name)
		taken, err := takenSlugs(ctx, tx, "categories", base)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx,
			`INSERT INTO categories (parent_id, name, slug, sort_order) VALUES ($1,$2,$3,$4)
			 RETURNING id, parent_id, name, slug, sort_order`,
			in.ParentID, in.Name, uniqueSlug(base, taken), in.SortOrder).
			Scan(&c.ID, &c.ParentID, &c.Name, &c.Slug, &c.SortOrder)
	})
	return c, err
}
