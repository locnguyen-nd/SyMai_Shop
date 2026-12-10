package store

import (
	"errors"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

func TestNormalizeVoucherCode(t *testing.T) {
	if c, err := normalizeVoucherCode(" moi50 "); err != nil || c != "MOI50" {
		t.Fatalf("got %q %v", c, err)
	}
	for _, multi := range []string{"A1B,C2D", "AAA BBB", "AAA;BBB", "AAA\nBBB"} {
		_, err := normalizeVoucherCode(multi)
		var he *httpx.Error
		if !errors.As(err, &he) || he.Status != 422 || len(he.Errors) == 0 || he.Errors[0].Field != "voucher_code" {
			t.Fatalf("%q: want 422 field voucher_code, got %v", multi, err)
		}
	}
	for _, bad := range []string{"ab", "A$B-C", ""} {
		var he *httpx.Error
		if _, err := normalizeVoucherCode(bad); !errors.As(err, &he) || he.Code != CodeVoucherInvalid {
			t.Fatalf("%q: want VOUCHER_INVALID, got %v", bad, err)
		}
	}
}

func TestFmtVND(t *testing.T) {
	for in, want := range map[int64]string{0: "0đ", 999: "999đ", 1000: "1.000đ", 200000: "200.000đ", 1234567: "1.234.567đ"} {
		if got := fmtVND(in); got != want {
			t.Errorf("%d: got %q want %q", in, got, want)
		}
	}
}

func TestDayStartVN(t *testing.T) {
	// 2026-12-10 18:30 UTC = 01:30 ngày 11 giờ VN -> ngày VN bắt đầu 11/12 00:00 +07 = 10/12 17:00 UTC
	got := dayStartVN(time.Date(2026, 12, 10, 18, 30, 0, 0, time.UTC)).UTC()
	if want := time.Date(2026, 12, 10, 17, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	got = dayStartVN(time.Date(2026, 12, 10, 16, 59, 0, 0, time.UTC)).UTC()
	if want := time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
