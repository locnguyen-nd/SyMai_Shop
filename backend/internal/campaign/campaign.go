// Package campaign: khung chương trình khuyến mại may rủi dùng chung (P-03).
// Hiện hiện thực chương trình B "Quay lấy số" (NUMBER); bảng campaign_spins đã tạo sẵn cho A "Vòng quay" (WHEEL).
// Admin ở /admin/campaigns*, /admin/prizes*; công khai ở /store/campaigns* (Turnstile + rate limit như storefront).
package campaign

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/symaishop/symaishop/internal/platform/auth"
	"github.com/symaishop/symaishop/internal/platform/httpx"
	"github.com/symaishop/symaishop/internal/platform/idempotency"
	"github.com/symaishop/symaishop/internal/store"
)

// Mã lỗi nghiệp vụ (mục 13 hợp đồng).
const (
	CodeNotActive        = "CAMPAIGN_NOT_ACTIVE"
	CodeNumbersExhausted = "NUMBERS_EXHAUSTED"
	CodeInvalid          = "CAMPAIGN_INVALID"
	CodeAlreadyAnnounced = "ALREADY_ANNOUNCED"
	CodeNumberNotIssued  = "NUMBER_NOT_ISSUED"
	CodePrizeExpired     = "PRIZE_EXPIRED"
	CodePrizeInUse       = "PRIZE_IN_USE"
)

// Giới hạn cứng.
const (
	maxRange    = 1_000_000 // số phần tử tối đa của dải số
	maxAttempts = 50        // số lần thử cấp số khi trùng UNIQUE
)

// Trạng thái/loại dùng trong code.
const (
	KindWheel  = "WHEEL"
	KindNumber = "NUMBER"

	StatusDraft  = "DRAFT"
	StatusActive = "ACTIVE"
	StatusPaused = "PAUSED"
	StatusEnded  = "ENDED"

	StatePending   = "PENDING_PICKUP"
	StateWon       = "WON"
	StateFulfilled = "FULFILLED"
	StateExpired   = "EXPIRED"
	StateVoid      = "VOID"
)

// Guard là phần của storefront mà campaign dùng lại: Turnstile + CORS (store.Service thỏa interface này).
type Guard interface {
	VerifyTurnstile(ctx context.Context, token, ip string) error
	CORS(next http.Handler) http.Handler
}

// Config là cấu hình runtime.
type Config struct {
	PublicBaseURL string        // R2_PUBLIC_BASE_URL (ảnh)
	IPLimit       int           // số lượt / IP / IPWindow cho take-number và my-prize (mặc định 5)
	IPWindow      time.Duration // mặc định 10 phút
	PhoneDayLimit int           // số lượt / SĐT / 24h (mặc định 10)
}

// ConfigFromEnv đọc cấu hình từ biến môi trường.
func ConfigFromEnv(getenv func(string) string) Config {
	return Config{PublicBaseURL: strings.TrimRight(getenv("R2_PUBLIC_BASE_URL"), "/")}
}

// Service truy cập DB.
type Service struct {
	pool  *pgxpool.Pool
	log   *slog.Logger
	cfg   Config
	guard Guard
	lim   *store.Limiter
	Now   func() time.Time
	rnd   func(n int64) (int64, error) // CSPRNG: [0,n); test thay được

	promoExcl atomic.Bool // đã thấy cột products.promo_excluded
}

// NewService tạo Service. guard nil: không verify Turnstile, không CORS (chỉ test).
func NewService(pool *pgxpool.Pool, log *slog.Logger, cfg Config, guard Guard) *Service {
	if cfg.IPLimit <= 0 {
		cfg.IPLimit = 5
	}
	if cfg.IPWindow <= 0 {
		cfg.IPWindow = 10 * time.Minute
	}
	if cfg.PhoneDayLimit <= 0 {
		cfg.PhoneDayLimit = 10
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, log: log, cfg: cfg, guard: guard, lim: store.NewLimiter(), Now: time.Now, rnd: cryptoRand}
}

// Mount gắn route admin + store.
func Mount(r chi.Router, svc *Service, tm *auth.TokenManager, idem *idempotency.Store) {
	cors := func(next http.Handler) http.Handler { return next }
	if svc.guard != nil {
		cors = svc.guard.CORS
	}
	r.With(cors).Get("/store/campaigns/active", httpx.Handle(svc.handleActive))
	r.With(cors).Post("/store/campaigns/{id}/take-number", httpx.Handle(svc.handleTakeNumber))
	r.With(cors).Get("/store/campaigns/{id}/my-prize", httpx.Handle(svc.handleMyPrize))
	r.With(cors).Get("/store/campaigns/{id}/winners", httpx.Handle(svc.handleWinners))
	r.With(cors).Post("/store/campaigns/{id}/check", httpx.Handle(svc.handleWheelCheck))
	r.With(cors, idem.Middleware("campaign.spin")).Post("/store/campaigns/{id}/spin", httpx.Handle(svc.handleWheelSpin))

	r.Group(func(g chi.Router) {
		g.Use(auth.Authenticate(tm))
		both := auth.RequireRole(auth.RoleOwner, auth.RoleStaff)
		owner := auth.RequireRole(auth.RoleOwner)
		g.With(both).Get("/admin/campaigns", httpx.Handle(svc.hList))
		g.With(both).Get("/admin/campaigns/overview", httpx.Handle(svc.hOverview))
		g.With(both).Get("/admin/campaigns/unified", httpx.Handle(svc.hUnified))
		g.With(owner).Post("/admin/campaigns", httpx.Handle(svc.hCreate))
		g.With(both).Get("/admin/campaigns/{id}", httpx.Handle(svc.hGet))
		g.With(owner).Patch("/admin/campaigns/{id}", httpx.Handle(svc.hPatch))
		g.With(owner).Post("/admin/campaigns/{id}/activate", httpx.Handle(svc.hActivate))
		g.With(owner).Post("/admin/campaigns/{id}/pause", httpx.Handle(svc.hPause))
		g.With(owner).Post("/admin/campaigns/{id}/end", httpx.Handle(svc.hEnd))
		g.With(owner).Put("/admin/campaigns/{id}/prizes", httpx.Handle(svc.hPutPrizes))
		g.With(both).Get("/admin/campaigns/{id}/stats", httpx.Handle(svc.hStats))
		g.With(both).Get("/admin/campaigns/{id}/spins", httpx.Handle(svc.hSpins))
		g.With(both).Get("/admin/campaigns/{id}/numbers", httpx.Handle(svc.hNumbers))
		g.With(owner).Get("/admin/campaigns/{id}/numbers.csv", httpx.Handle(svc.hNumbersCSV))
		g.With(owner).Post("/admin/campaigns/{id}/announce", httpx.Handle(svc.hAnnounce))
		g.With(both).Post("/admin/prizes/lookup", httpx.Handle(svc.hLookup))
		g.With(both).Post("/admin/prizes/{kind}/{id}/fulfill", httpx.Handle(svc.hFulfill))
		g.With(both).Post("/admin/prizes/{kind}/{id}/void", httpx.Handle(svc.hVoid))
	})
}

// ---------------------------------------------------------------- helpers chung

func bad(field, msg string) *httpx.Error {
	return httpx.Validation(httpx.FieldError{Field: field, Message: msg})
}

func conflict(code, title, detail string) *httpx.Error {
	return httpx.Conflict(code, title, detail)
}

func tooMany(detail string) *httpx.Error {
	return httpx.New(http.StatusTooManyRequests, httpx.CodeRateLimited, "Quá nhiều yêu cầu", detail)
}

func principal(r *http.Request) (auth.Principal, error) {
	p, ok := auth.FromContext(r.Context())
	if !ok {
		return p, httpx.Unauthorized("authentication required")
	}
	return p, nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.NotFound("invalid id")
	}
	return id, nil
}

func reqIP(r *http.Request) any {
	if a, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return a.Addr().String()
	}
	return nil
}

func (s *Service) withTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func audit(ctx context.Context, tx pgx.Tx, r *http.Request, uid int64, action, entity string, entityID int64, after any) error {
	b, _ := json.Marshal(after)
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs (user_id, action, entity_type, entity_id, after, ip) VALUES ($1,$2,$3,$4,$5::jsonb,$6::inet)`,
		uid, action, entity, entityID, string(b), reqIP(r))
	return err
}

func (s *Service) mediaURL(key *string) *string {
	if key == nil || *key == "" {
		return nil
	}
	u := s.cfg.PublicBaseURL + "/" + *key
	return &u
}

func cryptoRand(n int64) (int64, error) {
	if n <= 0 {
		return 0, fmt.Errorf("campaign: rand range %d", n)
	}
	v, err := rand.Int(rand.Reader, big.NewInt(n))
	if err != nil {
		return 0, err
	}
	return v.Int64(), nil
}

// ---------------------------------------------------------------- hàm thuần (có unit test)

// NumberWidth là số chữ số hiển thị của số đã cấp (theo number_max, tối thiểu 1): 0001–9999 -> 4.
func NumberWidth(numberMax int) int {
	if numberMax < 1 {
		return 1
	}
	return len(strconv.Itoa(numberMax))
}

// FormatNumber đệm số 0 phía trước theo NumberWidth(numberMax).
func FormatNumber(n, numberMax int) string {
	return fmt.Sprintf("%0*d", NumberWidth(numberMax), n)
}

// MaskPhone che SĐT chuẩn hóa 84xxxxxxxxx thành dạng nội địa "09****567" (2 số đầu, 3 số cuối).
func MaskPhone(phone string) string {
	local := phone
	if strings.HasPrefix(local, "84") {
		local = "0" + local[2:]
	}
	if len(local) < 6 {
		return strings.Repeat("*", len(local))
	}
	return local[:2] + "****" + local[len(local)-3:]
}

// MaskName che tên: mỗi từ giữ ký tự đầu, thay phần còn lại bằng tối đa 3 dấu *.
func MaskName(name string) string {
	words := strings.Fields(name)
	for i, w := range words {
		rs := []rune(w)
		n := len(rs) - 1
		if n > 3 {
			n = 3
		}
		words[i] = string(rs[0]) + strings.Repeat("*", n)
	}
	return strings.Join(words, " ")
}

// hashIP băm IP (không lưu IP thô ở bảng công khai) theo từng chương trình.
func hashIP(ip string, campaignID int64) string {
	if ip == "" {
		return ""
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("campaign:%d:%s", campaignID, ip)))
	return hex.EncodeToString(h[:8])
}

// PickDistinct chọn k phần tử khác nhau từ ids bằng Fisher-Yates từng phần với rnd (CSPRNG).
func PickDistinct(ids []int64, k int, rnd func(n int64) (int64, error)) ([]int64, error) {
	if k < 0 || k > len(ids) {
		return nil, fmt.Errorf("campaign: pick %d of %d", k, len(ids))
	}
	a := append([]int64(nil), ids...)
	for i := 0; i < k; i++ {
		j, err := rnd(int64(len(a) - i))
		if err != nil {
			return nil, err
		}
		a[i], a[i+int(j)] = a[i+int(j)], a[i]
	}
	return a[:k], nil
}

var (
	slugRe   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	nameCtrl = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

// ValidateFullName kiểm tên người nhận số: 1..100 ký tự, không ký tự điều khiển.
func ValidateFullName(name string) (string, *httpx.FieldError) {
	name = strings.Join(strings.Fields(name), " ")
	n := len([]rune(name))
	if n < 1 || n > 100 || nameCtrl.MatchString(name) {
		return "", &httpx.FieldError{Field: "full_name", Message: "required, 1..100 characters"}
	}
	return name, nil
}
