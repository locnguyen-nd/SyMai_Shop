package einvoice

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Chế độ xuất hóa đơn (settings.einvoice_mode).
const (
	ModeOff       = "OFF"
	ModeAll       = "ALL"
	ModeOnRequest = "ON_REQUEST"
)

// Config là cấu hình HĐĐT đọc từ settings + cờ feature_flags.einvoice.
type Config struct {
	Enabled      bool // cờ einvoice
	Mode         string
	ProviderName string
	Env          string
	Model        string
	ClientID     string
	ClientSecret string
	AccountID    string
	Template     string
	Series       string
	SellerTax    string
	StartDate    string // YYYY-MM-DD hoặc rỗng
}

// Active cho biết có nên tự động lập hóa đơn không.
func (c Config) Active() bool { return c.Enabled && c.Mode != ModeOff && c.Mode != "" }

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// LoadConfig đọc cấu hình; thiếu = mặc định (OFF, sandbox, CASH_REGISTER, template "2").
func LoadConfig(ctx context.Context, q querier) (Config, error) {
	rows, err := q.Query(ctx, `SELECT key, value FROM settings WHERE key LIKE 'einvoice\_%' OR key = 'feature_flags'`)
	if err != nil {
		return Config{}, err
	}
	defer rows.Close()
	c := Config{Mode: ModeOff, ProviderName: "sepay", Env: "sandbox", Model: "CASH_REGISTER", Template: "2"}
	for rows.Next() {
		var k string
		var raw []byte
		if err := rows.Scan(&k, &raw); err != nil {
			return Config{}, err
		}
		if k == "feature_flags" {
			var m map[string]bool
			if json.Unmarshal(raw, &m) == nil {
				c.Enabled = m["einvoice"]
			}
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) != nil || strings.TrimSpace(s) == "" {
			continue
		}
		s = strings.TrimSpace(s)
		switch k {
		case "einvoice_mode":
			c.Mode = s
		case "einvoice_provider":
			c.ProviderName = s
		case "einvoice_env":
			c.Env = s
		case "einvoice_model":
			c.Model = s
		case "einvoice_client_id":
			c.ClientID = s
		case "einvoice_client_secret":
			c.ClientSecret = s
		case "einvoice_provider_account_id":
			c.AccountID = s
		case "einvoice_template_code":
			c.Template = s
		case "einvoice_series":
			c.Series = s
		case "einvoice_seller_tax_code":
			c.SellerTax = s
		case "einvoice_start_date":
			c.StartDate = s
		}
	}
	return c, rows.Err()
}

// ProviderFactory dựng Provider theo cấu hình.
type ProviderFactory func(Config) Provider

// DefaultFactory: sepay (sandbox/prod theo cấu hình) hoặc mock.
func DefaultFactory() ProviderFactory {
	shared := NewMock()
	return func(c Config) Provider {
		if c.ProviderName == "mock" {
			return shared
		}
		base := SePaySandbox
		if c.Env == "prod" {
			base = SePayProd
		}
		return &SePay{BaseURL: base, ClientID: c.ClientID, ClientSecret: c.ClientSecret, AccountID: c.AccountID,
			TemplateCode: c.Template, Series: c.Series, HTTP: &http.Client{Timeout: 10 * time.Second}}
	}
}
