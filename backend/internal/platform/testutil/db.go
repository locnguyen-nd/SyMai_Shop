// Package testutil: helper cho integration test (Postgres thật qua TEST_DATABASE_URL).
package testutil

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/db"
	"github.com/symaishop/symaishop/migrations"
)

// NewDB tạo database riêng cho test (CREATE DATABASE), áp migration nếu migrate=true, tự drop khi xong.
// Khi migrate=true, DB được nhân bản từ database mẫu đã migrate sẵn (xem ensureTemplate) nên rất nhanh.
// Trả pool và URL. Bỏ qua (Skip) nếu TEST_DATABASE_URL chưa đặt.
func NewDB(t *testing.T, migrate bool) (*pgxpool.Pool, string) {
	t.Helper()
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]

	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	if migrate {
		tmpl := ensureTemplate(ctx, t, conn, admin)
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+tmpl); err != nil {
			t.Fatalf("create db from template: %v", err)
		}
	} else if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create db: %v", err)
	}
	_ = conn.Close(ctx)

	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	testURL := u.String()

	pool, err := db.NewPool(ctx, testURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		c, err := pgx.Connect(context.Background(), admin)
		if err != nil {
			return
		}
		defer c.Close(context.Background())
		_, _ = c.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name))
	})
	return pool, testURL
}

// ensureTemplate tạo (một lần cho mỗi bộ migration) database mẫu đã migrate xong, để các test sau chỉ
// cần CREATE DATABASE ... TEMPLATE (nhanh, không chạy lại migration). Tên mẫu gắn với hash nội dung migration.
// Khóa advisory để nhiều tiến trình test (mỗi package một tiến trình) không tạo trùng.
func ensureTemplate(ctx context.Context, t *testing.T, conn *pgx.Conn, admin string) string {
	t.Helper()
	h := sha256.New()
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, _ := migrations.FS.ReadFile(e.Name())
		h.Write([]byte(e.Name()))
		h.Write(b)
	}
	tmpl := "tmpl_" + hex.EncodeToString(h.Sum(nil))[:16]

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(727001)"); err != nil {
		t.Fatalf("advisory lock: %v", err)
	}
	defer func() { _, _ = conn.Exec(ctx, "SELECT pg_advisory_unlock(727001)") }()

	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname=$1)", tmpl).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		return tmpl
	}
	building := tmpl + "_b"
	_, _ = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+building+" WITH (FORCE)")
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+building); err != nil {
		t.Fatalf("create template db: %v", err)
	}
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + building
	if _, err := db.MigrateUp(ctx, u.String()); err != nil {
		t.Fatalf("migrate template: %v", err)
	}
	if _, err := conn.Exec(ctx, "ALTER DATABASE "+building+" RENAME TO "+tmpl); err != nil {
		t.Fatalf("rename template: %v", err)
	}
	return tmpl
}
