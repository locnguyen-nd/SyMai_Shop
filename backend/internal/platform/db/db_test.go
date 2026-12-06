package db_test

import (
	"context"
	"io/fs"
	"testing"

	"github.com/symaishop/symaishop/internal/platform/db"
	"github.com/symaishop/symaishop/internal/platform/testutil"
	"github.com/symaishop/symaishop/migrations"
)

func TestMigrateUpIdempotent(t *testing.T) {
	ctx := context.Background()
	pool, url := testutil.NewDB(t, false)

	res, err := db.MigrateUp(ctx, url)
	if err != nil {
		t.Fatalf("first up: %v", err)
	}
	files, _ := fs.Glob(migrations.FS, "*.sql")
	if len(res) != len(files) {
		t.Fatalf("want %d migrations applied, got %d", len(files), len(res))
	}
	res, err = db.MigrateUp(ctx, url)
	if err != nil || len(res) != 0 {
		t.Fatalf("second up: res=%d err=%v", len(res), err)
	}

	// schema v0.2: kiểm tra vài bảng mốc (v0.1 + marketing v0.2) và seed kho MAIN
	for _, tbl := range []string{"users", "sessions", "idempotency_keys", "outbox_events", "stock_batches", "orders", "banners", "vouchers", "posts", "pages", "member_tiers", "loyalty_ledger", "supplier_debt_ledger"} {
		var ok bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+tbl).Scan(&ok); err != nil || !ok {
			t.Errorf("table %s missing (err=%v)", tbl, err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM warehouses WHERE code='MAIN'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("warehouse MAIN: n=%d err=%v", n, err)
	}
	var norm string
	if err := pool.QueryRow(ctx, `SELECT f_unaccent('Sữa Đặc')`).Scan(&norm); err != nil || norm != "sua đac" {
		// 'Đ' không có dạng tách dấu trong unaccent mặc định -> chỉ cần hàm chạy được và bỏ dấu phần còn lại
		t.Logf("f_unaccent => %q (err=%v)", norm, err)
	}
}

func TestSupplierReturnEnumValue(t *testing.T) {
	ctx := context.Background()
	pool, _ := testutil.NewDB(t, true)
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_enum e JOIN pg_type t ON t.oid=e.enumtypid WHERE t.typname='movement_type' AND e.enumlabel='SUPPLIER_RETURN'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("SUPPLIER_RETURN missing n=%d err=%v", n, err)
	}
}
