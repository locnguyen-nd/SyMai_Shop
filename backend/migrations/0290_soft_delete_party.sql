-- +goose Up
-- Xóa mềm nhà cung cấp và khách hàng: is_active=false thì ẩn khỏi danh sách/tra cứu, dữ liệu cũ giữ nguyên. Chạy lại an toàn.
ALTER TABLE suppliers ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE customers ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE customers DROP COLUMN IF EXISTS is_active;
ALTER TABLE suppliers DROP COLUMN IF EXISTS is_active;
