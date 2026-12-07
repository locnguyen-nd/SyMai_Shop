package printing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const (
	maxCopies      = 3
	maxAttempts    = 4 // lần đầu + 3 lần thử lại (5s, 15s, 60s) rồi FAILED
	agentOnlineTTL = 2 * time.Minute
)

// Service là hàng đợi in + quản lý máy in/agent.
type Service struct {
	pool         *pgxpool.Pool
	ClaimWait    time.Duration // long-poll tối đa (mặc định 25s)
	PollInterval time.Duration // chu kỳ kiểm tra hàng đợi khi long-poll (mặc định 700ms)
	ClaimTimeout time.Duration // CLAIMED quá lâu không có kết quả -> về QUEUED (mặc định 60s)
}

// NewService tạo Service với mặc định theo spec.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, ClaimWait: 25 * time.Second, PollInterval: 700 * time.Millisecond, ClaimTimeout: 60 * time.Second}
}

// Printer là openapi Printer (+ ble_name, is_active).
type Printer struct {
	ID          int      `json:"id"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	PaperMM     int      `json:"paper_mm"`
	Host        *string  `json:"host"`
	Port        int      `json:"port"`
	AgentID     *int     `json:"agent_id"`
	AgentOnline *bool    `json:"agent_online"`
	BleName     *string  `json:"ble_name"`
	AutoPrint   []string `json:"auto_print"`
	IsDefault   bool     `json:"is_default"`
}

// PrinterInput là openapi PrinterInput; con trỏ để PATCH một phần.
type PrinterInput struct {
	Name      *string   `json:"name"`
	Kind      *string   `json:"kind"`
	PaperMM   *int      `json:"paper_mm"`
	Host      *string   `json:"host"`
	Port      *int      `json:"port"`
	AgentID   *int      `json:"agent_id"`
	BleName   *string   `json:"ble_name"`
	AutoPrint *[]string `json:"auto_print"`
	IsDefault *bool     `json:"is_default"`
}

// Job là openapi PrintJob.
type Job struct {
	ID        int64   `json:"id"`
	PrinterID int     `json:"printer_id"`
	DocType   string  `json:"doc_type"`
	Status    string  `json:"status"`
	Attempts  int     `json:"attempts"`
	Error     *string `json:"error"`
}

// Agent là Print Agent (không bao giờ trả token_hash).
type Agent struct {
	ID         int        `json:"id"`
	Name       string     `json:"name"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Online     bool       `json:"online"`
}

var (
	kinds    = map[string]bool{"NETWORK_AGENT": true, "BLUETOOTH_WEB": true, "BLUETOOTH_RAWBT": true, "BROWSER": true}
	docTypes = map[string]bool{"RECEIPT": true, "PACKING_SLIP": true, "SHELF_LABEL": true, "DAILY_REPORT": true}
)

func bad(field, msg string) error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

const printerCols = `p.id, p.name, p.kind::text, p.paper_mm, host(p.host), p.port, p.agent_id, p.ble_name, p.auto_print::text[], p.is_default,
	CASE WHEN p.kind = 'NETWORK_AGENT' THEN COALESCE(a.is_active AND a.last_seen_at > now() - make_interval(secs => $1), false) END`

func scanPrinter(row pgx.Row) (*Printer, error) {
	var p Printer
	var pm int16
	if err := row.Scan(&p.ID, &p.Name, &p.Kind, &pm, &p.Host, &p.Port, &p.AgentID, &p.BleName, &p.AutoPrint, &p.IsDefault, &p.AgentOnline); err != nil {
		return nil, err
	}
	p.PaperMM = int(pm)
	if p.AutoPrint == nil {
		p.AutoPrint = []string{}
	}
	return &p, nil
}

// ListPrinters trả máy in đang hoạt động.
func (s *Service) ListPrinters(ctx context.Context) ([]Printer, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+printerCols+` FROM printers p LEFT JOIN print_agents a ON a.id = p.agent_id
		WHERE p.is_active ORDER BY p.id`, agentOnlineTTL.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Printer{}
	for rows.Next() {
		p, err := scanPrinter(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (s *Service) getPrinter(ctx context.Context, q DB, id int) (*Printer, error) {
	p, err := scanPrinter(q.QueryRow(ctx, `SELECT `+printerCols+` FROM printers p LEFT JOIN print_agents a ON a.id = p.agent_id
		WHERE p.id = $2 AND p.is_active`, agentOnlineTTL.Seconds(), id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("printer not found")
	}
	return p, err
}

func normalize(p *Printer) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len([]rune(p.Name)) > 100 {
		return bad("name", "required, max 100 characters")
	}
	if !kinds[p.Kind] {
		return bad("kind", "must be NETWORK_AGENT, BLUETOOTH_WEB, BLUETOOTH_RAWBT or BROWSER")
	}
	if p.PaperMM != 58 && p.PaperMM != 80 {
		return bad("paper_mm", "must be 58 or 80")
	}
	if p.Port < 1 || p.Port > 65535 {
		return bad("port", "must be 1..65535")
	}
	if p.Host != nil {
		h := strings.TrimSpace(*p.Host)
		if h == "" {
			p.Host = nil
		} else {
			a, err := netip.ParseAddr(h)
			if err != nil {
				return bad("host", "must be an IP address")
			}
			s := a.String()
			p.Host = &s
		}
	}
	if p.Kind == "NETWORK_AGENT" {
		if p.Host == nil {
			return bad("host", "required for NETWORK_AGENT")
		}
		if p.AgentID == nil {
			return bad("agent_id", "required for NETWORK_AGENT")
		}
	}
	seen := map[string]bool{}
	ap := make([]string, 0, len(p.AutoPrint))
	for _, d := range p.AutoPrint {
		if !docTypes[d] {
			return bad("auto_print", "invalid doc type "+d)
		}
		if !seen[d] {
			seen[d] = true
			ap = append(ap, d)
		}
	}
	p.AutoPrint = ap
	return nil
}

func isFK(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}

func (s *Service) writePrinter(ctx context.Context, tx pgx.Tx, id int, p *Printer) (int, error) {
	if p.IsDefault {
		if _, err := tx.Exec(ctx, `UPDATE printers SET is_default = false WHERE is_default AND id <> $1`, id); err != nil {
			return 0, err
		}
	}
	var host any
	if p.Host != nil {
		host = *p.Host
	}
	var err error
	if id == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO printers (name, kind, paper_mm, host, port, agent_id, ble_name, auto_print, is_default)
			VALUES ($1, $2::printer_kind, $3, $4::text::inet, $5, $6, $7, $8::text[]::print_doc_type[], $9) RETURNING id`,
			p.Name, p.Kind, p.PaperMM, host, p.Port, p.AgentID, p.BleName, p.AutoPrint, p.IsDefault).Scan(&id)
	} else {
		_, err = tx.Exec(ctx, `UPDATE printers SET name=$2, kind=$3::printer_kind, paper_mm=$4, host=$5::text::inet, port=$6, agent_id=$7,
			ble_name=$8, auto_print=$9::text[]::print_doc_type[], is_default=$10 WHERE id=$1`,
			id, p.Name, p.Kind, p.PaperMM, host, p.Port, p.AgentID, p.BleName, p.AutoPrint, p.IsDefault)
	}
	if err != nil {
		if isFK(err) {
			return 0, bad("agent_id", "agent does not exist")
		}
		return 0, err
	}
	return id, nil
}

// SavePrinter tạo (id=0) hoặc cập nhật một phần máy in; is_default=true bỏ mặc định của máy khác.
func (s *Service) SavePrinter(ctx context.Context, id int, in PrinterInput) (*Printer, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	p := Printer{PaperMM: 80, Port: 9100, AutoPrint: []string{}}
	if id != 0 {
		// khóa dòng để PATCH đồng thời không ghi đè nhau
		if _, err := tx.Exec(ctx, `SELECT 1 FROM printers WHERE id=$1 AND is_active FOR UPDATE`, id); err != nil {
			return nil, err
		}
		cur, err := s.getPrinter(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		p = *cur
	} else if in.Name == nil || in.Kind == nil {
		return nil, bad("name", "name and kind are required")
	}
	if in.Name != nil {
		p.Name = *in.Name
	}
	if in.Kind != nil {
		p.Kind = *in.Kind
	}
	if in.PaperMM != nil {
		p.PaperMM = *in.PaperMM
	}
	if in.Host != nil {
		p.Host = in.Host
	}
	if in.Port != nil {
		p.Port = *in.Port
	}
	if in.AgentID != nil {
		p.AgentID = in.AgentID
	}
	if in.BleName != nil {
		p.BleName = in.BleName
	}
	if in.AutoPrint != nil {
		p.AutoPrint = *in.AutoPrint
	}
	if in.IsDefault != nil {
		p.IsDefault = *in.IsDefault
	}
	if err := normalize(&p); err != nil {
		return nil, err
	}
	newID, err := s.writePrinter(ctx, tx, id, &p)
	if err != nil {
		return nil, err
	}
	out, err := s.getPrinter(ctx, tx, newID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// DisablePrinter vô hiệu hóa máy in (is_active=false). Job đang chờ của máy đó bị hủy.
func (s *Service) DisablePrinter(ctx context.Context, id int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	tag, err := tx.Exec(ctx, `UPDATE printers SET is_active=false, is_default=false WHERE id=$1 AND is_active`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("printer not found")
	}
	if _, err := tx.Exec(ctx, `UPDATE print_jobs SET status='CANCELLED', error='printer disabled' WHERE printer_id=$1 AND status='QUEUED'`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CreateAgent tạo agent, trả token plaintext đúng một lần (DB chỉ giữ sha256).
func (s *Service) CreateAgent(ctx context.Context, name string) (int, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 100 {
		return 0, "", bad("name", "required, max 100 characters")
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return 0, "", err
	}
	token := "pa_" + hex.EncodeToString(buf)
	var id int
	if err := s.pool.QueryRow(ctx, `INSERT INTO print_agents (name, token_hash) VALUES ($1,$2) RETURNING id`, name, hashToken(token)).Scan(&id); err != nil {
		return 0, "", err
	}
	return id, token, nil
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}

// ListAgents liệt kê agent (để chọn khi thêm máy in).
func (s *Service) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, last_seen_at, is_active AND last_seen_at > now() - make_interval(secs => $1::float8)
		FROM print_agents WHERE is_active ORDER BY id`, agentOnlineTTL.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		var a Agent
		var online *bool
		if err := rows.Scan(&a.ID, &a.Name, &a.LastSeenAt, &online); err != nil {
			return nil, err
		}
		a.Online = online != nil && *online
		out = append(out, a)
	}
	return out, rows.Err()
}

// AuthAgent tra agent theo token (Bearer); không hợp lệ -> 401.
func (s *Service) AuthAgent(ctx context.Context, token string) (int, error) {
	var id int
	err := s.pool.QueryRow(ctx, `SELECT id FROM print_agents WHERE token_hash=$1 AND is_active`, hashToken(token)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, httpx.Unauthorized("invalid agent token")
	}
	return id, err
}

// CreateJobInput là tham số tạo job.
type CreateJobInput struct {
	PrinterID *int
	DocType   string
	RefID     int64
	Copies    int
	IdemKey   uuid.UUID
	UserID    int64
}

const jobCols = `id, printer_id, doc_type::text, status::text, attempts, error`

func scanJob(row pgx.Row) (*Job, error) {
	var j Job
	if err := row.Scan(&j.ID, &j.PrinterID, &j.DocType, &j.Status, &j.Attempts, &j.Error); err != nil {
		return nil, err
	}
	return &j, nil
}

// GetJob trả job theo id.
func (s *Service) GetJob(ctx context.Context, id int64) (*Job, error) {
	j, err := scanJob(s.pool.QueryRow(ctx, `SELECT `+jobCols+` FROM print_jobs WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.NotFound("print job not found")
	}
	return j, err
}

func (s *Service) resolvePrinter(ctx context.Context, id *int) (*Printer, error) {
	if id != nil {
		return s.getPrinter(ctx, s.pool, *id)
	}
	p, err := scanPrinter(s.pool.QueryRow(ctx, `SELECT `+printerCols+` FROM printers p LEFT JOIN print_agents a ON a.id = p.agent_id
		WHERE p.is_default AND p.is_active`, agentOnlineTTL.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, bad("printer_id", "chưa có máy in mặc định")
	}
	return p, err
}

func requireQueuePrinter(p *Printer) error {
	if p.Kind != "NETWORK_AGENT" {
		return bad("printer_id", "máy in này in trực tiếp từ thiết bị (Bluetooth/trình duyệt), không dùng hàng đợi")
	}
	return nil
}

// CreateJob render một lần, lưu payload bytea và xếp hàng. Cùng IdemKey trả lại đúng job cũ (không in 2 bản).
func (s *Service) CreateJob(ctx context.Context, in CreateJobInput) (*Job, error) {
	if !docTypes[in.DocType] {
		return nil, bad("doc_type", "invalid doc type")
	}
	if in.Copies == 0 {
		in.Copies = 1
	}
	if in.Copies < 1 || in.Copies > maxCopies {
		return nil, bad("copies", fmt.Sprintf("must be 1..%d", maxCopies))
	}
	if in.RefID <= 0 {
		return nil, bad("ref_id", "required")
	}
	if j, err := scanJob(s.pool.QueryRow(ctx, `SELECT `+jobCols+` FROM print_jobs WHERE idem_key=$1`, in.IdemKey)); err == nil {
		return j, nil // bấm đúp
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	p, err := s.resolvePrinter(ctx, in.PrinterID)
	if err != nil {
		return nil, err
	}
	if err := requireQueuePrinter(p); err != nil {
		return nil, err
	}
	img, err := RenderOrderDoc(ctx, s.pool, in.DocType, in.RefID, p.PaperMM)
	if err != nil {
		return nil, err
	}
	one := EscposRaster(img)
	payload := make([]byte, 0, len(one)*in.Copies)
	for i := 0; i < in.Copies; i++ {
		payload = append(payload, one...)
	}
	idem := in.IdemKey
	j, err := scanJob(s.pool.QueryRow(ctx, `INSERT INTO print_jobs (printer_id, doc_type, ref_type, ref_id, payload, idem_key, created_by)
		VALUES ($1, $2::print_doc_type, 'order', $3, $4, $5, $6)
		ON CONFLICT (idem_key) DO NOTHING RETURNING `+jobCols, p.ID, in.DocType, in.RefID, payload, idem, in.UserID))
	if errors.Is(err, pgx.ErrNoRows) { // request song song cùng key đã chèn trước
		return scanJob(s.pool.QueryRow(ctx, `SELECT `+jobCols+` FROM print_jobs WHERE idem_key=$1`, idem))
	}
	return j, err
}

// TestJob in trang thử cho máy in.
func (s *Service) TestJob(ctx context.Context, printerID int, userID int64) (*Job, error) {
	p, err := s.getPrinter(ctx, s.pool, printerID)
	if err != nil {
		return nil, err
	}
	if err := requireQueuePrinter(p); err != nil {
		return nil, err
	}
	shop, err := LoadShop(ctx, s.pool)
	if err != nil {
		return nil, err
	}
	img, err := RenderReceipt(SampleReceipt(time.Now()), shop, p.PaperMM)
	if err != nil {
		return nil, err
	}
	return scanJob(s.pool.QueryRow(ctx, `INSERT INTO print_jobs (printer_id, doc_type, ref_type, payload, created_by)
		VALUES ($1, 'RECEIPT', 'test', $2, $3) RETURNING `+jobCols, p.ID, EscposRaster(img), userID))
}

// AutoPrintPacking tạo job PACKING_SLIP cho mọi máy in có auto_print chứa PACKING_SLIP khi đơn web chuyển CONFIRMED.
// Gọi trong cùng transaction của đơn (q = pgx.Tx). Idempotent theo (máy in, đơn). Hook từ B-10 gọi hàm này.
func AutoPrintPacking(ctx context.Context, q DB, orderID int64) (int, error) {
	rows, err := q.Query(ctx, `SELECT id, paper_mm FROM printers
		WHERE is_active AND kind = 'NETWORK_AGENT' AND 'PACKING_SLIP' = ANY(auto_print) ORDER BY id`)
	if err != nil {
		return 0, err
	}
	type pr struct{ id, paper int }
	var ps []pr
	for rows.Next() {
		var x pr
		var pm int16
		if err := rows.Scan(&x.id, &pm); err != nil {
			rows.Close()
			return 0, err
		}
		x.paper = int(pm)
		ps = append(ps, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, p := range ps {
		img, err := RenderOrderDoc(ctx, q, "PACKING_SLIP", orderID, p.paper)
		if err != nil {
			return n, err
		}
		key := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("auto-print:PACKING_SLIP:%d:%d", p.id, orderID)))
		tag, err := q.Exec(ctx, `INSERT INTO print_jobs (printer_id, doc_type, ref_type, ref_id, payload, idem_key)
			VALUES ($1, 'PACKING_SLIP', 'order', $2, $3, $4) ON CONFLICT (idem_key) DO NOTHING`, p.id, orderID, EscposRaster(img), key)
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}

// RetryJob đưa job FAILED/CANCELLED/PRINTED (in lại) về QUEUED với payload cũ; job đang QUEUED/CLAIMED -> 409.
func (s *Service) RetryJob(ctx context.Context, id int64) (*Job, error) {
	j, err := scanJob(s.pool.QueryRow(ctx, `UPDATE print_jobs SET status='QUEUED', attempts=0, error=NULL, claimed_at=NULL, printed_at=NULL, available_at=now()
		WHERE id=$1 AND status IN ('FAILED','CANCELLED','PRINTED') RETURNING `+jobCols, id))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, gerr := s.GetJob(ctx, id); gerr != nil {
			return nil, gerr
		}
		return nil, httpx.Conflict(httpx.CodeConflict, "Job đang chờ in hoặc đang in", "job is already queued or being printed")
	}
	return j, err
}

// failSQL: lần thất bại thứ n (attempts) -> QUEUED sau 5s/15s/60s, vượt maxAttempts -> FAILED.
const failSet = `status = CASE WHEN attempts >= 4 THEN 'FAILED'::print_job_status ELSE 'QUEUED'::print_job_status END,
	available_at = now() + make_interval(secs => CASE attempts WHEN 1 THEN 5 WHEN 2 THEN 15 ELSE 60 END),
	claimed_at = NULL`

// Reap đưa job CLAIMED quá ClaimTimeout về QUEUED (hoặc FAILED khi hết lượt). Trả số job bị xử lý.
func (s *Service) Reap(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE print_jobs SET `+failSet+`, error = 'agent không báo kết quả đúng hạn'
		WHERE id IN (SELECT id FROM print_jobs WHERE status='CLAIMED' AND claimed_at < now() - make_interval(secs => $1::float8) FOR UPDATE SKIP LOCKED)`,
		s.ClaimTimeout.Seconds())
	return tag.RowsAffected(), err
}

// RunReaper chạy Reap định kỳ tới khi ctx kết thúc.
func (s *Service) RunReaper(ctx context.Context, every time.Duration, onErr func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.Reap(ctx); err != nil && ctx.Err() == nil && onErr != nil {
				onErr(err)
			}
		}
	}
}

// Claimed là job giao cho agent.
type Claimed struct {
	JobID   int64
	Host    string
	Port    int
	Payload []byte
}

func (s *Service) tryClaim(ctx context.Context, agentID int) (*Claimed, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var c Claimed
	err = tx.QueryRow(ctx, `SELECT j.id, host(p.host), p.port, j.payload
		FROM print_jobs j JOIN printers p ON p.id = j.printer_id
		WHERE p.agent_id = $1 AND p.is_active AND j.status = 'QUEUED' AND j.available_at <= now()
		ORDER BY j.id FOR UPDATE OF j SKIP LOCKED LIMIT 1`, agentID).Scan(&c.JobID, &c.Host, &c.Port, &c.Payload)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE print_jobs SET status='CLAIMED', claimed_at=now(), attempts=attempts+1, error=NULL WHERE id=$1`, c.JobID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &c, nil
}

// Heartbeat cập nhật last_seen_at của agent.
func (s *Service) Heartbeat(ctx context.Context, agentID int) error {
	_, err := s.pool.Exec(ctx, `UPDATE print_agents SET last_seen_at = now() WHERE id=$1`, agentID)
	return err
}

// Claim long-poll tới ClaimWait; nil nghĩa là không có job (204).
func (s *Service) Claim(ctx context.Context, agentID int) (*Claimed, error) {
	deadline := time.Now().Add(s.ClaimWait)
	for {
		if err := s.Heartbeat(ctx, agentID); err != nil {
			return nil, err
		}
		if _, err := s.Reap(ctx); err != nil {
			return nil, err
		}
		c, err := s.tryClaim(ctx, agentID)
		if err != nil || c != nil {
			return c, err
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			return nil, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil
		case <-time.After(min(wait, s.PollInterval)):
		}
	}
}

// ReportResult ghi kết quả của agent. ok -> PRINTED; lỗi -> thử lại theo backoff hoặc FAILED. Lặp lại an toàn.
func (s *Service) ReportResult(ctx context.Context, agentID int, jobID int64, ok bool, errMsg string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var status string
	err = tx.QueryRow(ctx, `SELECT j.status::text FROM print_jobs j JOIN printers p ON p.id = j.printer_id
		WHERE j.id=$1 AND p.agent_id=$2 FOR UPDATE OF j`, jobID, agentID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.NotFound("print job not found")
	}
	if err != nil {
		return err
	}
	errMsg = strings.TrimSpace(errMsg)
	if len([]rune(errMsg)) > 500 {
		errMsg = string([]rune(errMsg)[:500])
	}
	switch {
	case status == "PRINTED" || status == "FAILED" || status == "CANCELLED":
		// đã kết thúc: trả 204 để agent không lặp
	case ok:
		_, err = tx.Exec(ctx, `UPDATE print_jobs SET status='PRINTED', printed_at=now(), error=NULL WHERE id=$1`, jobID)
	case status == "CLAIMED":
		if errMsg == "" {
			errMsg = "máy in báo lỗi"
		}
		_, err = tx.Exec(ctx, `UPDATE print_jobs SET `+failSet+`, error=$2 WHERE id=$1`, jobID, errMsg)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
