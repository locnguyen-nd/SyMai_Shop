-- +goose Up
-- B-18 (spec v0.5, O-16/O-09/O-05): chỉ còn 2 vai trò OWNER, STAFF; cột PIN/khóa PIN/màn hình mặc định.
-- Postgres không bỏ được giá trị enum nên tạo lại kiểu user_role (chỉ khi còn nhãn cũ -> chạy lại an toàn).
ALTER TABLE users ADD COLUMN IF NOT EXISTS pin_failed_count SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS pin_locked_until TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS default_screen TEXT NOT NULL DEFAULT 'HOME'
    CHECK (default_screen IN ('HOME','POS','RECEIVE','STOCKTAKE','WEB_ORDERS','DASHBOARD'));

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_enum e JOIN pg_type t ON t.oid = e.enumtypid
                WHERE t.typname = 'user_role' AND e.enumlabel IN ('MANAGER','CASHIER','WAREHOUSE')) THEN
        ALTER TABLE users ALTER COLUMN role TYPE text USING role::text;
        UPDATE users SET role = CASE WHEN role IN ('OWNER','MANAGER') THEN 'OWNER' ELSE 'STAFF' END;
        DROP TYPE user_role;
        CREATE TYPE user_role AS ENUM ('OWNER','STAFF');
        ALTER TABLE users ALTER COLUMN role TYPE user_role USING role::user_role;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- Không hoàn tác (mất thông tin vai trò cũ); giữ nguyên enum OWNER/STAFF.
SELECT 1;
