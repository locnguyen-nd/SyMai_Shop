package marketing

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/symaishop/symaishop/internal/catalog"
	"github.com/symaishop/symaishop/internal/platform/httpx"
)

const maxUploadBytes = 5 << 20

var uploadFolders = map[string]string{"banner": "banners", "post": "posts"}

var uploadTypes = map[string]string{"image/webp": "webp", "image/jpeg": "jpg", "image/png": "png"}

// presignUpload cấp URL PUT (R2) để admin tải ảnh banner/bài viết; trả key để gửi vào image_key / cover_key.
func (s *Service) presignUpload(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Purpose     string `json:"purpose"`
		ContentType string `json:"content_type"`
		Size        int64  `json:"size"` // tùy chọn, byte; nếu gửi thì <= 5 MB
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	folder, ok := uploadFolders[in.Purpose]
	if !ok {
		return bad("purpose", "must be banner or post")
	}
	ct := strings.ToLower(strings.TrimSpace(in.ContentType))
	ext, ok := uploadTypes[ct]
	if !ok {
		return bad("content_type", "allowed: image/webp, image/jpeg, image/png")
	}
	if in.Size < 0 || in.Size > maxUploadBytes {
		return bad("size", "max 5 MB")
	}
	if !s.R2.Configured() {
		return httpx.New(http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Chưa cấu hình lưu trữ ảnh",
			"Chưa bật được tải ảnh lên: máy chủ chưa cấu hình kho ảnh Cloudflare R2. Vui lòng báo quản trị viên điền cấu hình R2 rồi thử lại.")
	}
	key := folder + "/" + uuid.NewString() + "." + ext
	u, err := s.R2.PresignPut(key, ct, s.Now(), catalog.PresignTTL)
	if err != nil {
		return err
	}
	resp := map[string]any{"key": key, "image_key": key, "put_url": u, "content_type": ct,
		"max_bytes": maxUploadBytes, "expires_in": int(catalog.PresignTTL.Seconds())}
	if pu := s.media(&key); pu != nil {
		resp["public_url"] = *pu
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
	return nil
}
