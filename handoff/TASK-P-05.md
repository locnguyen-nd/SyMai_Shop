# TASK-P-05: Giao diện chương trình B (quay lấy số) và A (vòng quay)
Status: IN_TEST | Owner: code | Sprint: W6 | Spec version: v0.7.1

## Mục tiêu
Giao diện storefront, admin (POS app) và hóa đơn K80 cho chương trình B và A theo `docs/01-requirements/promo-gifts-lucky-draw.md` mục 2, 3, 13 và openapi tag `campaigns` (0.7.1), chạy trên mock MSW đúng hợp đồng (backend P-03 và P-04 làm song song).

## Phạm vi file
- `frontend/packages/api/src/campaigns.ts` (types + `createCampaignApi`), `mock/campaigns.ts`, `mock/campaigns-data.ts`, 1 dòng ở `mock/handlers.ts`, 1 dòng ở `index.ts`
- Storefront: `src/components/lottery/*`, `src/lib/campaigns.ts(+test)`, `src/lib/api.ts` (hàm campaigns), pages `lay-so`, `lay-so/ket-qua`, `lay-so/the-le`, `vong-quay`, `vong-quay/the-le`, banner ở `SuccessView.tsx`, `e2e/lottery.spec.ts`
- Admin: `pos/src/features/campaigns/*`, `e2e/campaigns.spec.ts`, `router.tsx` (1 dòng), `layout/nav.ts` (1 dòng), `auth/roles.ts` (quyền `campaigns`, `campaignsEdit`)
- Hóa đơn: `components/receipt/{Receipt,receiptData,config}`, `features/pos/PaymentModal.tsx` (truyền `wheelInvite`)

## Acceptance Criteria
- AC1: Given chương trình NUMBER đang chạy, When khách nhập tên + SĐT + đồng ý thể lệ và bấm Lấy số, Then có hoạt ảnh quay số rồi popup "Số của bạn" (đệm 0), dòng "Hãy chụp màn hình lại số này", ngày công bố, nút Tải ảnh số (canvas PNG); thiếu đồng ý/SĐT sai báo lỗi, không gọi API.
- AC2: Given SĐT đã có số (kể cả viết +84), When lấy lại, Then popup hiện đúng số cũ kèm "đã lấy số rồi".
- AC3: Given NUMBER đã công bố, When mở `/lay-so/ket-qua`, Then danh sách người trúng chỉ có SĐT/tên che; có ô tra "số của tôi"; `/lay-so/the-le` hiện `rules_text` và số văn bản Sở.
- AC4: Given WHEEL, When nhập SĐT và Kiểm tra, Then hiện số lượt (hoặc thông báo chung, không có nút quay); vòng quay chia ô đều theo tên giải (không theo tỉ lệ) và dừng đúng `wheel_index`.
- AC5: Given trúng, When có kết quả, Then pháo giấy, tên quà, mã voucher + Sao chép/Dùng ngay (lưu mã rồi sang giỏ) + hạn dùng; hiện vật: mã nhận quà + địa chỉ shop + hạn; điểm: số điểm; có Chụp màn hình (tải ảnh) và "Tra lại quà của tôi". Không trúng: popup nhẹ với lời nhắn admin. Spin gửi `Idempotency-Key` (giữ key khi thử lại sau lỗi mạng); 409 `NO_SPIN_AVAILABLE` hiện thông báo chung.
- AC6: Given `prefers-reduced-motion`, Then không xoay, không pháo giấy, kết quả hiện ngay.
- AC7: Given có WHEEL đang chạy, When vào trang đặt hàng thành công, Then có banner tới `/vong-quay`; hóa đơn K80/K58 có QR mời quay ở chân bill (không có chương trình thì không in).
- AC8: Given OWNER, When tạo/sửa WHEEL hoặc NUMBER (thông tin, thể lệ, điều kiện, giải thưởng, ngân sách), Then form kiểm tra tổng tỉ lệ = 100%, có ô "Không trúng", hạng giải không trùng, hiện chi phí kỳ vọng/lượt và cảnh báo vượt ngân sách; đang chạy chỉ sửa trường được phép.
- AC9: Given OWNER bấm Kích hoạt chương trình thiếu điều kiện, Then hiện danh sách lỗi `CAMPAIGN_INVALID`; pause/end có xác nhận.
- AC10: Given chi tiết chương trình, Then có thống kê, danh sách số đã cấp (tìm kiếm, xuất CSV chỉ OWNER), công bố giải (nhập số hoặc quay ngẫu nhiên, có xác nhận, chỉ hiện SĐT che), lượt quay A.
- AC11: Given STAFF, Then xem danh sách/chi tiết và Trao giải (tra bằng mã/SĐT/số + SĐT, xác nhận trao, hủy kèm lý do); không thấy tạo/sửa/kích hoạt/công bố/CSV; `/campaigns/new` hiện 403.

## Test bắt buộc
Vitest: `storefront/src/lib/campaigns.test.ts` (hình học vòng quay dừng đúng ô, màu ô kề nhau, lỗi API, thời gian), `pos/src/features/campaigns/logic.test.ts` (chi phí kỳ vọng, kiểm form, chuyển đổi dữ liệu, tra giải). Playwright: `storefront/e2e/lottery.spec.ts`, `pos/e2e/campaigns.spec.ts`.

## Code notes
- Types viết tay ở `packages/api/src/campaigns.ts` (cùng pattern `gifts.ts`), chưa chạy `gen:api` để tránh đổi `schema.d.ts` dùng chung khi backend A còn sửa spec. Khi ổn định: chạy `gen:api` và alias lại.
- Mock: SĐT kịch bản theo đuôi 1111 voucher, 2222 không trúng, 3333 hiện vật, 4444 điểm, 0000 hết lượt, 8888 429. Dữ liệu mẫu: #1 NUMBER đang chạy, #2 WHEEL đang chạy (6 ô), #3 NUMBER nháp thiếu thể lệ/giải (thử CAMPAIGN_INVALID), #4 NUMBER đã công bố. Trao giải thử: SĐT 0911111111 + số 237; mã nhận quà K7M2QX9A.
- Storefront SSG: id chương trình lấy lúc chạy qua `GET /store/campaigns/active` (không nướng vào HTML).
- Turnstile: dùng lại `getTurnstileToken()` (widget ẩn, mock trả token giả); trang có dòng chú thích placeholder.
- Hóa đơn: URL vòng quay là hằng `SHOP_RECEIPT.wheelUrl`; `useWheelInvite` đọc `/store/campaigns/active`, lỗi mạng thì không in. Chưa có khóa settings public cho URL này.
- Sửa file dùng chung ngoài dự kiến: `auth/roles.ts` (thêm 2 quyền) vì STAFF cần thấy mục menu. `Receipt.tsx`, `receiptData.ts`, `PaymentModal.tsx` cũng được nhánh feat/promo-gifts sửa: có thể xung đột nhỏ khi merge, thay đổi đều là thêm dòng.

## Spec issue
- openapi mô tả `my-prize` WHEEL trả `spins[]` nhưng chưa nói rõ ô `NONE` có `result=LOSE` ở mọi trường hợp; FE suy ra từ `prize.kind`.
- Chưa có endpoint công khai cho URL trang vòng quay dùng ở hóa đơn (hiện hằng số).
- "Dùng ngay" chỉ lưu mã vào danh sách mã đã lưu của giỏ (checkout chỉ hiện khi bật cờ voucher).

## Test report
(test ghi)

## Review
(chưa có)

## Changelog trạng thái
- 2026-12-08 plan → PLANNED (giao qua yêu cầu trực tiếp)
- 2026-12-08 code → IN_TEST (tsc, eslint, vitest sạch; kết quả e2e xem báo cáo cuối)
