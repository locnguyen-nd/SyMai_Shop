-- +goose Up
-- Giới hạn số mã giảm giá dùng mỗi ngày theo SĐT (khóa cài đặt voucher_max_per_phone_per_day, mặc định 1 khi chưa đặt).
-- Chỉ thêm index phục vụ đếm lượt/ngày; chạy lại an toàn.
CREATE INDEX IF NOT EXISTS ix_voucher_redemptions_phone_day ON voucher_redemptions(phone, created_at) WHERE released_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS ix_voucher_redemptions_phone_day;
