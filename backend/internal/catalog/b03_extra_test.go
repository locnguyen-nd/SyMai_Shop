package catalog_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// B-03 review (major #1): q 5000 ký tự -> 200 (không 500) và dưới 1 giây, kể cả khi lặp nhiều lần.
func TestB03LongQueryFast(t *testing.T) {
	e := newEnv(t)
	seedProduct(t, e, "LQ2", "Sữa Long Fast", true, 1000, 5, 0)
	for _, q := range []string{strings.Repeat("a", 5000), strings.Repeat("sua ", 1250), strings.Repeat(`.*+?(`, 800)} {
		for i := 0; i < 5; i++ {
			st := time.Now()
			code, out := getLookup(t, e, auth.RoleStaff, "q="+url.QueryEscape(q))
			if d := time.Since(st); d > time.Second {
				t.Fatalf("len=%d took %s", len(q), d)
			}
			if code != 200 {
				t.Fatalf("len=%d: %d %v", len(q), code, out)
			}
		}
	}
}
