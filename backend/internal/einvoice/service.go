package einvoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ConfigCacheTTL là thời gian cache cấu hình cho hook trong request bán hàng (0 = không cache, dùng cho test).
// Khi hóa đơn đang tắt, hook không phát sinh thêm truy vấn nào trong TX của đơn.
var ConfigCacheTTL = 5 * time.Second

// Service là lõi HĐĐT: hàng đợi einvoices, worker, đối soát.
type Service struct {
	pool    *pgxpool.Pool
	Log     *slog.Logger
	Factory ProviderFactory
	Now     func() time.Time

	cfgMu  sync.Mutex
	cfg    Config
	cfgExp time.Time
}

// hookConfig đọc cấu hình có cache ngắn. Khi cache hết hạn, đọc bằng chính TX của đơn (trong savepoint):
// TUYỆT ĐỐI không lấy kết nối thứ hai từ pool trong lúc TX đang giữ một kết nối (nhiều đơn đồng thời sẽ cạn pool và treo).
func (s *Service) hookConfig(ctx context.Context, tx pgx.Tx) (Config, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if ConfigCacheTTL > 0 && s.Now().Before(s.cfgExp) {
		return s.cfg, nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return Config{}, err
	}
	c, err := LoadConfig(ctx, sp)
	if err != nil {
		_ = sp.Rollback(ctx)
		return Config{}, err
	}
	if err := sp.Commit(ctx); err != nil {
		return Config{}, err
	}
	s.cfg, s.cfgExp = c, s.Now().Add(ConfigCacheTTL)
	return c, nil
}

// NewService tạo Service dùng nhà cung cấp theo cấu hình.
func NewService(pool *pgxpool.Pool, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, Log: log, Factory: DefaultFactory(), Now: time.Now}
}

// Pool trả pool (cho handler/test).
func (s *Service) Pool() *pgxpool.Pool { return s.pool }

// Backoff lỗi tạm thời; quá số lần -> FAILED.
var Backoff = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// MaxAttempts là số lần thử tối đa cho lỗi tạm thời.
const MaxAttempts = 12

// maxPolls: số lần hỏi kết quả tối đa (đủ vài giờ) trước khi chuyển NEEDS_ACTION.
const maxPolls = 60

func backoff(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	if n > len(Backoff) {
		return Backoff[len(Backoff)-1]
	}
	return Backoff[n-1]
}

// EnqueueIssue thêm bản ghi ISSUE cho đơn theo chế độ cấu hình. Chạy được trong TX của đơn: mọi lỗi được nuốt
// trong savepoint để KHÔNG làm hỏng đơn. wanted: khách/thu ngân yêu cầu; buyer: người mua (nil = lấy từ orders.einvoice_buyer).
func (s *Service) EnqueueIssue(ctx context.Context, tx pgx.Tx, orderID int64, wanted bool, buyer *Buyer, by *int64) (created bool, err error) {
	cfg, cerr := s.hookConfig(ctx, tx)
	if cerr != nil {
		s.Log.Warn("einvoice config load failed", "err", cerr)
		return false, nil
	}
	if !cfg.Active() || (cfg.Mode == ModeOnRequest && !wanted) {
		return false, nil // đường nhanh: không chạm DB
	}
	sp, err := tx.Begin(ctx) // savepoint
	if err != nil {
		return false, err
	}
	defer func() {
		if err != nil {
			_ = sp.Rollback(ctx)
			s.Log.Warn("einvoice enqueue failed", "order_id", orderID, "err", err)
			created, err = false, nil
		}
	}()
	created, err = s.enqueueIssue(ctx, sp, cfg, orderID, wanted, buyer, by, false)
	if err != nil {
		return false, err
	}
	return created, sp.Commit(ctx)
}

// enqueueIssue là phần lõi; force=true bỏ qua kiểm tra chế độ (yêu cầu thủ công qua API).
func (s *Service) enqueueIssue(ctx context.Context, q querier, cfg Config, orderID int64, wanted bool, buyer *Buyer, by *int64, force bool) (bool, error) {
	if !force {
		if !cfg.Active() || (cfg.Mode == ModeOnRequest && !wanted) {
			return false, nil
		}
	}
	var code string
	var total int64
	var buyerRaw []byte
	if err := q.QueryRow(ctx, `SELECT code, total, einvoice_buyer FROM orders WHERE id=$1`, orderID).Scan(&code, &total, &buyerRaw); err != nil {
		return false, err
	}
	if total <= 0 {
		return false, nil
	}
	b := Buyer{}
	if buyer != nil {
		b = *buyer
	} else if len(buyerRaw) > 0 {
		_ = json.Unmarshal(buyerRaw, &b)
	}
	bj, _ := json.Marshal(b)
	tag, err := q.Exec(ctx, `
		INSERT INTO einvoices (order_id, kind, status, provider, reference_code, total_amount, buyer, created_by)
		VALUES ($1,'ISSUE','PENDING',$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
		orderID, cfg.ProviderName, code, total, bj, by)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// EnqueueReplace thêm bản ghi REPLACE (hoặc ADJUST khi trả toàn bộ) sau khi trả hàng / sửa người mua.
// Nếu đã có bản ghi chờ xử lý thì giữ nguyên (dựng lại theo trạng thái mới nhất lúc gửi). Chạy trong savepoint, nuốt lỗi.
func (s *Service) EnqueueReplace(ctx context.Context, tx pgx.Tx, orderID, returnID int64, full bool, by *int64) (err error) {
	if c, cerr := s.hookConfig(ctx, tx); cerr != nil || !c.Enabled {
		return nil // cờ tắt: không chạm DB
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = sp.Rollback(ctx)
			s.Log.Warn("einvoice enqueue replace failed", "order_id", orderID, "err", err)
			err = nil
		}
	}()
	cfg, err := LoadConfig(ctx, sp)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return nil
	}
	kind := KindReplace
	if full {
		kind = KindAdjust
	}
	if _, err = s.insertFollowUp(ctx, sp, cfg, orderID, &returnID, kind, nil, "", by); err != nil {
		return err
	}
	return sp.Commit(ctx)
}

// insertFollowUp tạo REPLACE/ADJUST nếu đơn đã có ISSUE (khác CANCELLED/SKIPPED) và chưa có bản ghi chờ cùng loại.
func (s *Service) insertFollowUp(ctx context.Context, q querier, cfg Config, orderID int64, returnID *int64, kind string, buyer *Buyer, reason string, by *int64) (int64, error) {
	var parent int64
	var parentRef string
	err := q.QueryRow(ctx, `
		SELECT id, reference_code FROM einvoices
		 WHERE order_id=$1 AND status NOT IN ('CANCELLED','SKIPPED','FAILED') AND (kind='ISSUE' OR kind='REPLACE')
		 ORDER BY id DESC LIMIT 1`, orderID).Scan(&parent, &parentRef)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil // chưa có hóa đơn: bản ISSUE sẽ dựng theo dữ liệu mới nhất
	}
	if err != nil {
		return 0, err
	}
	var pending int64
	err = q.QueryRow(ctx, `SELECT id FROM einvoices WHERE order_id=$1 AND kind IN ('REPLACE','ADJUST') AND status IN ('PENDING')
		ORDER BY id LIMIT 1`, orderID).Scan(&pending)
	if err == nil {
		if buyer != nil { // sửa người mua trên bản đang chờ
			bj, _ := json.Marshal(buyer)
			_, err = q.Exec(ctx, `UPDATE einvoices SET buyer=$2, updated_at=now() WHERE id=$1`, pending, bj)
		}
		return pending, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	var n int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM einvoices WHERE order_id=$1 AND kind=$2`, orderID, kind).Scan(&n); err != nil {
		return 0, err
	}
	suffix := "-R"
	if kind == KindAdjust {
		suffix = "-DC"
	}
	var code string
	var buyerRaw []byte
	if err := q.QueryRow(ctx, `SELECT o.code, COALESCE(e.buyer, '{}'::jsonb) FROM orders o JOIN einvoices e ON e.id=$2 WHERE o.id=$1`, orderID, parent).Scan(&code, &buyerRaw); err != nil {
		return 0, err
	}
	if buyer != nil {
		buyerRaw, _ = json.Marshal(buyer)
	}
	var id int64
	err = q.QueryRow(ctx, `
		INSERT INTO einvoices (order_id, return_id, parent_id, kind, status, provider, reference_code, total_amount, buyer, reason, created_by)
		VALUES ($1,$2,$3,$4,'PENDING',$5,$6,0,$7,NULLIF($8,''),$9) RETURNING id`,
		orderID, returnID, parent, kind, cfg.ProviderName, fmt.Sprintf("%s%s%d", code, suffix, n+1), buyerRaw, reason, by).Scan(&id)
	return id, err
}

// ---------------------------------------------------------------- worker

// ProcessDue xử lý tối đa limit bản ghi đến hạn; trả số bản ghi đã xử lý.
func (s *Service) ProcessDue(ctx context.Context, limit int) (int, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE einvoices SET next_attempt_at = now() + interval '2 minutes'
		 WHERE id IN (SELECT id FROM einvoices WHERE status IN ('PENDING','SUBMITTED') AND next_attempt_at <= now()
		               ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED)
		RETURNING id`, limit)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.processOne(ctx, id); err != nil && ctx.Err() == nil {
			s.Log.Warn("einvoice process failed", "id", id, "err", err)
		}
	}
	return len(ids), nil
}

type invRow struct {
	ID, OrderID             int64
	Kind, Status, Ref, Prov string
	Tracking, Stage         string
	ParentRef               string
	Attempts                int
	Buyer                   Buyer
	ReturnFull              bool
}

func (s *Service) load(ctx context.Context, id int64) (*invRow, error) {
	r := &invRow{}
	var buyer, state []byte
	var tracking, parentRef *string
	err := s.pool.QueryRow(ctx, `
		SELECT e.id, e.order_id, e.kind::text, e.status::text, e.reference_code, e.provider, e.tracking_code, e.provider_state,
		       e.attempts, e.buyer, p.reference_code
		  FROM einvoices e LEFT JOIN einvoices p ON p.id = e.parent_id WHERE e.id=$1`, id).
		Scan(&r.ID, &r.OrderID, &r.Kind, &r.Status, &r.Ref, &r.Prov, &tracking, &state, &r.Attempts, &buyer, &parentRef)
	if err != nil {
		return nil, err
	}
	if tracking != nil {
		r.Tracking = *tracking
	}
	if parentRef != nil {
		r.ParentRef = *parentRef
	}
	_ = json.Unmarshal(buyer, &r.Buyer)
	var h Handle
	_ = json.Unmarshal(state, &h)
	r.Stage = h.Stage
	return r, nil
}

func (s *Service) processOne(ctx context.Context, id int64) error {
	r, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if r.Status != StatusPending && r.Status != StatusSubmitted {
		return nil
	}
	cfg, err := LoadConfig(ctx, s.pool)
	if err != nil {
		return err
	}
	if !cfg.Enabled { // cờ tắt: để nguyên hàng đợi
		return s.delay(ctx, id, 10*time.Minute)
	}
	prov := s.Factory(cfg)
	if r.Kind != KindIssue {
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT status = 'ISSUED' FROM einvoices WHERE reference_code = $1`, r.ParentRef).Scan(&ok); err != nil {
			return err
		}
		if !ok { // hóa đơn gốc chưa phát hành xong
			return s.delay(ctx, id, time.Minute)
		}
	}
	if r.Status == StatusPending {
		return s.submit(ctx, r, prov)
	}
	return s.poll(ctx, r, prov)
}

func (s *Service) delay(ctx context.Context, id int64, d time.Duration) error {
	_, err := s.pool.Exec(ctx, `UPDATE einvoices SET next_attempt_at = now() + $2::interval WHERE id=$1`, id, fmt.Sprintf("%d seconds", int(d.Seconds())))
	return err
}

func (s *Service) buildReq(ctx context.Context, r *invRow) (SubmitReq, int64, error) {
	if r.Kind == KindAdjust { // trả toàn bộ: điều chỉnh giảm theo toàn bộ dòng của đơn gốc
		full, err := loadFullLines(ctx, s.pool, r.OrderID)
		if err != nil {
			return SubmitReq{}, 0, err
		}
		pm, err := paymentMethod(ctx, s.pool, r.OrderID)
		if err != nil {
			return SubmitReq{}, 0, err
		}
		return SubmitReq{Kind: r.Kind, Reference: r.Ref, OriginalRef: r.ParentRef, Buyer: r.Buyer, AdjustType: "decrease",
			Lines: full.Lines, Total: full.Total, PaymentMethod: pm}, full.Total, nil
	}
	d, err := loadOrderData(ctx, s.pool, r.OrderID)
	if err != nil {
		return SubmitReq{}, 0, err
	}
	want := d.Total - d.ReturnedTotal
	if want < 0 {
		want = 0
	}
	return SubmitReq{Kind: r.Kind, Reference: r.Ref, OriginalRef: r.ParentRef, Buyer: r.Buyer, Lines: d.Lines,
		PaymentMethod: d.PaymentMethod, Total: sumLines(d.Lines)}, want, nil
}

func (s *Service) submit(ctx context.Context, r *invRow, prov Provider) error {
	req, want, err := s.buildReq(ctx, r)
	if err != nil {
		return s.needsAction(ctx, r, "AMOUNT_MISMATCH", err.Error())
	}
	if req.Total != want || len(req.Lines) == 0 {
		return s.needsAction(ctx, r, "AMOUNT_MISMATCH", fmt.Sprintf("tổng dòng %d khác tổng đơn %d", req.Total, want))
	}
	h, err := prov.Submit(ctx, req)
	if errors.Is(err, ErrDuplicate) {
		// đã gửi trước đó (mất phản hồi): tra theo reference_code
		res, lerr := prov.Lookup(ctx, r.Ref)
		if lerr != nil {
			return s.transient(ctx, r, lerr)
		}
		if res.Done && !res.Failed {
			return s.finish(ctx, r, res, req.Total)
		}
		return s.markSubmitted(ctx, r, Handle{}, req.Total)
	}
	if err != nil {
		var pe *ProviderError
		if errors.As(err, &pe) && pe.Permanent {
			return s.needsAction(ctx, r, pe.Code, pe.Message)
		}
		return s.transient(ctx, r, err)
	}
	return s.markSubmitted(ctx, r, h, req.Total)
}

func (s *Service) markSubmitted(ctx context.Context, r *invRow, h Handle, total int64) error {
	st, _ := json.Marshal(h)
	_, err := s.pool.Exec(ctx, `
		UPDATE einvoices SET status='SUBMITTED', tracking_code=NULLIF($2,''), provider_state=$3, total_amount=$4, attempts=0,
		       next_attempt_at = now() + interval '3 seconds', last_error=NULL, last_error_code=NULL, updated_at=now() WHERE id=$1`,
		r.ID, h.Tracking, st, total)
	return err
}

func (s *Service) poll(ctx context.Context, r *invRow, prov Provider) error {
	var res Result
	var err error
	h := Handle{Stage: r.Stage, Tracking: r.Tracking}
	if r.Tracking == "" {
		res, err = prov.Lookup(ctx, r.Ref)
	} else {
		res, err = prov.Check(ctx, &h, SubmitReq{Kind: r.Kind, Reference: r.Ref})
	}
	if err != nil {
		var pe *ProviderError
		if errors.As(err, &pe) && pe.Permanent {
			return s.needsAction(ctx, r, pe.Code, pe.Message)
		}
		return s.transient(ctx, r, err)
	}
	if !res.Done {
		if r.Attempts+1 >= maxPolls {
			return s.needsAction(ctx, r, "TIMEOUT", "quá thời gian chờ nhà cung cấp phát hành")
		}
		st, _ := json.Marshal(h)
		wait := 5 * time.Second
		if r.Attempts > 6 {
			wait = time.Minute
		}
		_, err := s.pool.Exec(ctx, `UPDATE einvoices SET attempts=attempts+1, tracking_code=NULLIF($2,''), provider_state=$3,
			next_attempt_at = now() + $4::interval, updated_at=now() WHERE id=$1`, r.ID, h.Tracking, st, fmt.Sprintf("%d seconds", int(wait.Seconds())))
		return err
	}
	if res.Failed {
		return s.needsAction(ctx, r, res.Code, res.Message)
	}
	return s.finish(ctx, r, res, 0)
}

func (s *Service) finish(ctx context.Context, r *invRow, res Result, total int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE einvoices SET status='ISSUED', invoice_no=$2, series=NULLIF($3,''), lookup_url=NULLIF($4,''), pdf_url=NULLIF($5,''),
		       xml_url=NULLIF($6,''), issued_at=now(), last_error=NULL, last_error_code=NULL, attempts=0,
		       total_amount = CASE WHEN $7 > 0 THEN $7 ELSE total_amount END, updated_at=now() WHERE id=$1`,
		r.ID, res.InvoiceNo, res.Series, res.LookupURL, res.PDFURL, res.XMLURL, total)
	return err
}

func (s *Service) transient(ctx context.Context, r *invRow, cause error) error {
	n := r.Attempts + 1
	if n >= MaxAttempts {
		return s.setFailed(ctx, r, StatusFailed, CodeNetwork, cause.Error())
	}
	_, err := s.pool.Exec(ctx, `UPDATE einvoices SET attempts=$2, last_error=$3, last_error_code=$4,
		next_attempt_at = now() + $5::interval, updated_at=now() WHERE id=$1`,
		r.ID, n, cause.Error(), CodeNetwork, fmt.Sprintf("%d seconds", int(backoff(n).Seconds())))
	return err
}

func (s *Service) needsAction(ctx context.Context, r *invRow, code, msg string) error {
	return s.setFailed(ctx, r, StatusNeedsAction, code, msg)
}

// setFailed đặt trạng thái lỗi và báo OWNER (gộp theo ngày: tối đa 1 tin einvoice.failed/ngày).
func (s *Service) setFailed(ctx context.Context, r *invRow, status, code, msg string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `UPDATE einvoices SET status=$2::einvoice_status, last_error=$3, last_error_code=$4, updated_at=now() WHERE id=$1`,
		r.ID, status, msg, code); err != nil {
		return err
	}
	if err := notifyOwnerOncePerDay(ctx, tx, "einvoice.failed", map[string]any{"code": r.Ref, "error": code}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func notifyOwnerOncePerDay(ctx context.Context, tx pgx.Tx, event string, payload map[string]any) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM outbox_events WHERE event_type=$1
		AND (created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date = (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::date)`, event).Scan(&exists); err != nil || exists {
		return err
	}
	b, _ := json.Marshal(payload)
	for _, ch := range []string{"zalo_bot", "webpush"} {
		if _, err := tx.Exec(ctx, `INSERT INTO outbox_events (event_type, channel, payload) VALUES ($1,$2,$3)`, event, ch, b); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------- đối soát & hạn mức

// Reconcile tạo hóa đơn cho đơn COMPLETED chưa có (theo chế độ), từ einvoice_start_date. Trả số bản ghi tạo.
func (s *Service) Reconcile(ctx context.Context) (int, error) {
	cfg, err := LoadConfig(ctx, s.pool)
	if err != nil || !cfg.Active() {
		return 0, err
	}
	start := cfg.StartDate
	if start == "" {
		return 0, nil // chưa đặt ngày bắt đầu: không bù để tránh xuất hàng loạt đơn cũ
	}
	cond := ""
	if cfg.Mode == ModeOnRequest {
		cond = " AND o.einvoice_wanted"
	}
	rows, err := s.pool.Query(ctx, `
		SELECT o.id FROM orders o
		 WHERE o.status = 'COMPLETED' AND o.total > 0
		   AND (o.completed_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date >= $1::date`+cond+`
		   AND NOT EXISTS (SELECT 1 FROM einvoices e WHERE e.order_id = o.id AND e.kind='ISSUE')
		 ORDER BY o.id LIMIT 500`, start)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	n := 0
	for _, id := range ids {
		ok, err := s.enqueueIssue(ctx, s.pool, cfg, id, true, nil, nil, false)
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	return n, nil
}

// CheckQuota cảnh báo OWNER khi còn dưới 100 hóa đơn.
func (s *Service) CheckQuota(ctx context.Context) error {
	cfg, err := LoadConfig(ctx, s.pool)
	if err != nil || !cfg.Active() {
		return err
	}
	q, err := s.Factory(cfg).Quota(ctx)
	if err != nil || q < 0 || q >= 100 {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := notifyOwnerOncePerDay(ctx, tx, "einvoice.quota_low", map[string]any{"remaining": q}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Run chạy worker: xử lý hàng đợi mỗi 3 giây, đối soát 23:30 và kiểm hạn mức 07:00 (giờ VN).
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	var lastRecon, lastQuota string
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if _, err := s.ProcessDue(ctx, 10); err != nil && ctx.Err() == nil {
			s.Log.Warn("einvoice worker failed", "err", err)
		}
		now := s.Now().In(vn)
		day := now.Format("2006-01-02")
		if now.Hour() == 23 && now.Minute() >= 30 && lastRecon != day {
			lastRecon = day
			if n, err := s.Reconcile(ctx); err != nil {
				s.Log.Warn("einvoice reconcile failed", "err", err)
			} else if n > 0 {
				s.Log.Info("einvoice reconcile enqueued", "orders", n)
			}
		}
		if now.Hour() == 7 && lastQuota != day {
			lastQuota = day
			if err := s.CheckQuota(ctx); err != nil {
				s.Log.Warn("einvoice quota check failed", "err", err)
			}
		}
	}
}
