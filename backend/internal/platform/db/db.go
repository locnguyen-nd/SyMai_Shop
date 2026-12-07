// Package db: pgx pool và chạy migration goose (embed).
package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/symaishop/symaishop/migrations"
)

// NewPool mở pgx pool (tối đa 10 kết nối theo system-design mục 4) và ping thử.
func NewPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func provider(url string) (*goose.Provider, *sql.DB, error) {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return nil, nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS, goose.WithAllowOutofOrder(true)) // 0183/0185 đến sau 0190/0200 trên DB dev
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	return p, sqlDB, nil
}

var _ = stdlib.GetDefaultDriver // import stdlib để đăng ký driver "pgx" cho database/sql

// MigrateUp áp dụng mọi migration chưa chạy; chạy lại không lỗi.
func MigrateUp(ctx context.Context, url string) ([]*goose.MigrationResult, error) {
	p, sqlDB, err := provider(url)
	if err != nil {
		return nil, err
	}
	defer sqlDB.Close()
	return p.Up(ctx)
}

// MigrateDown hoàn tác 1 migration gần nhất (chỉ dùng dev).
func MigrateDown(ctx context.Context, url string) (*goose.MigrationResult, error) {
	p, sqlDB, err := provider(url)
	if err != nil {
		return nil, err
	}
	defer sqlDB.Close()
	return p.Down(ctx)
}

// MigrateStatus liệt kê trạng thái các migration.
func MigrateStatus(ctx context.Context, url string) ([]*goose.MigrationStatus, error) {
	p, sqlDB, err := provider(url)
	if err != nil {
		return nil, err
	}
	defer sqlDB.Close()
	return p.Status(ctx)
}
