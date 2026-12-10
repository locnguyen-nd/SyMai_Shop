package campaign

import (
	"errors"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestFormatNumber(t *testing.T) {
	cases := []struct {
		n, max int
		want   string
	}{{237, 9999, "0237"}, {1, 9999, "0001"}, {9999, 9999, "9999"}, {5, 99, "05"}, {7, 7, "7"}, {12, 100000, "000012"}}
	for _, c := range cases {
		if got := FormatNumber(c.n, c.max); got != c.want {
			t.Errorf("FormatNumber(%d,%d)=%q want %q", c.n, c.max, got, c.want)
		}
	}
}

func TestMaskPhone(t *testing.T) {
	if got := MaskPhone("84901234123"); got != "09****123" {
		t.Fatalf("got %q", got)
	}
	if got := MaskPhone("0901234567"); got != "09****567" {
		t.Fatalf("got %q", got)
	}
	if got := MaskPhone("123"); got != "***" {
		t.Fatalf("short phone: %q", got)
	}
	if strings.Contains(MaskPhone("84901234567"), "1234") {
		t.Fatal("middle digits leaked")
	}
}

func TestMaskName(t *testing.T) {
	cases := map[string]string{
		"Nguyễn Văn An": "N*** V** A*",
		"  Lê   Thị  ":  "L* T**",
		"A":             "A",
		"Trần Quốc Bảo": "T*** Q*** B**",
	}
	for in, want := range cases {
		if got := MaskName(in); got != want {
			t.Errorf("MaskName(%q)=%q want %q", in, got, want)
		}
	}
}

func TestPickDistinct(t *testing.T) {
	ids := []int64{10, 20, 30, 40, 50}
	// rnd luôn trả 0: lấy lần lượt phần tử đầu
	got, err := PickDistinct(ids, 3, func(n int64) (int64, error) { return 0, nil })
	if err != nil || len(got) != 3 || got[0] != 10 || got[1] != 20 || got[2] != 30 {
		t.Fatalf("got %v err %v", got, err)
	}
	// rnd luôn trả n-1: lấy từ cuối
	got, _ = PickDistinct(ids, 2, func(n int64) (int64, error) { return n - 1, nil })
	if got[0] != 50 {
		t.Fatalf("got %v", got)
	}
	// không đổi slice gốc, các phần tử khác nhau
	for i := 0; i < 50; i++ {
		got, _ := PickDistinct(ids, 5, cryptoRand)
		cp := append([]int64(nil), got...)
		sort.Slice(cp, func(a, b int) bool { return cp[a] < cp[b] })
		for j := range cp {
			if cp[j] != ids[j] {
				t.Fatalf("not a permutation: %v", got)
			}
		}
	}
	if ids[0] != 10 || ids[4] != 50 {
		t.Fatal("input mutated")
	}
	if _, err := PickDistinct(ids, 6, cryptoRand); err == nil {
		t.Fatal("k > len must fail")
	}
	boom := errors.New("boom")
	if _, err := PickDistinct(ids, 1, func(int64) (int64, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Fatalf("err %v", err)
	}
}

func TestCryptoRandRange(t *testing.T) {
	seen := map[int64]bool{}
	for i := 0; i < 500; i++ {
		v, err := cryptoRand(5)
		if err != nil || v < 0 || v >= 5 {
			t.Fatalf("v=%d err=%v", v, err)
		}
		seen[v] = true
	}
	if len(seen) != 5 {
		t.Fatalf("expected all 5 values, got %v", seen)
	}
	if _, err := cryptoRand(0); err == nil {
		t.Fatal("n=0 must fail")
	}
}

func TestValidateFullName(t *testing.T) {
	if n, fe := ValidateFullName("  Nguyễn   Văn A "); fe != nil || n != "Nguyễn Văn A" {
		t.Fatalf("%q %v", n, fe)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("a", 101), "a\x00b"} {
		if _, fe := ValidateFullName(bad); fe == nil {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func baseNumberCampaign() *Campaign {
	min, max := 1, 9999
	now := time.Now()
	return &Campaign{Kind: KindNumber, Name: "Quay số", RulesText: "Thể lệ", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		PickupDays: 30, OrderWindowHours: 24, Channels: []string{"WEB", "POS"}, MaxSpinsPerPhone: 1, NumberMin: &min, NumberMax: &max}
}

func hasField(errs []string, f string) bool {
	for _, e := range errs {
		if e == f {
			return true
		}
	}
	return false
}

func fieldNames(c *Campaign, prizes []Prize, now time.Time) []string {
	var out []string
	for _, e := range ActivationErrors(c, prizes, now) {
		out = append(out, e.Field)
	}
	return out
}

func TestActivationErrors_Number(t *testing.T) {
	now := time.Now()
	c := baseNumberCampaign()
	prizes := []Prize{{Kind: "PHYSICAL", Name: "Giải nhất", Winners: 1}}
	if f := fieldNames(c, prizes, now); len(f) != 0 {
		t.Fatalf("valid campaign rejected: %v", f)
	}
	if f := fieldNames(c, nil, now); !hasField(f, "prizes") {
		t.Fatalf("no prize must fail: %v", f)
	}
	c2 := baseNumberCampaign()
	c2.RulesText = "  "
	if f := fieldNames(c2, prizes, now); !hasField(f, "rules_text") {
		t.Fatalf("empty rules must fail: %v", f)
	}
	c3 := baseNumberCampaign()
	min, max := 10, 10
	c3.NumberMin, c3.NumberMax = &min, &max
	if f := fieldNames(c3, prizes, now); !hasField(f, "number_max") {
		t.Fatalf("min>=max must fail: %v", f)
	}
	c4 := baseNumberCampaign()
	c4.NumberMin, c4.NumberMax = nil, nil
	if f := fieldNames(c4, prizes, now); !hasField(f, "number_min") {
		t.Fatalf("missing range must fail: %v", f)
	}
	c5 := baseNumberCampaign()
	c5.EndsAt = now.Add(-time.Minute)
	if f := fieldNames(c5, prizes, now); !hasField(f, "ends_at") {
		t.Fatalf("past end must fail: %v", f)
	}
	c6 := baseNumberCampaign()
	min6, max6 := 1, 3
	c6.NumberMin, c6.NumberMax = &min6, &max6
	if f := fieldNames(c6, []Prize{{Kind: "PHYSICAL", Winners: 5}}, now); !hasField(f, "prizes") {
		t.Fatalf("winners > range must fail: %v", f)
	}
	c7 := baseNumberCampaign()
	c7.StartsAt, c7.EndsAt = now.Add(time.Hour), now
	if f := fieldNames(c7, prizes, now); !hasField(f, "ends_at") {
		t.Fatalf("starts>=ends must fail: %v", f)
	}
}

func TestActivationErrors_Wheel(t *testing.T) {
	now := time.Now()
	c := baseNumberCampaign()
	c.Kind, c.NumberMin, c.NumberMax, c.TotalBudget = KindWheel, nil, nil, 1_000_000
	ok := []Prize{{Kind: "NONE", Weight: 70}, {Kind: "VOUCHER", Weight: 30}}
	if f := fieldNames(c, ok, now); len(f) != 0 {
		t.Fatalf("valid wheel rejected: %v", f)
	}
	if f := fieldNames(c, []Prize{{Kind: "NONE", Weight: 60}, {Kind: "VOUCHER", Weight: 30}}, now); !hasField(f, "prizes") {
		t.Fatalf("sum != 100 must fail: %v", f)
	}
	if f := fieldNames(c, []Prize{{Kind: "VOUCHER", Weight: 100}}, now); !hasField(f, "prizes") {
		t.Fatalf("missing NONE must fail: %v", f)
	}
	c.TotalBudget = 0
	if f := fieldNames(c, ok, now); !hasField(f, "total_budget") {
		t.Fatalf("zero budget must fail: %v", f)
	}
}

func TestValidatePrizes(t *testing.T) {
	one, two := 1, 2
	rank1, rank2 := 1, 2
	good := []PrizeInput{{Kind: "PHYSICAL", Name: "Nhất", Rank: &rank1, Winners: &one}, {Kind: "POINTS", Name: "Nhì", Rank: &rank2, Winners: &two, Points: &two}}
	if errs := ValidatePrizes(KindNumber, good); len(errs) != 0 {
		t.Fatalf("good prizes rejected: %v", errs)
	}
	dup := []PrizeInput{{Kind: "PHYSICAL", Name: "A", Rank: &rank1, Winners: &one}, {Kind: "PHYSICAL", Name: "B", Rank: &rank1, Winners: &one}}
	if errs := ValidatePrizes(KindNumber, dup); len(errs) == 0 {
		t.Fatal("duplicate rank must fail")
	}
	if errs := ValidatePrizes(KindNumber, []PrizeInput{{Kind: "PHYSICAL", Name: "", Rank: &rank1, Winners: &one}}); len(errs) == 0 {
		t.Fatal("empty name must fail")
	}
	if errs := ValidatePrizes(KindNumber, []PrizeInput{{Kind: "NONE", Name: "x", Rank: &rank1, Winners: &one}}); len(errs) == 0 {
		t.Fatal("NONE in NUMBER must fail")
	}
	if errs := ValidatePrizes(KindNumber, []PrizeInput{{Kind: "PHYSICAL", Name: "x", Winners: &one}}); len(errs) == 0 {
		t.Fatal("missing rank must fail")
	}
	if errs := ValidatePrizes(KindNumber, []PrizeInput{{Kind: "VOUCHER", Name: "x", Rank: &rank1, Winners: &one}}); len(errs) == 0 {
		t.Fatal("voucher without kind/value must fail")
	}
	if errs := ValidatePrizes(KindWheel, []PrizeInput{{Kind: "NONE", Name: "Không trúng", Weight: 101}}); len(errs) == 0 {
		t.Fatal("weight > 100 must fail")
	}
}

func TestValidateCampaign(t *testing.T) {
	c := baseNumberCampaign()
	if errs := ValidateCampaign(c); len(errs) != 0 {
		t.Fatalf("valid: %v", errs)
	}
	c.Slug = "Sai Slug"
	c.PickupDays = 0
	c.Kind = "X"
	max := 5_000_000
	c.NumberMax = &max
	if errs := ValidateCampaign(c); len(errs) < 4 {
		t.Fatalf("expected >=4 errors, got %v", errs)
	}
}

func TestOnlyDescriptive(t *testing.T) {
	name := "x"
	in := &CampaignInput{Name: &name}
	if !in.onlyDescriptive() {
		t.Fatal("name only is descriptive")
	}
	n := 5
	in.NumberMax = &n
	if in.onlyDescriptive() {
		t.Fatal("number_max is not descriptive")
	}
}

func TestCSVSafeAndSearchClause(t *testing.T) {
	if csvSafe("=cmd") != "'=cmd" || csvSafe("Nguyễn") != "Nguyễn" || csvSafe("") != "" {
		t.Fatal("csvSafe")
	}
	if sql, args := searchClause("", []any{1}); sql != "" || len(args) != 1 {
		t.Fatal("empty search")
	}
	if sql, args := searchClause("0901234567", []any{1}); !strings.Contains(sql, "n.phone =") || args[1] != "84901234567" {
		t.Fatalf("phone search %q %v", sql, args)
	}
	if sql, args := searchClause("237", []any{1}); !strings.Contains(sql, "n.number =") || args[1] != 237 {
		t.Fatalf("number search %q %v", sql, args)
	}
	if sql, args := searchClause("an_%", []any{1}); !strings.Contains(sql, "ILIKE") || args[1] != `%an\_\%%` {
		t.Fatalf("name search %q %v", sql, args)
	}
}

func TestHashIP(t *testing.T) {
	if hashIP("", 1) != "" {
		t.Fatal("empty ip -> empty hash")
	}
	a, b, c := hashIP("1.2.3.4", 1), hashIP("1.2.3.4", 2), hashIP("1.2.3.5", 1)
	if a == b || a == c || len(a) != 16 {
		t.Fatalf("%s %s %s", a, b, c)
	}
}
