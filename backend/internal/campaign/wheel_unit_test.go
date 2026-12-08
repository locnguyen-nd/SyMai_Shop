package campaign

import (
	"strings"
	"testing"
	"time"
)

func ip(n int) *int { return &n }

func fixedRnd(v int64) func(int64) (int64, error) {
	return func(n int64) (int64, error) {
		if v >= n {
			return n - 1, nil
		}
		return v, nil
	}
}

func wheelPrizes() []Prize {
	return []Prize{
		{ID: 1, Kind: "NONE", Name: "Không trúng", Weight: 60},
		{ID: 2, Kind: "VOUCHER", Name: "Voucher 20k", Weight: 30, ValueVND: 20000},
		{ID: 3, Kind: "PHYSICAL", Name: "Gấu bông", Weight: 10, ValueVND: 100000, Stock: ip(2)},
	}
}

func TestTierSpins(t *testing.T) {
	tiers := []EarnTier{{MinOrder: 200000, Spins: 1}, {MinOrder: 500000, Spins: 2}}
	cases := map[int64]int{0: 0, 199999: 0, 200000: 1, 499999: 1, 500000: 2, 9000000: 2}
	for amount, want := range cases {
		if got := TierSpins(tiers, amount); got != want {
			t.Errorf("TierSpins(%d)=%d want %d", amount, got, want)
		}
	}
	// bậc không sắp xếp vẫn lấy bậc cao nhất đạt được
	if got := TierSpins([]EarnTier{{500000, 2}, {0, 1}}, 600000); got != 2 {
		t.Errorf("unsorted tiers: %d", got)
	}
	if _, err := ParseTiers([]byte(`[{"min_order":0,"spins":1}]`)); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseTiers([]byte(`nope`)); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestSpinsAvailable(t *testing.T) {
	cases := []struct {
		rem, maxT, usedT int
		maxD             *int
		usedD, want      int
	}{
		{3, 5, 0, nil, 0, 3},
		{3, 2, 0, nil, 0, 2},   // trần tổng/SĐT
		{3, 5, 5, nil, 0, 0},   // đã hết
		{3, 5, 1, ip(1), 1, 0}, // trần ngày
		{3, 5, 1, ip(2), 1, 1},
		{0, 5, 0, nil, 0, 0},
		{3, 1, 4, nil, 0, 0}, // không âm
	}
	for i, c := range cases {
		if got := SpinsAvailable(c.rem, c.maxT, c.usedT, c.maxD, c.usedD); got != c.want {
			t.Errorf("case %d: got %d want %d", i, got, c.want)
		}
	}
}

func TestPickPrize_Weighted(t *testing.T) {
	ps := wheelPrizes()
	b := BudgetState{Total: 1_000_000}
	// r thuộc [0,60) -> NONE, [60,90) -> VOUCHER, [90,100) -> PHYSICAL
	for r, want := range map[int64]int{0: 0, 59: 0, 60: 1, 89: 1, 90: 2, 99: 2} {
		idx, fell, err := PickPrize(ps, b, fixedRnd(r))
		if err != nil || idx != want || fell {
			t.Errorf("r=%d idx=%d fell=%v err=%v want %d", r, idx, fell, err, want)
		}
	}
}

func TestPickPrize_Distribution(t *testing.T) {
	ps := wheelPrizes()
	ps[2].Stock = nil
	var i int64
	rnd := func(n int64) (int64, error) { v := i % n; i++; return v, nil } // quét đều 0..99
	counts := map[int]int{}
	for k := 0; k < 1000; k++ {
		idx, _, err := PickPrize(ps, BudgetState{Total: 1 << 40}, rnd)
		if err != nil {
			t.Fatal(err)
		}
		counts[idx]++
	}
	if counts[0] != 600 || counts[1] != 300 || counts[2] != 100 {
		t.Fatalf("distribution %v", counts)
	}
}

func TestPickPrize_FallbackStockAndBudget(t *testing.T) {
	ps := wheelPrizes()
	// hết tồn giải 3 -> rơi về NONE
	ps[2].Used = 2
	idx, fell, err := PickPrize(ps, BudgetState{Total: 1 << 40}, fixedRnd(95))
	if err != nil || idx != 0 || !fell {
		t.Fatalf("stock fallback: idx=%d fell=%v err=%v", idx, fell, err)
	}
	// ngân sách còn 10.000 < 20.000 -> voucher không còn
	ps = wheelPrizes()
	idx, fell, _ = PickPrize(ps, BudgetState{Spent: 990000, Total: 1000000}, fixedRnd(70))
	if idx != 0 || !fell {
		t.Fatalf("budget fallback: idx=%d fell=%v", idx, fell)
	}
	// vừa đủ ngân sách -> vẫn trúng (spent + value == total)
	idx, fell, _ = PickPrize(ps, BudgetState{Spent: 980000, Total: 1000000}, fixedRnd(70))
	if idx != 1 || fell {
		t.Fatalf("exact budget: idx=%d fell=%v", idx, fell)
	}
	// trần ngày
	d := int64(50000)
	idx, fell, _ = PickPrize(ps, BudgetState{Total: 1 << 40, DailySpent: 40000, Daily: &d}, fixedRnd(70))
	if idx != 0 || !fell {
		t.Fatalf("daily fallback: idx=%d fell=%v", idx, fell)
	}
	// không có NONE -> lỗi
	if _, _, err := PickPrize(ps[1:], BudgetState{Spent: 1000000, Total: 1000000}, fixedRnd(0)); err == nil {
		t.Fatal("expected error without NONE prize")
	}
}

func TestPrizeAvailable(t *testing.T) {
	none := Prize{Kind: "NONE", Weight: 10, ValueVND: 999999999}
	if !PrizeAvailable(none, BudgetState{Spent: 5, Total: 5}) {
		t.Fatal("NONE must ignore budget")
	}
	if PrizeAvailable(Prize{Kind: "POINTS", Weight: 0}, BudgetState{Total: 100}) {
		t.Fatal("weight 0 is never available")
	}
	if !PrizeAvailable(Prize{Kind: "POINTS", Weight: 5, ValueVND: 0}, BudgetState{Spent: 100, Total: 100}) {
		t.Fatal("zero-cost prize is always within budget")
	}
}

func TestExpectedCostAndWarnings(t *testing.T) {
	ps := wheelPrizes() // 30*20000 + 10*100000 = 1.600.000 / 100 = 16.000
	if got := ExpectedCostPerSpin(ps); got != 16000 {
		t.Fatalf("expected cost %d", got)
	}
	c := &Campaign{TotalBudget: 1_000_000}
	if w := ActivationWarnings(c, ps, 0); len(w) != 0 {
		t.Fatalf("no warning expected: %v", w)
	}
	if w := ActivationWarnings(c, ps, 62); len(w) != 0 { // 62*16000 = 992000
		t.Fatalf("under budget: %v", w)
	}
	if w := ActivationWarnings(c, ps, 100); len(w) != 1 { // 1.600.000 > 1.000.000
		t.Fatalf("over budget: %v", w)
	}
	c.TotalBudget = 10000
	if w := ActivationWarnings(c, ps, 0); len(w) != 1 {
		t.Fatalf("budget below one spin: %v", w)
	}
}

func TestRandCode(t *testing.T) {
	var i int64
	rnd := func(n int64) (int64, error) { v := i % n; i++; return v, nil }
	code, err := RandCode(8, pickupAlphabet, rnd)
	if err != nil || len(code) != 8 {
		t.Fatalf("code %q err %v", code, err)
	}
	for _, r := range code {
		if !strings.ContainsRune(pickupAlphabet, r) || strings.ContainsRune("ILO01", r) {
			t.Fatalf("ambiguous char %q in %q", r, code)
		}
	}
	if strings.ContainsAny(pickupAlphabet, "ILO01") {
		t.Fatal("alphabet must not contain ambiguous chars")
	}
	// CSPRNG thật
	a, _ := RandCode(8, pickupAlphabet, cryptoRand)
	b, _ := RandCode(8, pickupAlphabet, cryptoRand)
	if a == b {
		t.Fatalf("two random codes equal: %s", a)
	}
}

func TestDayStart(t *testing.T) {
	// 2026-12-08 18:30 UTC = 01:30 ngày 09 (ICT) -> ngày bắt đầu 08 17:00 UTC
	got := DayStart(time.Date(2026, 12, 8, 18, 30, 0, 0, time.UTC)).UTC()
	want := time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestActivationErrors_WheelFull(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	c := &Campaign{Kind: KindWheel, Name: "Vòng quay", RulesText: "thể lệ", StartsAt: now, EndsAt: now.Add(24 * time.Hour), OrderWindowHours: 24,
		Channels: []string{"WEB", "POS"}, MaxSpinsPerPhone: 1, PickupDays: 30, TotalBudget: 1000000}
	ok := wheelPrizes()
	ok[0].Weight, ok[1].Weight, ok[2].Weight = 60, 30, 10
	if errs := ActivationErrors(c, ok, now); len(errs) != 0 {
		t.Fatalf("valid wheel rejected: %v", errs)
	}
	bad := wheelPrizes()
	bad[0].Weight = 50
	if errs := ActivationErrors(c, bad, now); len(errs) == 0 {
		t.Fatal("weights != 100 must fail")
	}
	noNone := ok[1:]
	noNone[0].Weight, noNone[1].Weight = 75, 25
	if errs := ActivationErrors(c, noNone, now); len(errs) == 0 {
		t.Fatal("missing NONE must fail")
	}
	c2 := *c
	c2.TotalBudget = 0
	if errs := ActivationErrors(&c2, ok, now); len(errs) == 0 {
		t.Fatal("zero budget must fail")
	}
	c3 := *c
	c3.RulesText = "  "
	if errs := ActivationErrors(&c3, ok, now); len(errs) == 0 {
		t.Fatal("empty rules must fail")
	}
	d := 0
	c4 := *c
	c4.MaxSpinsPerPhoneDay = &d
	if errs := ValidateCampaign(&c4); len(errs) == 0 {
		t.Fatal("day limit 0 must fail")
	}
}

func TestValidatePrizes_VoucherPercent(t *testing.T) {
	k, v := "PERCENT", int64(150)
	errs := ValidatePrizes(KindWheel, []PrizeInput{{Kind: "VOUCHER", Name: "x", Weight: 10, VoucherKind: &k, VoucherValue: &v}})
	if len(errs) == 0 {
		t.Fatal("percent > 100 must fail")
	}
	v = 20
	if errs := ValidatePrizes(KindWheel, []PrizeInput{{Kind: "VOUCHER", Name: "x", Weight: 10, VoucherKind: &k, VoucherValue: &v}}); len(errs) != 0 {
		t.Fatalf("valid percent rejected: %v", errs)
	}
}
