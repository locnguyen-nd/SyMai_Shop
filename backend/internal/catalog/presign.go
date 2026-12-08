package catalog

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PresignTTL là thời hạn presigned URL.
const PresignTTL = 5 * time.Minute

// R2Config là cấu hình R2 (S3-compatible), nạp từ env.
type R2Config struct {
	AccountID     string // R2_ACCOUNT_ID (dùng dựng endpoint nếu Endpoint rỗng)
	Endpoint      string // R2_ENDPOINT, vd https://<acc>.r2.cloudflarestorage.com
	Bucket        string // R2_BUCKET
	AccessKeyID   string // R2_ACCESS_KEY_ID
	SecretKey     string // R2_SECRET_ACCESS_KEY
	PublicBaseURL string // R2_PUBLIC_BASE_URL, để dựng URL ảnh đọc
}

// R2FromEnv đọc cấu hình R2; getenv thường là os.Getenv.
func R2FromEnv(getenv func(string) string) R2Config {
	return R2Config{
		AccountID: getenv("R2_ACCOUNT_ID"), Endpoint: getenv("R2_ENDPOINT"), Bucket: getenv("R2_BUCKET"),
		AccessKeyID: getenv("R2_ACCESS_KEY_ID"), SecretKey: getenv("R2_SECRET_ACCESS_KEY"),
		PublicBaseURL: strings.TrimRight(getenv("R2_PUBLIC_BASE_URL"), "/"),
	}
}

// Configured báo đã đủ cấu hình để ký.
func (c R2Config) Configured() bool {
	return c.Bucket != "" && c.AccessKeyID != "" && c.SecretKey != "" && (c.Endpoint != "" || c.AccountID != "")
}

func (c R2Config) endpoint() string {
	if c.Endpoint != "" {
		return strings.TrimRight(c.Endpoint, "/")
	}
	return "https://" + c.AccountID + ".r2.cloudflarestorage.com"
}

// PresignPut tạo URL PUT ký SigV4 (query string), region "auto", ký host + content-type.
func (c R2Config) PresignPut(key, contentType string, now time.Time, ttl time.Duration) (string, error) {
	if !c.Configured() {
		return "", errors.New("r2 not configured")
	}
	u, err := url.Parse(c.endpoint())
	if err != nil || u.Host == "" {
		return "", errors.New("invalid r2 endpoint")
	}
	now = now.UTC()
	date := now.Format("20060102")
	stamp := now.Format("20060102T150405Z")
	scope := date + "/auto/s3/aws4_request"
	path := "/" + uriEncode(c.Bucket, false) + "/" + uriEncode(key, false)

	q := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    c.AccessKeyID + "/" + scope,
		"X-Amz-Date":          stamp,
		"X-Amz-Expires":       strconv.Itoa(int(ttl.Seconds())),
		"X-Amz-SignedHeaders": "content-type;host",
	}
	canonQuery := canonicalQuery(q)
	canonReq := strings.Join([]string{
		"PUT", path, canonQuery,
		"content-type:" + contentType + "\nhost:" + u.Host + "\n",
		"content-type;host", "UNSIGNED-PAYLOAD",
	}, "\n")
	sum := sha256.Sum256([]byte(canonReq))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(sum[:])

	k := hmacSHA256([]byte("AWS4"+c.SecretKey), date)
	k = hmacSHA256(k, "auto")
	k = hmacSHA256(k, "s3")
	k = hmacSHA256(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(k, toSign))

	return u.Scheme + "://" + u.Host + path + "?" + canonQuery + "&X-Amz-Signature=" + sig, nil
}

func canonicalQuery(q map[string]string) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = uriEncode(k, true) + "=" + uriEncode(q[k], true)
	}
	return strings.Join(parts, "&")
}

func hmacSHA256(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// uriEncode theo quy tắc SigV4; encodeSlash=false giữ '/' (dùng cho path).
func uriEncode(s string, encodeSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && !encodeSlash:
			b.WriteByte(c)
		default:
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}

// PresignGet tạo URL GET ký SigV4 để backend tải ảnh riêng tư (vd ảnh phiếu NCC cho OCR), ký host.
func (c R2Config) PresignGet(key string, now time.Time, ttl time.Duration) (string, error) {
	if !c.Configured() {
		return "", errors.New("r2 not configured")
	}
	u, err := url.Parse(c.endpoint())
	if err != nil || u.Host == "" {
		return "", errors.New("invalid r2 endpoint")
	}
	now = now.UTC()
	date := now.Format("20060102")
	stamp := now.Format("20060102T150405Z")
	scope := date + "/auto/s3/aws4_request"
	path := "/" + uriEncode(c.Bucket, false) + "/" + uriEncode(key, false)
	q := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    c.AccessKeyID + "/" + scope,
		"X-Amz-Date":          stamp,
		"X-Amz-Expires":       strconv.Itoa(int(ttl.Seconds())),
		"X-Amz-SignedHeaders": "host",
	}
	canonQuery := canonicalQuery(q)
	canonReq := strings.Join([]string{"GET", path, canonQuery, "host:" + u.Host + "\n", "host", "UNSIGNED-PAYLOAD"}, "\n")
	sum := sha256.Sum256([]byte(canonReq))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	k := hmacSHA256([]byte("AWS4"+c.SecretKey), date)
	k = hmacSHA256(k, "auto")
	k = hmacSHA256(k, "s3")
	k = hmacSHA256(k, "aws4_request")
	return u.Scheme + "://" + u.Host + path + "?" + canonQuery + "&X-Amz-Signature=" + hex.EncodeToString(hmacSHA256(k, toSign)), nil
}
