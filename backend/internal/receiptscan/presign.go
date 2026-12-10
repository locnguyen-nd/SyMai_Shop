package receiptscan

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const maxUploadBytes = 8 << 20

var uploadTypes = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}

// hPresign cấp URL PUT (R2) cho 1..5 ảnh phiếu NCC; trả key để gửi vào image_keys của POST /inventory/receipt-scans.
func (s *Service) hPresign(w http.ResponseWriter, r *http.Request) error {
	if !s.enabled(r.Context()) {
		return httpx.NotFound("feature disabled")
	}
	var in struct {
		Count       int    `json:"count"`
		ContentType string `json:"content_type"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	if in.Count == 0 {
		in.Count = 1
	}
	if in.Count < 1 || in.Count > maxImages {
		return bad("count", "must be 1..5")
	}
	ct := strings.ToLower(strings.TrimSpace(in.ContentType))
	ext, ok := uploadTypes[ct]
	if !ok {
		return bad("content_type", "allowed: image/jpeg, image/png, image/webp")
	}
	if !s.R2.Configured() {
		return httpx.New(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Chưa cấu hình lưu trữ ảnh",
			"Chưa bật được tải ảnh lên: máy chủ chưa cấu hình kho ảnh Cloudflare R2. Vui lòng báo quản trị viên điền cấu hình R2 rồi thử lại.")
	}
	ups := make([]map[string]any, 0, in.Count)
	for i := 0; i < in.Count; i++ {
		key := "receipt-scans/" + uuid.NewString() + "." + ext
		u, err := s.R2.PresignPut(key, ct, s.Now(), catalog.PresignTTL)
		if err != nil {
			return err
		}
		ups = append(ups, map[string]any{"key": key, "put_url": u, "content_type": ct})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"uploads": ups, "max_bytes": maxUploadBytes, "expires_in": int(catalog.PresignTTL.Seconds())})
	return nil
}
