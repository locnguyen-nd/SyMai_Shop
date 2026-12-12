package notify_test

import (
	"bufio"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/notify"
	"github.com/symaishop/symaishop/internal/outbox"
	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/testutil"
)

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *notify.Service
	r    chi.Router
	tm   *auth.TokenManager
	zalo *httptest.Server
	hits *zaloHits
}

type zaloHits struct {
	n      atomic.Int64
	status atomic.Int64
	paths  chan string
	bodies chan string
}

func newEnv(t *testing.T, mod ...func(*notify.Config)) *env {
	t.Helper()
	pool, _ := testutil.NewDB(t, true)
	h := &zaloHits{paths: make(chan string, 100), bodies: make(chan string, 100)}
	h.status.Store(200)
	zs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.n.Add(1)
		b, _ := io.ReadAll(r.Body)
		h.paths <- r.URL.Path
		h.bodies <- string(b)
		w.WriteHeader(int(h.status.Load()))
	}))
	t.Cleanup(zs.Close)
	cfg := notify.Config{POSBaseURL: "https://pos.test", ZaloAPIBase: zs.URL, ZaloWebhookSecret: "whsecret", VAPIDSubject: "mailto:t@test.vn", Heartbeat: 40 * time.Millisecond}
	for _, m := range mod {
		m(&cfg)
	}
	svc := notify.NewService(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), cfg)
	tm, err := auth.NewTokenManager(testutil.JWTSecret, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	notify.Mount(r, svc, tm)
	return &env{t: t, pool: pool, svc: svc, r: r, tm: tm, zalo: zs, hits: h}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) one(sql string, args ...any) int64 {
	e.t.Helper()
	var n int64
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *env) user(name string, role auth.Role) (int64, string) {
	e.t.Helper()
	id := e.one(`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1,$3,'x',$2::user_role) RETURNING id`, name, string(role), name)
	tok, _, err := e.tm.Issue(id, role, "sess-"+name)
	if err != nil {
		e.t.Fatal(err)
	}
	return id, tok
}

func (e *env) do(method, path, tok, body string, hdr ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	e.r.ServeHTTP(rec, req)
	return rec
}

// seedOrder tạo đơn WEB COD kèm n dòng.
func (e *env) seedOrder(code string, lines int) int64 {
	e.t.Helper()
	pid := e.one(`INSERT INTO products (sku,name,slug,base_unit_name) VALUES ($1,'Meiji số 0 800g',$1,'Lon') RETURNING id`, "S-"+code)
	uid := e.one(`INSERT INTO product_units (product_id,name,factor,is_base,price) VALUES ($1,'Lon',1,true,520000) RETURNING id`, pid)
	total := int64(520000 * lines)
	oid := e.one(`INSERT INTO orders (code,channel,status,payment_status,fulfillment,customer_name,customer_phone,shipping_address,subtotal,total)
		VALUES ($1,'WEB','NEW','UNPAID','DELIVERY','Nguyễn Thị Lan','0912345678','12 Lê Lợi, P.1, TP. Vinh',$2,$2) RETURNING id`, code, total)
	for i := 0; i < lines; i++ {
		e.exec(`INSERT INTO order_items (order_id,product_id,unit_id,product_name,unit_name,factor,qty,unit_price,line_total) VALUES ($1,$2,$3,$4,'Lon',1,1,520000,520000)`,
			oid, pid, uid, fmt.Sprintf("Meiji số 0 800g %d", i))
	}
	return oid
}

func orderEvent(oid int64, code string) outbox.Event {
	p, _ := json.Marshal(map[string]any{"order_id": oid, "code": code, "total": 1040000, "payment_method": "BANK_TRANSFER"})
	return outbox.Event{ID: 1, Type: "order.created", Payload: p}
}

// AC8: template đúng integrations.md mục 1, <= 2000 ký tự, không lộ gì ngoài mẫu.
func TestOrderTemplate(t *testing.T) {
	e := newEnv(t)
	oid := e.seedOrder("SM2612060013", 2)
	m := notify.Compose(context.Background(), e.pool, "https://pos.test", orderEvent(oid, "SM2612060013"))
	for _, want := range []string{
		"🛒 ĐƠN MỚI SM2612060013 (Web)",
		"Khách: Nguyễn Thị Lan – 0912 345 678",
		"Giao: 12 Lê Lợi, P.1, TP. Vinh",
		"- Meiji số 0 800g 0 (Lon) x1 = 520.000",
		"Tổng: 1.040.000đ – Chuyển khoản (CHƯA nhận)",
		"Xem: https://pos.test/orders/SM2612060013",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("thiếu %q trong:\n%s", want, m.Text)
		}
	}
	big := e.seedOrder("SM2612060099", 400)
	m = notify.Compose(context.Background(), e.pool, "https://pos.test", orderEvent(big, "SM2612060099"))
	if n := len([]rune(m.Text)); n > notify.MaxTextRunes {
		t.Fatalf("dài %d ký tự", n)
	}
	if !strings.Contains(m.Text, "Xem: https://pos.test/orders/SM2612060099") {
		t.Fatal("tin dài mất dòng Xem")
	}
}

func TestZaloSendAndErrors(t *testing.T) {
	e := newEnv(t)
	oid := e.seedOrder("SM2612060013", 1)
	ctx := context.Background()
	// chưa cấu hình: bỏ qua, không gọi HTTP
	if err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612060013")); err != nil || e.hits.n.Load() != 0 {
		t.Fatalf("chưa cấu hình: err=%v hits=%d", err, e.hits.n.Load())
	}
	e.exec(`INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token','"SECRETTOKEN"'), ('notify.zalo_bot_recipients','[{"user_id":1,"chat_id":"c1"},{"user_id":2,"chat_id":"c2"}]')`)
	if err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612060013")); err != nil {
		t.Fatal(err)
	}
	if e.hits.n.Load() != 2 {
		t.Fatalf("muốn 2 lần gọi, có %d", e.hits.n.Load())
	}
	if p := <-e.hits.paths; p != "/botSECRETTOKEN/sendMessage" {
		t.Fatalf("path %q", p)
	}
	var body map[string]string
	_ = json.Unmarshal([]byte(<-e.hits.bodies), &body)
	if body["chat_id"] != "c1" || !strings.Contains(body["text"], "SM2612060013") {
		t.Fatalf("body %v", body)
	}
	e.exec(`DELETE FROM zalo_message_log`) // bỏ nhật ký chống gửi trùng để thử các lỗi HTTP
	// 500 -> lỗi tạm (retry), không lộ token
	e.hits.status.Store(500)
	err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612060013"))
	if err == nil || errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("500 phải là lỗi tạm: %v", err)
	}
	e.exec(`DELETE FROM zalo_message_log`)
	// 403 -> vĩnh viễn
	e.hits.status.Store(403)
	if err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612060013")); !errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("403 phải ErrPermanent: %v", err)
	}
	e.exec(`DELETE FROM zalo_message_log`)
	// lỗi mạng: không lộ token trong thông báo lỗi
	e.zalo.Close()
	err = e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612060013"))
	if err == nil || strings.Contains(err.Error(), "SECRETTOKEN") {
		t.Fatalf("lỗi mạng lộ token hoặc nil: %v", err)
	}
}

// AC4: ghép cặp bằng mã 6 số, dùng 1 lần, TTL 10 phút, webhook xác thực secret.
func TestZaloPairingWebhook(t *testing.T) {
	e := newEnv(t)
	ownerID, otok := e.user("owner", auth.RoleOwner)
	_, stok := e.user("staff", auth.RoleStaff)
	if rec := e.do("POST", "/notifications/zalo-bot/pairing-code", stok, ""); rec.Code != 403 {
		t.Fatalf("STAFF phải 403, có %d", rec.Code)
	}
	rec := e.do("POST", "/notifications/zalo-bot/pairing-code", otok, "")
	if rec.Code != 201 {
		t.Fatalf("pairing %d %s", rec.Code, rec.Body)
	}
	var pc struct {
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pc)
	if len(pc.Code) != 6 || time.Until(pc.ExpiresAt) > 10*time.Minute || time.Until(pc.ExpiresAt) < 9*time.Minute {
		t.Fatalf("code=%q exp=%v", pc.Code, pc.ExpiresAt)
	}
	msg := func(code string) string {
		return fmt.Sprintf(`{"ok":true,"result":{"event_name":"message.text.received","message":{"chat":{"id":"chat-77"},"text":"/dangky %s"}}}`, code)
	}
	if rec := e.do("POST", "/webhooks/zalo-bot", "", msg(pc.Code)); rec.Code != 401 {
		t.Fatalf("thiếu secret phải 401, có %d", rec.Code)
	}
	if rec := e.do("POST", "/webhooks/zalo-bot", "", msg(pc.Code), "X-Bot-Api-Secret-Token", "sai"); rec.Code != 401 {
		t.Fatalf("sai secret phải 401, có %d", rec.Code)
	}
	if e.one(`SELECT count(*) FROM settings WHERE key='notify.zalo_bot_recipients'`) != 0 {
		t.Fatal("chưa được lưu recipient")
	}
	if rec := e.do("POST", "/webhooks/zalo-bot", "", msg(pc.Code), "X-Bot-Api-Secret-Token", "whsecret"); rec.Code != 200 {
		t.Fatalf("webhook %d", rec.Code)
	}
	var raw []byte
	if err := e.pool.QueryRow(context.Background(), `SELECT value FROM settings WHERE key='notify.zalo_bot_recipients'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var rs []notify.ZaloRecipient
	_ = json.Unmarshal(raw, &rs)
	if len(rs) != 1 || rs[0].ChatID != "chat-77" || rs[0].UserID != ownerID {
		t.Fatalf("recipients %+v", rs)
	}
	if e.one(`SELECT count(*) FROM outbox_events WHERE event_type='zalo.reply' AND channel='zalo_bot'`) != 1 {
		t.Fatal("phải có tin trả lời qua outbox, không gọi HTTP trong request")
	}
	if e.hits.n.Load() != 0 {
		t.Fatal("webhook không được gọi HTTP ngoài")
	}
	// dùng 1 lần: mã đã dùng không đăng ký thêm chat khác
	other := strings.ReplaceAll(msg(pc.Code), "chat-77", "chat-88")
	e.do("POST", "/webhooks/zalo-bot", "", other, "X-Bot-Api-Secret-Token", "whsecret")
	_ = e.pool.QueryRow(context.Background(), `SELECT value FROM settings WHERE key='notify.zalo_bot_recipients'`).Scan(&raw)
	_ = json.Unmarshal(raw, &rs)
	if len(rs) != 1 {
		t.Fatalf("mã dùng lại: %+v", rs)
	}
	// hết hạn
	e.exec(`INSERT INTO settings (key,value) VALUES ('notify.pairing.123456', jsonb_build_object('user_id',$1::bigint,'expires_at', now() - interval '1 minute'))`, ownerID)
	e.do("POST", "/webhooks/zalo-bot", "", strings.ReplaceAll(msg("123456"), "chat-77", "chat-99"), "X-Bot-Api-Secret-Token", "whsecret")
	_ = e.pool.QueryRow(context.Background(), `SELECT value FROM settings WHERE key='notify.zalo_bot_recipients'`).Scan(&raw)
	_ = json.Unmarshal(raw, &rs)
	if len(rs) != 1 {
		t.Fatalf("mã hết hạn vẫn đăng ký: %+v", rs)
	}
	// reply được gửi bởi notifier tới đúng chat
	e.exec(`INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token','"T"') ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`)
	var ev outbox.Event
	_ = e.pool.QueryRow(context.Background(), `SELECT id, event_type, payload FROM outbox_events WHERE event_type='zalo.reply' ORDER BY id LIMIT 1`).Scan(&ev.ID, &ev.Type, &ev.Payload)
	if err := e.svc.Zalo.Send(context.Background(), ev); err != nil || e.hits.n.Load() != 1 {
		t.Fatalf("reply: %v hits=%d", err, e.hits.n.Load())
	}
}

func subKeys(t *testing.T) (p256dh, authSecret string) {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := make([]byte, 16)
	_, _ = rand.Read(a)
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(a)
}

// AC5: Web Push gửi tới mọi thiết bị OWNER/STAFF; 404/410 xóa subscription.
func TestWebPush(t *testing.T) {
	e := newEnv(t)
	_, otok := e.user("owner", auth.RoleOwner)
	sid, stok := e.user("staff", auth.RoleStaff)
	if rec := e.do("GET", "/push/vapid-key", "", ""); rec.Code != 401 {
		t.Fatalf("vapid-key cần đăng nhập: %d", rec.Code)
	}
	rec := e.do("GET", "/push/vapid-key", otok, "")
	var vk struct {
		PublicKey string `json:"public_key"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &vk)
	if rec.Code != 200 || len(vk.PublicKey) < 80 {
		t.Fatalf("vapid %d %s", rec.Code, rec.Body)
	}
	rec = e.do("GET", "/push/vapid-key", otok, "")
	var vk2 struct {
		PublicKey string `json:"public_key"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &vk2)
	if vk2.PublicKey != vk.PublicKey {
		t.Fatal("khóa VAPID phải ổn định giữa các lần gọi")
	}

	var gone atomic.Bool
	var okHits, goneHits atomic.Int64
	ps := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "vapid ") && !strings.HasPrefix(r.Header.Get("Authorization"), "WebPush ") {
			t.Errorf("thiếu VAPID Authorization: %q", r.Header.Get("Authorization"))
		}
		if strings.HasSuffix(r.URL.Path, "/gone") {
			goneHits.Add(1)
			if gone.Load() {
				w.WriteHeader(410)
				return
			}
		} else {
			okHits.Add(1)
		}
		w.WriteHeader(201)
	}))
	defer ps.Close()
	p1, a1 := subKeys(t)
	p2, a2 := subKeys(t)
	sub := func(tok, ep, p, a string) *httptest.ResponseRecorder {
		return e.do("POST", "/push/subscriptions", tok, fmt.Sprintf(`{"endpoint":%q,"keys":{"p256dh":%q,"auth":%q},"user_agent":"UA"}`, ep, p, a))
	}
	// endpoint phải https
	if rec := sub(otok, "http://x", p1, a1); rec.Code != 422 {
		t.Fatalf("http endpoint: %d", rec.Code)
	}
	// httptest dùng http:// nên chèn thẳng DB cho test gửi; vẫn kiểm API qua endpoint https
	if rec := sub(stok, "https://push.example/abc", p1, a1); rec.Code != 201 {
		t.Fatalf("subscribe %d %s", rec.Code, rec.Body)
	}
	if rec := sub(stok, "https://push.example/abc", p1, a1); rec.Code != 201 || e.one(`SELECT count(*) FROM push_subscriptions`) != 1 {
		t.Fatalf("upsert theo endpoint: %d", rec.Code)
	}
	if rec := e.do("DELETE", "/push/subscriptions?endpoint=https://push.example/abc", otok, ""); rec.Code != 204 || e.one(`SELECT count(*) FROM push_subscriptions`) != 1 {
		t.Fatal("OWNER không được xóa thiết bị của user khác")
	}
	if rec := e.do("DELETE", "/push/subscriptions?endpoint=https://push.example/abc", stok, ""); rec.Code != 204 || e.one(`SELECT count(*) FROM push_subscriptions`) != 0 {
		t.Fatal("xóa subscription của chính mình")
	}
	e.exec(`INSERT INTO push_subscriptions (user_id,endpoint,p256dh,auth) VALUES ($1,$2,$3,$4), ($1,$5,$6,$7)`,
		sid, ps.URL+"/ok", p1, a1, ps.URL+"/gone", p2, a2)
	oid := e.seedOrder("SM2612060013", 1)
	ev := orderEvent(oid, "SM2612060013")
	if err := e.svc.Push.Send(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if okHits.Load() != 1 || goneHits.Load() != 1 {
		t.Fatalf("hits ok=%d gone=%d", okHits.Load(), goneHits.Load())
	}
	if e.one(`SELECT count(*) FROM push_subscriptions WHERE last_ok_at IS NOT NULL`) != 2 {
		t.Fatal("last_ok_at phải được cập nhật")
	}
	gone.Store(true)
	if err := e.svc.Push.Send(context.Background(), ev); err != nil {
		t.Fatal(err)
	}
	if e.one(`SELECT count(*) FROM push_subscriptions`) != 1 || e.one(`SELECT count(*) FROM push_subscriptions WHERE endpoint LIKE '%/gone'`) != 0 {
		t.Fatal("410 phải xóa subscription")
	}
	// user bị khóa: không gửi
	e.exec(`UPDATE users SET is_active=false WHERE id=$1`, sid)
	before := okHits.Load()
	_ = e.svc.Push.Send(context.Background(), ev)
	if okHits.Load() != before {
		t.Fatal("user khóa vẫn nhận push")
	}
}

// AC6: SSE ticket, heartbeat, replay theo Last-Event-ID trong 5 phút.
func TestSSE(t *testing.T) {
	e := newEnv(t)
	_, tok := e.user("owner", auth.RoleOwner)
	srv := httptest.NewServer(e.r)
	defer srv.Close()

	if rec := e.do("GET", "/events/stream?ticket=bad", "", ""); rec.Code != 401 {
		t.Fatalf("ticket sai: %d", rec.Code)
	}
	if rec := e.do("POST", "/events/ticket", "", ""); rec.Code != 401 {
		t.Fatalf("ticket cần đăng nhập: %d", rec.Code)
	}
	ticket := func() string {
		rec := e.do("POST", "/events/ticket", tok, "")
		var m struct {
			Ticket string `json:"ticket"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		if rec.Code != 201 || m.Ticket == "" {
			t.Fatalf("ticket %d", rec.Code)
		}
		return m.Ticket
	}
	connect := func(last string) (*bufio.Reader, func()) {
		ctx, cancel := context.WithCancel(context.Background())
		req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/events/stream?ticket="+ticket(), nil)
		if last != "" {
			req.Header.Set("Last-Event-ID", last)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
			t.Fatalf("stream %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		return bufio.NewReader(resp.Body), func() { cancel(); resp.Body.Close() }
	}
	readUntil := func(r *bufio.Reader, sub string) string {
		t.Helper()
		var sb strings.Builder
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				l, err := r.ReadString('\n')
				sb.WriteString(l)
				if err != nil || strings.Contains(sb.String(), sub) {
					return
				}
			}
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("không thấy %q, nhận: %q", sub, sb.String())
		}
		return sb.String()
	}

	r1, close1 := connect("")
	readUntil(r1, "retry:")
	n := &notify.SSE{Hub: e.svc.Hub}
	_ = n.Send(context.Background(), outbox.Event{Type: "order.created", Payload: []byte(`{"code":"SM1"}`)})
	got := readUntil(r1, `"SM1"`)
	if !strings.Contains(got, "event: order.created") || !strings.Contains(got, "id: ") {
		t.Fatalf("frame %q", got)
	}
	idLine := got[strings.Index(got, "id: ")+4:]
	lastID := strings.TrimSpace(idLine[:strings.Index(idLine, "\n")])
	readUntil(r1, ": ping") // heartbeat
	close1()

	// sự kiện xảy ra khi client mất kết nối
	_ = n.Send(context.Background(), outbox.Event{Type: "payment.received", Payload: []byte(`{"order_code":"SM1"}`)})
	_ = n.Send(context.Background(), outbox.Event{Type: "stock.alert", Payload: []byte(`{"sku":"X"}`)})
	r2, close2 := connect(lastID)
	defer close2()
	got = readUntil(r2, "stock.alert")
	if !strings.Contains(got, "payment.received") || strings.Contains(got, "order.created") {
		t.Fatalf("replay sai: %q", got)
	}
	// ngoài 5 phút thì không replay
	e.svc.Hub.Now = func() time.Time { return time.Now().Add(6 * time.Minute) }
	r3, close3 := connect(lastID)
	defer close3()
	got = readUntil(r3, ": ping")
	if strings.Contains(got, "event:") {
		t.Fatalf("không được replay quá 5 phút: %q", got)
	}
}

// AC7: test từng kênh, admin outbox + retry.
func TestAdminOutboxAndTest(t *testing.T) {
	e := newEnv(t)
	_, otok := e.user("owner", auth.RoleOwner)
	_, stok := e.user("staff", auth.RoleStaff)
	rec := e.do("POST", "/notifications/test", otok, "")
	var res []struct {
		Channel string  `json:"channel"`
		OK      bool    `json:"ok"`
		Error   *string `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || len(res) != 3 {
		t.Fatalf("test %d %s", rec.Code, rec.Body)
	}
	byCh := map[string]bool{}
	for _, r := range res {
		byCh[r.Channel] = r.OK
		if !r.OK && (r.Error == nil || *r.Error == "") {
			t.Fatalf("%s lỗi nhưng không có thông báo", r.Channel)
		}
	}
	if byCh["zalo_bot"] || byCh["webpush"] || !byCh["sse"] {
		t.Fatalf("kết quả %v", byCh)
	}
	if rec := e.do("POST", "/notifications/test", stok, ""); rec.Code != 403 {
		t.Fatalf("STAFF: %d", rec.Code)
	}

	dead := e.one(`INSERT INTO outbox_events (event_type,channel,payload,status,attempts,last_error) VALUES ('order.created','zalo_bot','{"code":"SM9"}','DEAD',9,'boom') RETURNING id`)
	e.exec(`INSERT INTO outbox_events (event_type,channel,payload,status) VALUES ('order.created','sse','{}','SENT')`)
	rec = e.do("GET", "/admin/outbox", otok, "")
	var list []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list) != 1 || list[0]["last_error"] != "boom" {
		t.Fatalf("list %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("GET", "/admin/outbox?status=XYZ", otok, ""); rec.Code != 422 {
		t.Fatalf("status lạ: %d", rec.Code)
	}
	// Phân trang: có limit → {items,next_cursor}; cursor là id cuối trang trước.
	e.exec(`INSERT INTO outbox_events (event_type,channel,payload,status) VALUES ('order.created','sse','{}','DEAD'),('order.created','sse','{}','DEAD')`)
	rec = e.do("GET", "/admin/outbox?limit=2", otok, "")
	var pg struct {
		Items      []map[string]any `json:"items"`
		NextCursor *string          `json:"next_cursor"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &pg)
	if rec.Code != 200 || len(pg.Items) != 2 || pg.NextCursor == nil {
		t.Fatalf("trang 1 %d %s", rec.Code, rec.Body)
	}
	rec = e.do("GET", "/admin/outbox?limit=2&cursor="+*pg.NextCursor, otok, "")
	pg.Items, pg.NextCursor = nil, nil
	_ = json.Unmarshal(rec.Body.Bytes(), &pg)
	if rec.Code != 200 || len(pg.Items) != 1 || pg.NextCursor != nil {
		t.Fatalf("trang 2 %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("GET", "/admin/outbox", stok, ""); rec.Code != 403 {
		t.Fatalf("STAFF: %d", rec.Code)
	}
	if rec := e.do("POST", fmt.Sprintf("/admin/outbox/%d/retry", dead), stok, ""); rec.Code != 403 {
		t.Fatalf("STAFF retry: %d", rec.Code)
	}
	if rec := e.do("POST", "/admin/outbox/99999/retry", otok, ""); rec.Code != 404 {
		t.Fatalf("retry không tồn tại: %d", rec.Code)
	}
	if rec := e.do("POST", fmt.Sprintf("/admin/outbox/%d/retry", dead), otok, ""); rec.Code != 202 {
		t.Fatalf("retry %d", rec.Code)
	}
	if e.one(`SELECT count(*) FROM outbox_events WHERE id=$1 AND status='PENDING' AND attempts=0`, dead) != 1 {
		t.Fatal("retry phải đặt PENDING, attempts=0")
	}
	if rec := e.do("POST", fmt.Sprintf("/admin/outbox/%d/retry", dead), otok, ""); rec.Code != 409 {
		t.Fatalf("retry lần 2 (không DEAD): %d", rec.Code)
	}
}

// AC2/AC8 end-to-end: outbox -> dispatcher -> Notifier thật (Zalo qua httptest) + SSE.
func TestDispatcherEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.exec(`INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token','"T"'), ('notify.zalo_bot_recipients','[{"user_id":1,"chat_id":"c1"}]')`)
	oid := e.seedOrder("SM2612060013", 1)
	d := outbox.New(e.pool, slog.New(slog.NewTextHandler(io.Discard, nil)), e.svc.Notifiers()...)
	d.Tick = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { d.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(400 * time.Millisecond)
	ch, _, stop := e.svc.Hub.Subscribe(0)
	defer stop()
	start := time.Now()
	payload, _ := json.Marshal(map[string]any{"order_id": oid, "code": "SM2612060013", "total": 520000, "payment_method": "COD"})
	for _, c := range []string{"zalo_bot", "webpush", "sse"} {
		e.exec(`INSERT INTO outbox_events (event_type, channel, payload) VALUES ('order.created',$1,$2)`, c, payload)
	}
	select {
	case ev := <-ch:
		if ev.Name != "order.created" {
			t.Fatal(ev.Name)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("SSE không nhận được")
	}
	select {
	case b := <-e.hits.bodies:
		if !strings.Contains(b, "SM2612060013") {
			t.Fatalf("tin không chứa mã đơn: %s", b)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Zalo không nhận được")
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("quá 10s")
	}
	deadline := time.Now().Add(5 * time.Second)
	for e.one(`SELECT count(*) FROM outbox_events WHERE status='SENT'`) != 3 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if e.one(`SELECT count(*) FROM outbox_events WHERE status='SENT'`) != 3 {
		t.Fatal("cả 3 dòng phải SENT")
	}
}

// Zalo chỉ báo đơn mới: sự kiện khác (nhận CK, chốt ca, cảnh báo...) bị bỏ qua, không gọi API.
func TestZaloOnlyNewOrders(t *testing.T) {
	e := newEnv(t)
	oid := e.seedOrder("SM2612120004", 1)
	ctx := context.Background()
	e.exec(`INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token','"TOK"'), ('notify.zalo_bot_recipients','[{"user_id":1,"chat_id":"c1"}]')`)
	for _, typ := range []string{"payment.received", "shift.closed", "order.return", "ocr.quota", "einvoice.failed"} {
		if err := e.svc.Zalo.Send(ctx, outbox.Event{Type: typ, Payload: []byte(`{"order_code":"SM2612120004"}`)}); err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
	}
	if e.hits.n.Load() != 0 {
		t.Fatalf("sự kiện không phải đơn mới vẫn gọi Zalo: %d", e.hits.n.Load())
	}
	if err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612120004")); err != nil || e.hits.n.Load() != 1 {
		t.Fatalf("order.created: err=%v hits=%d", err, e.hits.n.Load())
	}
}

func paidEvent(oid int64, code string, status string) outbox.Event {
	p, _ := json.Marshal(map[string]any{"order_id": oid, "order_code": code, "payment_id": 1, "amount": 520000, "paid_amount": 520000, "total": 520000, "payment_status": status})
	return outbox.Event{ID: 2, Type: "payment.received", Payload: p}
}

func (e *env) zaloConfigured() {
	e.exec(`INSERT INTO settings (key,value) VALUES ('notify_zalo_bot_token','"TOK"'), ('notify.zalo_bot_recipients','[{"user_id":1,"chat_id":"c1"}]')`)
}

func (e *env) lastZaloText() string {
	var last string
	for len(e.hits.bodies) > 0 {
		var body map[string]string
		_ = json.Unmarshal([]byte(<-e.hits.bodies), &body)
		last = body["text"]
	}
	return last
}

// Nhánh 1: tiền về trong thời gian chờ -> tin đơn mới đọc trạng thái mới nhất, đúng 1 tin "ĐƠN MỚI – ĐÃ THANH TOÁN"; payment.received không gửi thêm.
func TestZaloPaidWithinWait(t *testing.T) {
	e := newEnv(t)
	oid := e.seedOrder("SM2612120101", 1)
	e.zaloConfigured()
	ctx := context.Background()
	e.exec(`INSERT INTO outbox_events (event_type, channel, payload, status) VALUES ('order.created','zalo_bot',$1::jsonb,'PENDING')`, fmt.Sprintf(`{"order_id":%d}`, oid))
	// tiền về khi tin đơn mới còn chờ: gộp, chưa gửi gì
	e.exec(`UPDATE orders SET payment_status='PAID', paid_amount=total WHERE id=$1`, oid)
	if err := e.svc.Zalo.Send(ctx, paidEvent(oid, "SM2612120101", "PAID")); err != nil || e.hits.n.Load() != 0 {
		t.Fatalf("paid khi đơn mới còn chờ phải gộp: err=%v hits=%d", err, e.hits.n.Load())
	}
	if err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612120101")); err != nil || e.hits.n.Load() != 1 {
		t.Fatalf("tin đơn mới: err=%v hits=%d", err, e.hits.n.Load())
	}
	if txt := e.lastZaloText(); !strings.Contains(txt, "ĐƠN MỚI – ĐÃ THANH TOÁN") || !strings.Contains(txt, "ĐÃ nhận") {
		t.Fatalf("text: %s", txt)
	}
	// worker retry + payment.received đến muộn: không gửi thêm
	_ = e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612120101"))
	_ = e.svc.Zalo.Send(ctx, paidEvent(oid, "SM2612120101", "PAID"))
	if e.hits.n.Load() != 1 {
		t.Fatalf("gửi trùng: %d", e.hits.n.Load())
	}
}

// Nhánh 2: quá thời gian chưa trả -> tin đơn mới "CHƯA nhận"; khi tiền về gửi thêm đúng 1 tin "ĐƠN ĐÃ THANH TOÁN"; PARTIAL không gửi.
func TestZaloPaidAfterWait(t *testing.T) {
	e := newEnv(t)
	oid := e.seedOrder("SM2612120102", 1)
	e.zaloConfigured()
	ctx := context.Background()
	if err := e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612120102")); err != nil || e.hits.n.Load() != 1 {
		t.Fatalf("tin đơn mới: err=%v hits=%d", err, e.hits.n.Load())
	}
	if txt := e.lastZaloText(); !strings.Contains(txt, "CHƯA nhận") || strings.Contains(txt, "ĐÃ THANH TOÁN") {
		t.Fatalf("text: %s", txt)
	}
	// trả một phần: không gửi
	if err := e.svc.Zalo.Send(ctx, paidEvent(oid, "SM2612120102", "PARTIAL")); err != nil || e.hits.n.Load() != 1 {
		t.Fatalf("PARTIAL: err=%v hits=%d", err, e.hits.n.Load())
	}
	e.exec(`UPDATE orders SET payment_status='PAID', paid_amount=total WHERE id=$1`, oid)
	if err := e.svc.Zalo.Send(ctx, paidEvent(oid, "SM2612120102", "PAID")); err != nil || e.hits.n.Load() != 2 {
		t.Fatalf("tin đã thanh toán: err=%v hits=%d", err, e.hits.n.Load())
	}
	if txt := e.lastZaloText(); !strings.Contains(txt, "ĐƠN ĐÃ THANH TOÁN SM2612120102") {
		t.Fatalf("text: %s", txt)
	}
	// retry / sự kiện trùng: không gửi lại
	_ = e.svc.Zalo.Send(ctx, paidEvent(oid, "SM2612120102", "PAID"))
	_ = e.svc.Zalo.Send(ctx, orderEvent(oid, "SM2612120102"))
	if e.hits.n.Load() != 2 {
		t.Fatalf("gửi trùng: %d", e.hits.n.Load())
	}
}

// Nhánh 3: COD/tại quầy gửi ngay như cũ, không có tin "đã thanh toán"; đơn mới đang PROCESSING thì payment.received phải thử lại.
func TestZaloCODAndRace(t *testing.T) {
	e := newEnv(t)
	oid := e.seedOrder("SM2612120103", 1)
	e.zaloConfigured()
	ctx := context.Background()
	p, _ := json.Marshal(map[string]any{"order_id": oid, "code": "SM2612120103", "total": 520000, "payment_method": "COD"})
	if err := e.svc.Zalo.Send(ctx, outbox.Event{ID: 3, Type: "order.created", Payload: p}); err != nil || e.hits.n.Load() != 1 {
		t.Fatalf("COD: err=%v hits=%d", err, e.hits.n.Load())
	}
	e2 := newEnv(t)
	oid2 := e2.seedOrder("SM2612120104", 1)
	e2.zaloConfigured()
	e2.exec(`UPDATE orders SET payment_status='PAID', paid_amount=total WHERE id=$1`, oid2)
	e2.exec(`INSERT INTO outbox_events (event_type, channel, payload, status) VALUES ('order.created','zalo_bot',$1::jsonb,'PROCESSING')`, fmt.Sprintf(`{"order_id":%d}`, oid2))
	if err := e2.svc.Zalo.Send(ctx, paidEvent(oid2, "SM2612120104", "PAID")); err == nil || errors.Is(err, outbox.ErrPermanent) {
		t.Fatalf("đơn mới đang gửi: phải lỗi tạm để retry, got %v", err)
	}
}
