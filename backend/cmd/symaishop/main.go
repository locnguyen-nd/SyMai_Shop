// Command symaishop: HTTP server, migrate và seed-owner.
//
//	symaishop [serve]
//	symaishop migrate up|down|status
//	symaishop seed-owner        (SEED_OWNER_USERNAME, SEED_OWNER_PASSWORD, SEED_OWNER_FULLNAME)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/symaishop/symaishop/internal/campaign"
	"github.com/symaishop/symaishop/internal/cash"
	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/einvoice"
	"github.com/symaishop/symaishop/internal/label"
	"github.com/symaishop/symaishop/internal/loyalty"
	"github.com/symaishop/symaishop/internal/marketing"
	"github.com/symaishop/symaishop/internal/notify"
	"github.com/symaishop/symaishop/internal/order"
	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/config"
	"github.com/symaishop/symaishop/internal/platform/db"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
	"github.com/symaishop/symaishop/internal/platform/logger"
	"github.com/symaishop/symaishop/internal/platform/server"
	"github.com/symaishop/symaishop/internal/printing"
	"github.com/symaishop/symaishop/internal/receiptscan"
	"github.com/symaishop/symaishop/internal/store"
	"github.com/symaishop/symaishop/internal/worker"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	log := logger.New(os.Stdout, cfg.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "migrate":
		return migrate(ctx, cfg, args[1:])
	case "seed-owner":
		pool, err := db.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer pool.Close()
		created, err := auth.SeedOwner(ctx, pool, os.Getenv("SEED_OWNER_USERNAME"), os.Getenv("SEED_OWNER_FULLNAME"), os.Getenv("SEED_OWNER_PASSWORD"))
		if err != nil {
			return err
		}
		if created {
			fmt.Println("owner created")
		} else {
			fmt.Println("owner already exists, nothing changed")
		}
		return nil
	case "serve":
		return serve(ctx, cfg, log)
	default:
		return fmt.Errorf("unknown command %q (serve | migrate up|down|status | seed-owner)", cmd)
	}
}

func migrate(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: migrate up|down|status")
	}
	switch args[0] {
	case "up":
		res, err := db.MigrateUp(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		if len(res) == 0 {
			fmt.Println("no migrations to apply")
		}
		for _, r := range res {
			fmt.Printf("applied %s (%s)\n", r.Source.Path, r.Duration)
		}
	case "down":
		r, err := db.MigrateDown(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		fmt.Printf("reverted %s\n", r.Source.Path)
	case "status":
		st, err := db.MigrateStatus(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		for _, s := range st {
			fmt.Printf("%-30s %s\n", s.Source.Path, s.State)
		}
	default:
		return fmt.Errorf("unknown migrate command %q", args[0])
	}
	return nil
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	if err := cfg.ValidateServe(); err != nil {
		return err
	}
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	tokens, err := auth.NewTokenManager(cfg.JWTSecret, cfg.AccessTTL)
	if err != nil {
		return err
	}
	idem := idempotency.NewStore(pool)
	notifySvc := notify.NewService(pool, log, notify.ConfigFromEnv(os.Getenv))
	handler := server.New(server.Deps{
		Notify: notifySvc,
		Pool:   pool, Tokens: tokens, Auth: auth.NewService(pool, tokens, cfg.RefreshTTL),
		Idempotency: idem, Log: log, CookieSecure: cfg.CookieSecure,
	})

	go func() { // dọn idempotency key quá 24h
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := idem.Purge(ctx); err != nil {
					log.Warn("idempotency purge failed", "err", err)
				} else if n > 0 {
					log.Info("idempotency purged", "rows", n)
				}
			}
		}
	}()

	go func() { // B-24: làm mới product_stats (bán chạy 30 ngày) mỗi 15 phút, chạy ngay lúc khởi động
		refresh := func() {
			if _, err := catalog.RefreshProductStats(ctx, pool); err != nil && ctx.Err() == nil {
				log.Warn("product_stats refresh failed", "err", err)
			}
		}
		refresh()
		t := time.NewTicker(15 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				refresh()
			}
		}
	}()

	go func() { // B-30 AC5: dọn store_events > 90 ngày, chạy lúc khởi động rồi mỗi 24h
		purge := func() {
			if n, err := store.PurgeEvents(ctx, pool, time.Now()); err != nil && ctx.Err() == nil {
				log.Warn("store_events purge failed", "err", err)
			} else if n > 0 {
				log.Info("store_events purged", "rows", n)
			}
		}
		purge()
		t := time.NewTicker(24 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				purge()
			}
		}
	}()

	// B-10 AC5: mỗi 5 phút hủy đơn NEW có giữ chỗ quá hạn
	go worker.RunReservationExpiry(ctx, order.NewService(pool), 5*time.Minute, time.Now,
		func(err error) { log.Warn("reservation expiry failed", "err", err) },
		func(n int) { log.Info("reservations expired", "orders", n) })

	// B-25: chi định kỳ sinh phiếu lúc 06:00 (và sinh bù khi khởi động)
	go cash.NewService(pool).RunDaily(ctx, time.Now, func(err error) { log.Warn("recurring expenses failed", "err", err) },
		func(n int) { log.Info("recurring expenses posted", "entries", n) })

	// I-06: hết hạn điểm loyalty (FIFO) lúc 01:00 giờ VN, bù khi khởi động
	go loyalty.NewService(pool).RunDaily(ctx, func(err error) { log.Warn("loyalty expiry failed", "err", err) },
		func(c int, p int64) { log.Info("loyalty points expired", "customers", c, "points", p) })

	// S-01: nhãn AUTO "Date xa" tính lại mỗi 15 phút
	go marketing.NewService(pool).RunScheduler(ctx, time.Minute, func(err error) { log.Warn("publish scheduled posts failed", "err", err) })
	go label.NewService(pool).RunAuto(ctx, 15*time.Minute, func(err error) { log.Warn("auto labels failed", "err", err) })

	// B-23: worker đọc phiếu NCC bằng AI (chỉ làm việc khi cờ ocr_receipt bật và có scan PENDING)
	go receiptscan.NewService(pool, receiptscan.R2Fetcher{Cfg: catalog.R2FromEnv(os.Getenv)}).Run(ctx)

	go outbox.New(pool, log, notifySvc.Notifiers()...).Run(ctx) // I-02: dispatcher outbox

	// B-31: worker hóa đơn điện tử (chỉ làm việc khi cờ einvoice bật và có bản ghi đến hạn)
	go einvoice.NewService(pool, log).Run(ctx)

	// P-03: hết hạn nhận quà (quay lấy số/vòng quay) mỗi giờ
	go campaign.NewService(pool, log, campaign.ConfigFromEnv(os.Getenv), nil).RunExpiry(ctx, time.Hour,
		func(err error) { log.Warn("campaign pickup expiry failed", "err", err) },
		func(n int64) { log.Info("campaign prizes expired", "count", n) })

	go printing.NewService(pool).RunReaper(ctx, 10*time.Second, func(err error) { log.Warn("print reaper failed", "err", err) })

	srv := &http.Server{
		Addr: cfg.HTTPAddr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutCtx)
}
