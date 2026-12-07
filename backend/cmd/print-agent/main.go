// Command print-agent: kéo job in từ server (long-poll HTTPS) và gửi RAW TCP :9100 tới máy in mạng trong LAN.
//
//	print-agent -url https://shop.example.com/v1 -token pa_xxx      chạy ở console
//	print-agent -config C:\print-agent\config.json                  đọc cấu hình từ file
//	print-agent install|uninstall|start|stop                        (Windows) quản lý service
//
// Cấu hình cũng đọc từ PRINT_AGENT_URL / PRINT_AGENT_TOKEN, hoặc config.json cạnh file .exe.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

func loadConfig(path, url, token string) (config, error) {
	var c config
	if path == "" {
		if exe, err := os.Executable(); err == nil {
			if p := filepath.Join(filepath.Dir(exe), "config.json"); fileExists(p) {
				path = p
			}
		}
	}
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return c, err
		}
		if err := json.Unmarshal(b, &c); err != nil {
			return c, fmt.Errorf("config %s: %w", path, err)
		}
	}
	if v := os.Getenv("PRINT_AGENT_URL"); v != "" {
		c.URL = v
	}
	if v := os.Getenv("PRINT_AGENT_TOKEN"); v != "" {
		c.Token = v
	}
	if url != "" {
		c.URL = url
	}
	if token != "" {
		c.Token = token
	}
	return c, c.validate()
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func main() {
	if err := realMain(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func realMain(args []string) error {
	if len(args) > 0 && (args[0] == "install" || args[0] == "uninstall" || args[0] == "start" || args[0] == "stop") {
		return serviceControl(args[0])
	}
	fs := flag.NewFlagSet("print-agent", flag.ContinueOnError)
	url := fs.String("url", "", "URL API, vd https://shop.example.com/v1")
	token := fs.String("token", "", "token Print Agent")
	cfgPath := fs.String("config", "", "đường dẫn config.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := loadConfig(*cfgPath, *url, *token)
	if err != nil {
		return err
	}
	if handled, err := runAsService(cfg); handled {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runAgent(ctx, cfg, os.Stderr)
	return nil
}

func runAgent(ctx context.Context, cfg config, out io.Writer) {
	log := slog.New(slog.NewTextHandler(out, nil))
	log.Info("print-agent started", "url", cfg.URL)
	newAgent(cfg, log).run(ctx)
	log.Info("print-agent stopped")
}
