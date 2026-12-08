package promo

import (
	"strings"
	"testing"
	"time"
)

func ptr(v int64) *int64 { return &v }

func def(minOrder int64, repeatable bool, maxRepeat int64, conds ...cond) *promoDef {
	return &promoDef{id: 1, name: "KM", minOrder: minOrder, repeatable: repeatable, maxRepeat: maxRepeat, conds: conds,
		gifts: []giftDef{{unitID: 9, qty: 1, productName: "Khăn", unitName: "Cái", productID: 9, factor: 1, active: true}}}
}

func TestRepeats_ANDConditions(t *testing.T) {
	d := def(0, false, 1, cond{unitID: 1, minQty: 2}, cond{unitID: 2, minQty: 1})
	if k, _, _, _, _ := d.repeats(map[int64]int64{1: 2, 2: 1}, 0); k != 1 {
		t.Fatalf("both met: k=%d", k)
	}
	k, mq, mu, _, partial := d.repeats(map[int64]int64{1: 5}, 0)
	if k != 0 || mq == nil || *mq != 1 || mu == nil || *mu != 2 || !partial {
		t.Fatalf("missing unit 2: k=%d mq=%v mu=%v partial=%v", k, mq, mu, partial)
	}
	if k, _, _, _, partial := d.repeats(map[int64]int64{}, 0); k != 0 || partial {
		t.Fatalf("empty cart: k=%d partial=%v", k, partial)
	}
}

func TestRepeats_ThresholdAndCaps(t *testing.T) {
	d := def(500_000, false, 1)
	if k, _, _, ma, _ := d.repeats(nil, 499_999); k != 0 || ma == nil || *ma != 1 {
		t.Fatalf("below threshold: k=%d ma=%v", k, ma)
	}
	if k, _, _, _, _ := d.repeats(nil, 500_000); k != 1 {
		t.Fatalf("at threshold: k=%d", k)
	}
	if k, _, _, _, _ := d.repeats(nil, 5_000_000); k != 1 {
		t.Fatalf("not repeatable must cap at 1: k=%d", k)
	}
	r := def(500_000, true, 3)
	for total, want := range map[int64]int64{499_999: 0, 1_000_000: 2, 1_499_999: 2, 1_500_000: 3, 9_000_000: 3} {
		if k, _, _, _, _ := r.repeats(nil, total); k != want {
			t.Errorf("total %d: k=%d want %d", total, k, want)
		}
	}
}

func TestRepeats_MultiplierTakesMinOfConditionsAndAmount(t *testing.T) {
	d := def(1_000_000, true, 10, cond{unitID: 1, minQty: 2}, cond{unitID: 2, minQty: 3})
	// điều kiện 1: 8/2=4; điều kiện 2: 6/3=2; tiền: 5.000.000/1.000.000=5 -> k=2
	if k, _, _, _, _ := d.repeats(map[int64]int64{1: 8, 2: 6}, 5_000_000); k != 2 {
		t.Fatalf("k=%d want 2", k)
	}
	// tiền là nút thắt: 1.2tr -> 1
	if k, _, _, _, _ := d.repeats(map[int64]int64{1: 8, 2: 6}, 1_200_000); k != 1 {
		t.Fatalf("k=%d want 1", k)
	}
	// max_repeat chặn: 100 -> 10
	big := def(0, true, 4, cond{unitID: 1, minQty: 1})
	if k, _, _, _, _ := big.repeats(map[int64]int64{1: 100}, 0); k != 4 {
		t.Fatalf("max_repeat: k=%d", k)
	}
}

func TestRepeats_NoConditionNeverApplies(t *testing.T) {
	d := def(0, true, 5)
	if k, _, _, _, partial := d.repeats(map[int64]int64{1: 10}, 10_000_000); k != 0 || partial {
		t.Fatalf("promo without any condition must not apply: k=%d", k)
	}
}

func TestCartStats_PromoExcludedIgnored(t *testing.T) {
	units := map[int64]unitInfo{1: {productID: 1, factor: 1}, 2: {productID: 2, factor: 1, excluded: true}}
	qty, total := cartStats([]CartLine{
		{UnitID: 1, Qty: 2, UnitPrice: 100_000, Discount: 10_000},
		{UnitID: 2, Qty: 3, UnitPrice: 500_000},
		{UnitID: 1, Qty: 1, UnitPrice: 100_000},
	}, units)
	if qty[1] != 3 || qty[2] != 0 || total != 290_000 {
		t.Fatalf("qty=%v total=%d (excluded product must not count)", qty, total)
	}
}

func TestHintAndSummaryMessages(t *testing.T) {
	d := def(300_000, false, 1, cond{unitID: 1, minQty: 2, productName: "Sữa A", unitName: "Thùng"})
	if got := d.hintMessage(ptr(1), nil, "Thùng", "Sữa A"); got != "Mua thêm 1 Thùng Sữa A để nhận 1 Khăn" {
		t.Fatalf("qty hint: %q", got)
	}
	if got := d.hintMessage(nil, ptr(120_000), "", ""); got != "Mua thêm 120.000đ để nhận 1 Khăn" {
		t.Fatalf("amount hint: %q", got)
	}
	if got := d.summary(); got != "Mua 2 thùng và đủ 300.000đ tặng 1 Khăn" {
		t.Fatalf("summary: %q", got)
	}
	only := def(200_000, false, 1)
	if got := only.summary(); !strings.HasPrefix(got, "Đơn từ 200.000đ") {
		t.Fatalf("amount-only summary: %q", got)
	}
}

func TestUsable_ExcludedOrInactiveGiftBlocksPromotion(t *testing.T) {
	d := def(0, false, 1, cond{unitID: 1, minQty: 1})
	if !d.usable() {
		t.Fatal("plain promo must be usable")
	}
	d.gifts[0].excluded = true
	if d.usable() {
		t.Fatal("promo_excluded gift must never be given")
	}
	d.gifts[0].excluded, d.gifts[0].active = false, false
	if d.usable() {
		t.Fatal("inactive gift product must block the promo")
	}
}

func TestValidateQuoteIn(t *testing.T) {
	items, err := ValidateQuoteIn(&QuoteIn{Items: []QuoteItemIn{{UnitID: 1, Qty: 2}, {UnitID: 1, Qty: 3}, {UnitID: 2, Qty: 1}}})
	if err != nil || len(items) != 2 || items[0].Qty != 5 {
		t.Fatalf("merge: %v %v", items, err)
	}
	for name, in := range map[string]QuoteIn{
		"empty":    {},
		"qty0":     {Items: []QuoteItemIn{{UnitID: 1, Qty: 0}}},
		"unit0":    {Items: []QuoteItemIn{{UnitID: 0, Qty: 1}}},
		"too-many": {Items: make([]QuoteItemIn, 51)},
	} {
		in := in
		if _, err := ValidateQuoteIn(&in); err == nil {
			t.Errorf("%s: want validation error", name)
		}
	}
}

func TestInputNormalize(t *testing.T) {
	now := time.Now()
	ok := Input{Name: "Mua 2 tặng 1", StartsAt: now, EndsAt: now.Add(time.Hour),
		BuyConditions: []CondIn{{UnitID: 1, MinQty: 2}}, Gifts: []GiftIn{{UnitID: 2, Qty: 1}}}
	if err := ok.normalize(); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
	if ok.OnGiftOut != "SKIP" || ok.MaxRepeat != 1 || len(ok.Channels) != 2 {
		t.Fatalf("defaults: %+v", ok)
	}
	cases := map[string]func(*Input){
		"no gifts":              func(i *Input) { i.Gifts = nil },
		"no condition":          func(i *Input) { i.BuyConditions = nil },
		"bad window":            func(i *Input) { i.EndsAt = i.StartsAt },
		"dup condition unit":    func(i *Input) { i.BuyConditions = append(i.BuyConditions, CondIn{UnitID: 1, MinQty: 1}) },
		"bad on_gift_out":       func(i *Input) { i.OnGiftOut = "MAYBE" },
		"bad channel":           func(i *Input) { i.Channels = []string{"APP"} },
		"zero gift qty":         func(i *Input) { i.Gifts[0].Qty = 0 },
		"negative min order":    func(i *Input) { i.MinOrderAmount = -1 },
		"negative quota":        func(i *Input) { q := -1; i.GiftQuota = &q },
		"max_repeat too large":  func(i *Input) { i.MaxRepeat = 101 },
		"empty name":            func(i *Input) { i.Name = "  " },
		"condition qty too big": func(i *Input) { i.BuyConditions[0].MinQty = 10000 },
	}
	for name, mut := range cases {
		in := Input{Name: "x", StartsAt: now, EndsAt: now.Add(time.Hour),
			BuyConditions: []CondIn{{UnitID: 1, MinQty: 2}}, Gifts: []GiftIn{{UnitID: 2, Qty: 1}}}
		mut(&in)
		if err := in.normalize(); err == nil {
			t.Errorf("%s: want validation error", name)
		}
	}
	// chỉ cần ngưỡng tiền cũng hợp lệ
	amountOnly := Input{Name: "Đơn từ 500k", StartsAt: now, EndsAt: now.Add(time.Hour), MinOrderAmount: 500_000, Gifts: []GiftIn{{UnitID: 2, Qty: 1}}}
	if err := amountOnly.normalize(); err != nil {
		t.Fatalf("amount-only: %v", err)
	}
}

func TestBuildQuote(t *testing.T) {
	pid := int64(7)
	lines := []QuoteLine{{UnitID: 1, Qty: 2, UnitPrice: 100, LineTotal: 200, PromotionID: &pid}, {UnitID: 2, Qty: 1, UnitPrice: 50, LineTotal: 50}}
	res := &Result{Gifts: []GiftLine{{PromotionID: 3, PromotionName: "KM", ProductID: 9, ProductName: "Khăn", UnitID: 9, UnitName: "Cái", Qty: 2, ImageKey: "p/9.webp"}}}
	q := BuildQuote(lines, res, func(k string) string { return "https://img/" + k })
	if q.Subtotal != 250 || q.Total != 250 || q.DiscountAmount != 0 || len(q.Gifts) != 1 || q.Gifts[0].ImageURL == nil || *q.Gifts[0].ImageURL != "https://img/p/9.webp" {
		t.Fatalf("quote: %+v", q)
	}
	if q.Hints == nil || q.Warnings == nil {
		t.Fatal("hints/warnings must be empty arrays, not null")
	}
	if e := BuildQuote(nil, nil, nil); e.Lines == nil || e.Gifts == nil {
		t.Fatal("empty quote arrays must not be null")
	}
}
