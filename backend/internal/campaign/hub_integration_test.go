package campaign_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/auth"
)

// seedHub tạo mỗi loại một vài chiến dịch ở các trạng thái khác nhau.
func (e *env) seedHub() {
	e.t.Helper()
	e.numberCampaign(1, 100, true) // wheel/numbers running, còn 48 giờ
	e.exec(`INSERT INTO campaigns (kind, status, name, slug, starts_at, ends_at, total_budget, spent_budget)
	        VALUES ('WHEEL','ACTIVE','Quay sắp hết','quay-sap-het', now() - interval '1 day', now() + interval '1 day', 1000000, 250000),
	               ('WHEEL','DRAFT','Quay nháp','quay-nhap', now(), now() + interval '9 days', 500000, 0),
	               ('WHEEL','ACTIVE','Quay đã hết','quay-da-het', now() - interval '9 days', now() - interval '1 day', 500000, 500000)`)
	e.exec(`INSERT INTO promotions (slug, name, type, starts_at, ends_at, is_active, gift_quota, gift_given)
	        VALUES ('qua-1','Tặng quà A','GIFT', now() - interval '1 day', now() + interval '30 days', true, 10, 4),
	               ('qua-2','Tặng quà B','GIFT', now() + interval '1 day', now() + interval '30 days', true, NULL, 0),
	               ('km-1','Khuyến mãi A','ITEM_PRICE', now() - interval '1 day', now() + interval '30 days', false, NULL, 0),
	               ('fs-1','Flash A','FLASH_SALE', now() - interval '1 hour', now() + interval '2 hours', true, NULL, 0)`)
	e.exec(`INSERT INTO vouchers (code, name, kind, value, usage_limit, used_count, starts_at, ends_at, is_active)
	        VALUES ('MOI50','Mới 50k','AMOUNT',50000,100,25, now() - interval '1 day', now() + interval '20 days', true),
	               ('OLD','Cũ','AMOUNT',10000,NULL,3, now() - interval '9 days', now() - interval '2 days', true)`)
}

func TestHubOverview_CountsKpisAndRBAC(t *testing.T) {
	e := newEnv(t)
	e.seedHub()
	c, m, raw := e.call(auth.RoleStaff, "GET", "/admin/campaigns/overview", "")
	if c != 200 {
		t.Fatalf("staff overview %d %s", c, raw)
	}
	if c, _, _ = e.call("", "GET", "/admin/campaigns/overview", ""); c != 401 {
		t.Fatalf("anonymous overview %d", c)
	}
	var o struct {
		Counts map[string]int            `json:"counts"`
		ByKind map[string]map[string]int `json:"by_kind"`
		KPIs   struct {
			BudgetRemaining int64 `json:"budget_remaining"`
			ExpiringSoon    int64 `json:"expiring_soon"`
		} `json:"kpis"`
		Ending []struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"ending_soon"`
	}
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatal(err)
	}
	_ = m
	// running: quay số + quay sắp hết + quà A + flash + voucher MOI50 = 5; upcoming: quà B; paused: KM A; draft: quay nháp; ended: quay đã hết + OLD
	want := map[string]int{"running": 5, "upcoming": 1, "paused": 1, "draft": 1, "ended": 2}
	for k, v := range want {
		if o.Counts[k] != v {
			t.Errorf("counts[%s]=%d want %d (%s)", k, o.Counts[k], v, raw)
		}
	}
	if o.ByKind["wheel"]["running"] != 2 || o.ByKind["gift"]["upcoming"] != 1 || o.ByKind["flash"]["running"] != 1 || o.ByKind["voucher"]["ended"] != 1 || o.ByKind["promo"]["paused"] != 1 {
		t.Errorf("by_kind: %s", raw)
	}
	// ngân sách còn lại chỉ tính vòng quay đang chạy: (1.000.000 - 250.000) + 0 (chương trình quay số không có ngân sách)
	if o.KPIs.BudgetRemaining != 750000 {
		t.Errorf("budget_remaining=%d", o.KPIs.BudgetRemaining)
	}
	// sắp hết hạn (≤3 ngày, đang chạy): quay số (48h), quay sắp hết (1 ngày), flash (2 giờ)
	if o.KPIs.ExpiringSoon != 3 || len(o.Ending) != 3 || o.Ending[0].Kind != "flash" {
		t.Errorf("expiring: %d %+v", o.KPIs.ExpiringSoon, o.Ending)
	}
}

func TestHubUnified_FilterOrderPagination(t *testing.T) {
	e := newEnv(t)
	e.seedHub()
	get := func(q string) ([]map[string]any, string) {
		c, m, raw := e.call(auth.RoleOwner, "GET", "/admin/campaigns/unified"+q, "")
		if c != 200 {
			t.Fatalf("unified%s %d %s", q, c, raw)
		}
		items := []map[string]any{}
		for _, it := range m["items"].([]any) {
			items = append(items, it.(map[string]any))
		}
		next, _ := m["next_cursor"].(string)
		return items, next
	}
	all, next := get("")
	if len(all) != 10 || next != "" {
		t.Fatalf("all=%d next=%q", len(all), next)
	}
	// đang chạy trước, đã kết thúc cuối cùng
	if all[0]["status"] != "running" || all[9]["status"] != "ended" {
		t.Errorf("order: first=%v last=%v", all[0]["status"], all[9]["status"])
	}
	// phân trang theo cursor, không trùng/thiếu dòng
	seen := map[string]bool{}
	cur, pages := "", 0
	for {
		q := "?limit=4"
		if cur != "" {
			q += "&cursor=" + cur
		}
		items, nx := get(q)
		pages++
		for _, it := range items {
			k := it["kind"].(string) + "-" + fmt.Sprint(it["id"])
			if seen[k] {
				t.Fatalf("trùng %s", k)
			}
			seen[k] = true
		}
		if nx == "" {
			break
		}
		cur = nx
	}
	if len(seen) != 10 || pages != 3 {
		t.Errorf("seen=%d pages=%d", len(seen), pages)
	}
	// lọc
	if items, _ := get("?status=running&kind=voucher"); len(items) != 1 || items[0]["name"] != "MOI50 · Mới 50k" {
		t.Errorf("filter voucher running: %+v", items)
	}
	if items, _ := get("?q=quà"); len(items) != 2 {
		t.Errorf("q=quà: %d", len(items))
	}
	if items, _ := get("?q=%25"); len(items) != 0 {
		t.Errorf("q=%% phải coi là ký tự thường: %d", len(items))
	}
	// chỉ số chính + tiến độ
	items, _ := get("?kind=gift&status=running")
	hm := items[0]["headline_metric"].(map[string]any)
	if hm["label"] != "gifts" || hm["value"].(float64) != 4 || hm["total"].(float64) != 10 || items[0]["progress_pct"].(float64) != 40 {
		t.Errorf("gift metric: %+v", items[0])
	}
	// tham số sai -> 422
	for _, q := range []string{"?status=x", "?kind=x", "?limit=0", "?limit=999", "?cursor=@@"} {
		if c, _, _ := e.call(auth.RoleOwner, "GET", "/admin/campaigns/unified"+q, ""); c != 422 {
			t.Errorf("%s -> %d", q, c)
		}
	}
}
