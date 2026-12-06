// Package catalog: sản phẩm, đơn vị, mã vạch, thương hiệu, danh mục, presign ảnh R2.
package catalog

import (
	"strconv"
	"strings"
)

// Bảng bỏ dấu tiếng Việt (chữ thường); chữ hoa được lower trước.
var viMap = func() map[rune]rune {
	groups := map[rune]string{
		'a': "àáạảãâầấậẩẫăằắặẳẵ",
		'e': "èéẹẻẽêềếệểễ",
		'i': "ìíịỉĩ",
		'o': "òóọỏõôồốộổỗơờớợởỡ",
		'u': "ùúụủũưừứựửữ",
		'y': "ỳýỵỷỹ",
		'd': "đ",
	}
	m := make(map[rune]rune)
	for base, s := range groups {
		for _, r := range s {
			m[r] = base
		}
	}
	return m
}()

// Slugify sinh slug ASCII không dấu từ tên; rỗng nếu không còn ký tự hợp lệ.
func Slugify(s string) string {
	var b strings.Builder
	dash := true // tránh '-' đầu và lặp
	for _, r := range strings.ToLower(s) {
		if m, ok := viMap[r]; ok {
			r = m
		}
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			dash = false
		default:
			if !dash {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// uniqueSlug chọn slug chưa có trong taken: base, base-2, base-3...
func uniqueSlug(base string, taken map[string]bool) string {
	if base == "" {
		base = "item"
	}
	if !taken[base] {
		return base
	}
	for i := 2; ; i++ {
		c := base + "-" + strconv.Itoa(i)
		if !taken[c] {
			return c
		}
	}
}
