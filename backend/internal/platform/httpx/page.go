package httpx

import (
	"net/http"
	"net/url"
	"strconv"
)

// Page là tham số phân trang chuẩn của các list quản trị: limit (mặc định 50, tối đa 200) và
// cursor = id dòng cuối trang trước (next_cursor của trang trước).
type Page struct {
	Limit int
	After int64 // 0 = từ đầu
	// Paged = true khi client gửi limit hoặc cursor → trả {items, next_cursor}.
	// Client cũ không gửi gì vẫn nhận mảng như trước (tương thích ngược).
	Paged bool
}

// ParsePage đọc ?limit=&cursor=. def/max là mặc định và trần của limit.
func ParsePage(q url.Values, def, max int) (Page, error) {
	p := Page{Limit: def}
	var errs []FieldError
	if v := q.Get("limit"); v != "" {
		p.Paged = true
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > max {
			errs = append(errs, FieldError{Field: "limit", Message: "must be 1.." + strconv.Itoa(max)})
		} else {
			p.Limit = n
		}
	}
	if v := q.Get("cursor"); v != "" {
		p.Paged = true
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			errs = append(errs, FieldError{Field: "cursor", Message: "invalid cursor"})
		} else {
			p.After = n
		}
	}
	if len(errs) > 0 {
		return p, Validation(errs...)
	}
	return p, nil
}

// Trim xử lý dòng thừa (truy vấn lấy Limit+1): n là số dòng đã đọc, lastID(i) trả id dòng thứ i.
// Trả số dòng cần giữ và cursor trang kế (nil nếu hết).
func (p Page) Trim(n int, lastID func(i int) int64) (keep int, next *string) {
	if n > p.Limit {
		s := strconv.FormatInt(lastID(p.Limit-1), 10)
		return p.Limit, &s
	}
	return n, nil
}

// WritePage ghi {items, next_cursor}.
func WritePage(w http.ResponseWriter, items any, next *string) {
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next})
}

// Window dùng cho list tính sẵn trong bộ nhớ (báo cáo, bảng lệch) khi không có id ổn định để làm cursor:
// cursor = số dòng đã bỏ qua (offset). Trả [lo,hi) cần cắt và cursor trang kế (nil nếu hết).
// Không gửi limit/cursor (Paged=false) → toàn bộ [0,n).
func (p Page) Window(n int) (lo, hi int, next *string) {
	if !p.Paged {
		return 0, n, nil
	}
	lo = int(min(p.After, int64(n)))
	hi = min(n, lo+p.Limit)
	if hi < n {
		s := strconv.Itoa(hi)
		next = &s
	}
	return lo, hi, next
}
