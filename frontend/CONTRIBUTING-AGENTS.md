# Quy tắc cho agent code frontend chạy song song

Áp dụng khi nhiều agent cùng làm trong `frontend\` (thread giao diện điều phối, commit do thread chính làm).

## Ranh giới file
- Mỗi luồng sở hữu một thư mục feature: `pos/src/features/<feature>/` (+ `pos/e2e/<feature>.spec.ts`) hoặc cả `storefront/`.
- Mock: mỗi luồng tạo `packages/api/src/mock/<domain>.ts` (export `const <domain>Handlers = [...]`) và thêm **đúng 1 dòng** vào `packages/api/src/mock/handlers.ts` (mảng `extraHandlers`), bằng Edit, không ghi đè file.
- Route: thêm **đúng 1 dòng** vào map `IMPLEMENTED` trong `pos/src/router.tsx`, bằng Edit.
- File dùng chung (`components/`, `lib/`, `auth/`, `layout/`, `index.css`): chỉ đọc. Cần thêm/sửa → ghi vào báo cáo, thread chính sẽ làm. Ngoại lệ: luồng kiểm kho sở hữu `pos/src/components/scanner/`.
- Không sửa `backend/`, `docs/`, `deploy/`, `handoff/`. Không commit, không `git` thay đổi trạng thái.
- Không cài dependency mới (lockfile dùng chung). Cần gói mới → ghi vào báo cáo.

## Spec
- Nguồn sự thật: `docs/04-api/openapi.yaml` (types ở `packages/api/src/schema.d.ts`), `docs/05-ui/wireframes.md`, `docs/01-requirements/business-requirements.md`, thiết kế `design/project/*.dc.html`.
- Mock trả đúng hình dạng schema. Spec thiếu/mâu thuẫn → tự chọn giả định hợp lý, ghi "Spec issue" trong báo cáo, không sửa spec.
- Tiền là số nguyên VND (`formatVND`), giờ hiển thị Asia/Ho_Chi_Minh. POST tạo đơn/thanh toán gửi `Idempotency-Key` (`newIdempotencyKey()`), tái dùng key khi bấm lại sau timeout.

## Responsive (M-01..M-06)
- Mobile-first; 3 viewport 390×844, 768×1024, 1366×768; không cuộn ngang trang; vùng chạm ≥ 44px; chữ ≥ 14px (POS ≥ 16px); `inputmode` phù hợp.
- Dùng `DataTable`, `FormGrid`, `TextField`, `Button`, `Card`, `Drawer` có sẵn.

## Kiểm tra (máy chậm, chạy hẹp)
- Typecheck: `cd frontend\pos; npx tsc -b`
- Unit: `npx vitest run src/features/<feature>`
- E2E: dev mock đang chạy ở http://localhost:5173 → `$env:E2E_BASE_URL='http://localhost:5173'; npx playwright test e2e/<feature>.spec.ts --workers=1`
- Lint: `npx eslint src/features/<feature> e2e/<feature>.spec.ts`

## Báo cáo khi xong
File đã đổi, AC nào đạt/chưa, test đã chạy và kết quả thật, Spec issue, giả định, việc cần thread chính làm.
