package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// config là cấu hình của agent (JSON, biến môi trường hoặc cờ dòng lệnh).
type config struct {
	URL   string `json:"url"`   // vd https://shop.example.com/v1
	Token string `json:"token"` // token Print Agent (hiện 1 lần khi tạo trong Cài đặt)
}

func (c config) validate() error {
	if !strings.HasPrefix(c.URL, "http://") && !strings.HasPrefix(c.URL, "https://") {
		return errors.New("url must start with http:// or https://")
	}
	if c.Token == "" {
		return errors.New("token is required")
	}
	return nil
}

type claimResp struct {
	JobID      int64  `json:"job_id"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	PayloadB64 string `json:"payload_b64"`
}

type agent struct {
	cfg         config
	http        *http.Client
	log         *slog.Logger
	dialTimeout time.Duration
	writeTO     time.Duration
	minBackoff  time.Duration
	maxBackoff  time.Duration
}

func newAgent(cfg config, log *slog.Logger) *agent {
	return &agent{
		cfg: cfg, log: log,
		http:        &http.Client{Timeout: 40 * time.Second}, // long-poll server tối đa 25s
		dialTimeout: 5 * time.Second, writeTO: 20 * time.Second,
		minBackoff: 2 * time.Second, maxBackoff: 30 * time.Second,
	}
}

func (a *agent) do(ctx context.Context, path string, body any) (*http.Response, error) {
	var rd io.Reader = http.NoBody
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.cfg.URL, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	return a.http.Do(req)
}

// claim trả (nil, nil) khi không có job (204).
func (a *agent) claim(ctx context.Context) (*claimResp, error) {
	resp, err := a.do(ctx, "/agent/print/claim", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
		var c claimResp
		if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
			return nil, err
		}
		return &c, nil
	default:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("claim: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
}

func (a *agent) report(ctx context.Context, id int64, ok bool, msg string) error {
	resp, err := a.do(ctx, "/agent/print/"+strconv.FormatInt(id, 10)+"/result", map[string]any{"ok": ok, "error": msg})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("result: HTTP %d", resp.StatusCode)
	}
	return nil
}

// sendTCP mở kết nối RAW tới máy in và ghi toàn bộ payload.
func (a *agent) sendTCP(ctx context.Context, host string, port int, payload []byte) error {
	d := net.Dialer{Timeout: a.dialTimeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(a.writeTO))
	if _, err := conn.Write(payload); err != nil {
		return err
	}
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.CloseWrite() // đẩy hết bộ đệm trước khi đóng
	}
	return nil
}

// handle in một job và báo kết quả (thử lại báo cáo vài lần khi mạng lỗi).
func (a *agent) handle(ctx context.Context, c *claimResp) {
	payload, err := base64.StdEncoding.DecodeString(c.PayloadB64)
	ok, msg := true, ""
	if err != nil {
		ok, msg = false, "payload không hợp lệ: "+err.Error()
	} else if err := a.sendTCP(ctx, c.Host, c.Port, payload); err != nil {
		ok, msg = false, "không gửi được tới máy in "+net.JoinHostPort(c.Host, strconv.Itoa(c.Port))+": "+err.Error()
	}
	if ok {
		a.log.Info("printed", "job", c.JobID, "bytes", len(payload))
	} else {
		a.log.Warn("print failed", "job", c.JobID, "err", msg)
	}
	wait := a.minBackoff
	for i := 0; i < 5; i++ {
		err := a.report(ctx, c.JobID, ok, msg)
		if err == nil {
			return
		}
		a.log.Warn("report failed", "job", c.JobID, "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, a.maxBackoff)
	}
}

// run vòng lặp claim -> in -> báo; lỗi mạng thì chờ lùi dần rồi tự chạy lại. Trả về khi ctx kết thúc.
func (a *agent) run(ctx context.Context) {
	backoff := a.minBackoff
	for ctx.Err() == nil {
		c, err := a.claim(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			a.log.Warn("claim failed, will retry", "err", err, "in", backoff.String())
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, a.maxBackoff)
			continue
		}
		backoff = a.minBackoff
		if c != nil {
			a.handle(ctx, c)
		}
	}
}
