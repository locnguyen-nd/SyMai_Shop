package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/symaishop/symaishop/internal/platform/httpx"
)

// Khóa ngưỡng nghiệp vụ (O-17) trong bảng settings; chỉ OWNER sửa, mọi thay đổi ghi audit_logs.
const (
	KeyStaffMaxDiscountPct = "staff_max_discount_pct"
	KeyReturnWindowDays    = "return_window_days"
	KeyPinMaxAttempts      = "pin_max_attempts"
	KeyPinLockMinutes      = "pin_lock_minutes"
	KeyFeatureFlags        = "feature_flags"
)

// MaskedSecret là giá trị trả thay cho cấu hình bí mật (token Zalo Bot, khóa OCR).
const MaskedSecret = "***"

type settingKind int

const (
	kindString settingKind = iota
	kindInt
	kindFlags
)

type settingDef struct {
	kind     settingKind
	def      int64
	min, max int64
	secret   bool
	public   bool // có trong GET /settings/public
	re       *regexp.Regexp
}

var (
	reBIN  = regexp.MustCompile(`^[0-9]{6}$`)
	reAcct = regexp.MustCompile(`^[0-9]{6,19}$`)
	reHHMM = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	reHex6 = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	// HĐĐT (B-31): chế độ xuất, nhà cung cấp, môi trường, ngày bắt đầu; rỗng = mặc định.
	reReceiptLogo = regexp.MustCompile(`^(off|small)$`)
	reEinvMode    = regexp.MustCompile(`^(OFF|ALL|ON_REQUEST)$`)
	reEinvProv    = regexp.MustCompile(`^(sepay|mock)$`)
	reEinvEnv     = regexp.MustCompile(`^(sandbox|prod)$`)
	reEinvModel   = regexp.MustCompile(`^(CASH_REGISTER|CODED|ENTERPRISE)$`)
	reDate        = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// settingDefs liệt kê mọi khóa hợp lệ (openapi Settings, additionalProperties=false). Khóa shop_hours,
// shop_zalo_url, shop_messenger_url phục vụ /settings/public (spec mô tả nhưng schema Settings chưa liệt kê).
var settingDefs = map[string]settingDef{
	"shop_name":                     {kind: kindString, public: true},
	"shop_phone":                    {kind: kindString, public: true},
	"shop_address":                  {kind: kindString, public: true},
	"shop_hours":                    {kind: kindString, public: true},
	"shop_zalo_url":                 {kind: kindString, public: true},
	"shop_messenger_url":            {kind: kindString, public: true},
	"brand_color":                   {kind: kindString, public: true, re: reHex6}, // màu chủ đạo chung storefront + POS; rỗng = mặc định
	"menu_hidden":                   {kind: kindString, public: true},             // danh sách đường dẫn menu bị ẩn, cách nhau dấu phẩy (chỉ OWNER đổi)
	"bank.bin":                      {kind: kindString, re: reBIN},
	"bank.account_no":               {kind: kindString, re: reAcct},
	"bank.account_name":             {kind: kindString},
	KeyStaffMaxDiscountPct:          {kind: kindInt, def: 5, min: 0, max: 100},
	KeyReturnWindowDays:             {kind: kindInt, def: 30, min: 0, max: 365},
	"ocr_daily_limit":               {kind: kindInt, def: 30, min: 0, max: 10000},
	"receipt_price_variance_pct":    {kind: kindInt, def: 10, min: 0, max: 100},
	KeyPinMaxAttempts:               {kind: kindInt, def: 5, min: 1, max: 20},
	KeyPinLockMinutes:               {kind: kindInt, def: 15, min: 1, max: 1440},
	"reservation_hours":             {kind: kindInt, def: 24, min: 1, max: 168},
	"voucher_max_per_phone_per_day": {kind: kindInt, def: 1, min: 0, max: 100}, // số mã khách dùng/ngày (giờ VN)/SĐT; 0 = không giới hạn
	"loyalty_earn_per_vnd":          {kind: kindInt, def: 10000, min: 1, max: 100_000_000},
	"loyalty_redeem_vnd_per_point":  {kind: kindInt, def: 100, min: 1, max: 1_000_000},
	"loyalty_redeem_max_pct":        {kind: kindInt, def: 50, min: 0, max: 100},
	"daily_report_time":             {kind: kindString, re: reHHMM},
	"notify_zalo_bot_token":         {kind: kindString, secret: true},
	"zalo_paid_wait_seconds":        {kind: kindInt, def: 30, min: 0, max: 600}, // đơn web CK: hoãn tin Zalo "ĐƠN MỚI" tối đa N giây chờ tiền về; 0 = gửi ngay
	"receipt_logo":                  {kind: kindString, re: reReceiptLogo},      // logo trên hóa đơn nhiệt: off (mặc định, tiết kiệm mực) | small
	"ocr_provider":                  {kind: kindString},
	"ocr_model":                     {kind: kindString},
	"ocr_base_url":                  {kind: kindString},
	"ocr_api_key":                   {kind: kindString, secret: true},
	"site_deploy_hook_url":          {kind: kindString, secret: true},
	"einvoice_mode":                 {kind: kindString, re: reEinvMode},  // OFF (mặc định) | ALL | ON_REQUEST
	"einvoice_provider":             {kind: kindString, re: reEinvProv},  // sepay | mock
	"einvoice_env":                  {kind: kindString, re: reEinvEnv},   // sandbox (mặc định) | prod
	"einvoice_model":                {kind: kindString, re: reEinvModel}, // CASH_REGISTER (mặc định) | CODED | ENTERPRISE
	"einvoice_client_id":            {kind: kindString, secret: true},
	"einvoice_client_secret":        {kind: kindString, secret: true},
	"einvoice_provider_account_id":  {kind: kindString},
	"einvoice_template_code":        {kind: kindString},
	"einvoice_series":               {kind: kindString},
	"einvoice_seller_tax_code":      {kind: kindString},
	"einvoice_start_date":           {kind: kindString, re: reDate}, // chỉ bù đơn từ ngày này (YYYY-MM-DD, giờ VN)
	KeyFeatureFlags:                 {kind: kindFlags},
}

// featureFlagNames là các cờ hợp lệ; cờ chưa đặt = false. publicFlags lộ ra storefront.
var featureFlagNames = []string{"voucher", "flash_sale", "web_redeem", "print_ble", "print_rawbt", "ocr_receipt", "store_events", "einvoice"}
var publicFlags = []string{"voucher", "flash_sale", "web_redeem"}

const maxSettingString = 300

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// SettingInt đọc ngưỡng số nguyên từ settings; thiếu/không hợp lệ -> giá trị mặc định của O-17.
func SettingInt(ctx context.Context, q rowQuerier, key string) int64 {
	rule, ok := settingDefs[key]
	if !ok || rule.kind != kindInt {
		return 0
	}
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw); err != nil {
		return rule.def
	}
	var n int64
	if json.Unmarshal(raw, &n) != nil || n < rule.min || n > rule.max {
		return rule.def
	}
	return n
}

type settingRow struct {
	raw []byte
	at  time.Time
}

func (s *Service) loadSettings(ctx context.Context) (map[string]settingRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value, updated_at FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]settingRow{}
	for rows.Next() {
		var k string
		var r settingRow
		if err := rows.Scan(&k, &r.raw, &r.at); err != nil {
			return nil, err
		}
		out[k] = r
	}
	return out, rows.Err()
}

// present trả giá trị hiển thị của khóa: mặc định khi chưa đặt; bí mật che ***; ok=false nếu không có gì để trả.
func present(d settingDef, r settingRow, has bool) (any, bool) {
	switch d.kind {
	case kindInt:
		v := d.def
		if has {
			var n int64
			if json.Unmarshal(r.raw, &n) == nil && n >= d.min && n <= d.max {
				v = n
			}
		}
		return v, true
	case kindFlags:
		flags := map[string]bool{}
		for _, f := range featureFlagNames {
			flags[f] = false
		}
		if has {
			var m map[string]bool
			if json.Unmarshal(r.raw, &m) == nil {
				for _, f := range featureFlagNames {
					if v, ok := m[f]; ok {
						flags[f] = v
					}
				}
			}
		}
		return flags, true
	default:
		var str string
		if !has || json.Unmarshal(r.raw, &str) != nil || str == "" {
			return nil, false
		}
		if d.secret {
			return MaskedSecret, true
		}
		return str, true
	}
}

// AllSettings trả toàn bộ cấu hình (secret che ***; khóa chuỗi chưa đặt bị bỏ qua).
func (s *Service) AllSettings(ctx context.Context) (map[string]any, error) {
	rows, err := s.loadSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for k, d := range settingDefs {
		r, has := rows[k]
		if v, ok := present(d, r, has); ok {
			out[k] = v
		}
	}
	return out, nil
}

// SettingValue là body GET/PUT /settings/{key}.
type SettingValue struct {
	Value     any        `json:"value"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// GetSetting đọc một khóa; khóa không có trong Settings -> 404.
func (s *Service) GetSetting(ctx context.Context, key string) (*SettingValue, error) {
	d, ok := settingDefs[key]
	if !ok {
		return nil, httpx.NotFound("unknown setting")
	}
	rows, err := s.loadSettings(ctx)
	if err != nil {
		return nil, err
	}
	r, has := rows[key]
	v, ok := present(d, r, has)
	if !ok {
		v = ""
	}
	out := &SettingValue{Value: v}
	if has {
		at := r.at
		out.UpdatedAt = &at
	}
	return out, nil
}

// PublicSettings là cấu hình công khai cho storefront.
func (s *Service) PublicSettings(ctx context.Context) (map[string]any, error) {
	rows, err := s.loadSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for k, d := range settingDefs {
		if !d.public {
			continue
		}
		r, has := rows[k]
		if v, ok := present(d, r, has); ok {
			out[k] = v
		}
	}
	r, has := rows[KeyFeatureFlags]
	fl, _ := present(settingDefs[KeyFeatureFlags], r, has)
	all, _ := fl.(map[string]bool)
	flags := map[string]bool{}
	for _, f := range publicFlags {
		flags[f] = all[f]
	}
	out[KeyFeatureFlags] = flags
	// Chế độ xuất hóa đơn hiệu lực cho POS/storefront: cờ tắt = OFF.
	mode := "OFF"
	if all["einvoice"] {
		if r, ok := rows["einvoice_mode"]; ok {
			if v, ok2 := present(settingDefs["einvoice_mode"], r, true); ok2 {
				if m, _ := v.(string); m == "ALL" || m == "ON_REQUEST" {
					mode = m
				}
			}
		}
	}
	out["einvoice_mode"] = mode
	return out, nil
}

// normalize kiểm tra kiểu/khoảng của raw cho khóa và trả JSON sẽ lưu. skip=true: bỏ qua (bí mật gửi lại ***).
func normalize(key string, d settingDef, raw json.RawMessage, old []byte) (stored []byte, skip bool, err error) {
	bad := func(msg string) error { return httpx.Validation(httpx.FieldError{Field: key, Message: msg}) }
	raw = bytes.TrimSpace(raw)
	switch d.kind {
	case kindInt:
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		var num json.Number
		if dec.Decode(&num) != nil {
			return nil, false, bad("must be an integer")
		}
		n, e := num.Int64()
		if e != nil {
			return nil, false, bad("must be an integer")
		}
		if n < d.min || n > d.max {
			return nil, false, bad(fmt.Sprintf("must be between %d and %d", d.min, d.max))
		}
		b, _ := json.Marshal(n)
		return b, false, nil
	case kindFlags:
		var in map[string]json.RawMessage
		if json.Unmarshal(raw, &in) != nil || in == nil {
			return nil, false, bad("must be an object of booleans")
		}
		cur := map[string]bool{}
		if old != nil {
			_ = json.Unmarshal(old, &cur)
		}
		known := map[string]bool{}
		for _, f := range featureFlagNames {
			known[f] = true
		}
		for f, v := range in {
			if !known[f] {
				return nil, false, bad("unknown flag " + f)
			}
			var b bool
			if json.Unmarshal(v, &b) != nil {
				return nil, false, bad("flag " + f + " must be boolean")
			}
			cur[f] = b
		}
		b, _ := json.Marshal(cur)
		return b, false, nil
	default:
		var str string
		if json.Unmarshal(raw, &str) != nil {
			return nil, false, bad("must be a string")
		}
		str = strings.TrimSpace(str)
		if d.secret && str == MaskedSecret {
			return nil, true, nil
		}
		if len([]rune(str)) > maxSettingString {
			return nil, false, bad("too long")
		}
		if str != "" && d.re != nil && !d.re.MatchString(str) {
			return nil, false, bad("invalid format")
		}
		b, _ := json.Marshal(str)
		return b, false, nil
	}
}

// PatchSettings cập nhật một phần trong 1 TX (OWNER, đã kiểm ở router), ghi 1 dòng audit_logs giá trị cũ/mới
// (bí mật chỉ ghi "đã đổi"). Khóa lạ -> 400; sai kiểu/ngoài khoảng -> 422. Trả toàn bộ cấu hình (secret che).
func (s *Service) PatchSettings(ctx context.Context, actorID int64, in map[string]json.RawMessage, ip netip.Addr) (map[string]any, error) {
	if len(in) == 0 {
		return nil, httpx.Validation(httpx.FieldError{Field: "body", Message: "at least one setting required"})
	}
	keys := make([]string, 0, len(in))
	for k := range in {
		if _, ok := settingDefs[k]; !ok {
			return nil, httpx.New(http.StatusBadRequest, httpx.CodeValidation, "Khóa cấu hình không hợp lệ", "unknown setting: "+k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	before, after := map[string]any{}, map[string]any{}
	for _, k := range keys {
		d := settingDefs[k]
		var old []byte
		err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1 FOR UPDATE`, k).Scan(&old)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		stored, skip, err := normalize(k, d, in[k], old)
		if err != nil {
			return nil, err
		}
		if skip {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO settings (key, value, updated_by, updated_at) VALUES ($1,$2,$3,now())
			 ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_by=EXCLUDED.updated_by, updated_at=now()`,
			k, stored, actorID); err != nil {
			return nil, err
		}
		if d.secret {
			before[k], after[k] = "đã đổi", "đã đổi"
			continue
		}
		if old != nil {
			before[k] = json.RawMessage(old)
		}
		after[k] = json.RawMessage(stored)
	}
	if len(after) > 0 {
		bb, _ := json.Marshal(before)
		ab, _ := json.Marshal(after)
		var ipArg *netip.Addr
		if ip.IsValid() {
			ipArg = &ip
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO audit_logs (user_id, action, entity_type, before, after, ip)
			 VALUES ($1,'settings.update','settings',$2::jsonb,$3::jsonb,$4)`, actorID, bb, ab, ipArg); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.AllSettings(ctx)
}

// PutSetting ghi một khóa (khóa không có trong Settings -> 404) và trả giá trị mới.
func (s *Service) PutSetting(ctx context.Context, actorID int64, key string, raw json.RawMessage, ip netip.Addr) (*SettingValue, error) {
	if _, ok := settingDefs[key]; !ok {
		return nil, httpx.NotFound("unknown setting")
	}
	if _, err := s.PatchSettings(ctx, actorID, map[string]json.RawMessage{key: raw}, ip); err != nil {
		var he *httpx.Error
		if errors.As(err, &he) {
			for i := range he.Errors {
				he.Errors[i].Field = "value"
			}
		}
		return nil, err
	}
	return s.GetSetting(ctx, key)
}
