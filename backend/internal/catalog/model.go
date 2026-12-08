package catalog

import (
	"regexp"
	"strings"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Ref là tham chiếu {id,name} (brand/category).
type Ref struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Unit theo openapi Unit.
type Unit struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Factor         int      `json:"factor"`
	IsBase         bool     `json:"is_base"`
	Price          int64    `json:"price"`
	WebPrice       *int64   `json:"web_price"`
	CompareAtPrice *int64   `json:"compare_at_price"`
	Barcodes       []string `json:"barcodes"`
}

// Image theo openapi Product.images.
type Image struct {
	URL string `json:"url"`
	W   int    `json:"w"`
}

// Stock là tồn tổng hợp (đơn vị gốc).
type Stock struct {
	OnHand   int `json:"on_hand"`
	Reserved int `json:"reserved"`
}

// Product theo openapi Product (không có giá nhập).
type Product struct {
	ID           int64    `json:"id"`
	SKU          string   `json:"sku"`
	Name         string   `json:"name"`
	Slug         string   `json:"slug"`
	Brand        *Ref     `json:"brand"`
	Category     *Ref     `json:"category"`
	AgeRanges    []string `json:"age_ranges"`
	SizeLabel    *string  `json:"size_label"`
	BaseUnitName string   `json:"base_unit_name"`
	Description  *string  `json:"description"`
	Units        []Unit   `json:"units"`
	Tags         []string `json:"tags"`
	Images       []Image  `json:"images"`
	MinStock     int      `json:"min_stock"`
	TrackExpiry  bool     `json:"track_expiry"`
	Stock        Stock    `json:"stock"`
	IsActive     bool     `json:"is_active"`
	IsWebVisible bool     `json:"is_web_visible"`
	// PromoExcluded: SP bị loại khỏi mọi khuyến mại/quà (ND100). IsGiftOnly: hàng quà, không bán lẻ.
	PromoExcluded bool `json:"promo_excluded"`
	IsGiftOnly    bool `json:"is_gift_only"`
}

// UnitInput theo openapi ProductInput.units[].
type UnitInput struct {
	ID             *int64   `json:"id"`
	Name           string   `json:"name"`
	Factor         int      `json:"factor"`
	IsBase         bool     `json:"is_base"`
	Price          int64    `json:"price"`
	WebPrice       *int64   `json:"web_price"`
	CompareAtPrice *int64   `json:"compare_at_price"`
	Barcodes       []string `json:"barcodes"`
}

// ProductInput theo openapi ProductInput (+ is_active/is_web_visible, xem Spec issue).
type ProductInput struct {
	SKU          string   `json:"sku"`
	Name         string   `json:"name"`
	BrandID      *int     `json:"brand_id"`
	CategoryID   *int     `json:"category_id"`
	AgeRanges    []string `json:"age_ranges"`
	SizeLabel    *string  `json:"size_label"`
	BaseUnitName string   `json:"base_unit_name"`
	Description  *string  `json:"description"`
	Tags         []string `json:"tags"`
	MinStock     int      `json:"min_stock"`
	TrackExpiry  *bool    `json:"track_expiry"`
	IsActive     *bool    `json:"is_active"`
	IsWebVisible *bool    `json:"is_web_visible"`
	// PromoExcluded / IsGiftOnly: bỏ trống = giữ nguyên.
	PromoExcluded *bool       `json:"promo_excluded"`
	IsGiftOnly    *bool       `json:"is_gift_only"`
	Units         []UnitInput `json:"units"`
}

// ProductFlagsPatch là body PATCH /products/{id} (một phần): chỉ các cờ khuyến mại.
type ProductFlagsPatch struct {
	PromoExcluded *bool `json:"promo_excluded"`
	IsGiftOnly    *bool `json:"is_gift_only"`
}

var (
	ageRanges = map[string]bool{"0_6M": true, "6_12M": true, "1_3Y": true, "3Y_PLUS": true, "ALL": true}
	tagSet    = map[string]bool{"FAR_EXPIRY": true, "GIFT": true, "CASE_SAVING": true}
)

// Normalize chuẩn hóa (trim, mặc định) rồi validate; trả 422 kèm lỗi theo trường.
func (in *ProductInput) Normalize() *httpx.Error {
	var errs []httpx.FieldError
	bad := func(f, m string) { errs = append(errs, httpx.FieldError{Field: f, Message: m}) }

	in.SKU = strings.TrimSpace(in.SKU)
	in.Name = strings.TrimSpace(in.Name)
	in.BaseUnitName = strings.TrimSpace(in.BaseUnitName)
	if in.SKU == "" {
		bad("sku", "required")
	}
	if in.Name == "" {
		bad("name", "required")
	}
	if in.BaseUnitName == "" {
		bad("base_unit_name", "required")
	}
	if in.MinStock < 0 {
		bad("min_stock", "must be >= 0")
	}
	if in.AgeRanges == nil {
		in.AgeRanges = []string{}
	}
	for _, a := range in.AgeRanges {
		if !ageRanges[a] {
			bad("age_ranges", "invalid value "+a)
		}
	}
	if in.Tags == nil {
		in.Tags = []string{}
	}
	for _, t := range in.Tags {
		if !tagSet[t] {
			bad("tags", "invalid value "+t)
		}
	}
	if in.SizeLabel != nil {
		s := strings.TrimSpace(*in.SizeLabel)
		in.SizeLabel = &s
		if s == "" {
			in.SizeLabel = nil
		}
	}

	if len(in.Units) == 0 {
		bad("units", "at least 1 unit required")
	}
	bases := 0
	names := map[string]bool{}
	codes := map[string]bool{}
	for i := range in.Units {
		u := &in.Units[i]
		f := func(n string) string { return "units[" + itoa(i) + "]." + n }
		u.Name = strings.TrimSpace(u.Name)
		if u.Name == "" {
			bad(f("name"), "required")
		} else if names[strings.ToLower(u.Name)] {
			bad(f("name"), "duplicate unit name")
		}
		names[strings.ToLower(u.Name)] = true
		if u.Factor < 1 {
			bad(f("factor"), "must be >= 1")
		}
		if u.IsBase {
			bases++
			if u.Factor != 1 {
				bad(f("factor"), "base unit must have factor = 1")
			}
		}
		if u.Price < 0 {
			bad(f("price"), "must be >= 0")
		}
		if u.WebPrice != nil && *u.WebPrice < 0 {
			bad(f("web_price"), "must be >= 0")
		}
		if u.CompareAtPrice != nil && *u.CompareAtPrice < 0 {
			bad(f("compare_at_price"), "must be >= 0")
		}
		clean := make([]string, 0, len(u.Barcodes))
		for _, c := range u.Barcodes {
			c = strings.TrimSpace(c)
			if c == "" {
				bad(f("barcodes"), "empty barcode")
				continue
			}
			if codes[c] {
				bad(f("barcodes"), "duplicate barcode "+c)
				continue
			}
			codes[c] = true
			clean = append(clean, c)
		}
		u.Barcodes = clean
	}
	if len(in.Units) > 0 && bases != 1 {
		bad("units", "exactly one unit must have is_base=true (got "+itoa(bases)+")")
	}
	if len(errs) > 0 {
		return httpx.Validation(errs...)
	}
	return nil
}

var detailKeyRe = regexp.MustCompile(`\(([^)]*)\)=\(([^)]*)\)`)

// duplicateValue lấy giá trị trùng từ PgError.Detail dạng "Key (code)=(123) already exists."
func duplicateValue(detail string) string {
	if m := detailKeyRe.FindStringSubmatch(detail); m != nil {
		return m[2]
	}
	return ""
}
