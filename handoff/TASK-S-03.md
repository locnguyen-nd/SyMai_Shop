# TASK-S-03: Storefront – card sản phẩm phương án A + render icon nhãn + flash
Status: PLANNED | Owner: code | Sprint: W2-W3 | Spec version: v0.5 (xem docs/05-ui/storefront-review.md phần 6; mockup design/project/StoreProductCard.dc.html)
Phụ thuộc: dữ liệu `labels[]`/`flash` từ TASK-S-01 (làm trước trên mock). Không đụng frontend/ khi luồng khác đang sửa cùng file: phối hợp qua coordinator.

## Mục tiêu
Thay `ProductCard.tsx` theo phương án A (icon rail, tem -%, giá gạch, chip Tiết kiệm, nút "Thêm vào giỏ"), card flash có đếm ngược + thanh "Đã bán"; bỏ badge chữ Date xa/Tặng quà; cải thiện phản hồi thêm giỏ (U2) và nút nổi không che nút (U3).

## Phạm vi file
frontend/storefront/src/components/{ProductCard,CatalogView,PromoItems,Countdown}.tsx, src/pages/index.astro (flash section dùng chung card, sửa U1 thẻ flash chết), src/lib/{types,format}.ts, FloatingChat.astro, e2e/, packages/api mock (labels, flash).

## Acceptance Criteria
- AC1: Given SP compare_at_price 640.000 và price 585.000 Then tem "-9%", giá 585.000đ màu đỏ, giá gạch 640.000đ, chip "Tiết kiệm 55K"; giảm <5% → không tem.
- AC2: Given SP có labels [date,gift,case,flash] Then card hiện đúng 3 icon đầu + "+1" theo sort_order; mỗi icon có aria-label=tên nhãn và tooltip mô tả; nhãn tắt không hiện.
- AC3: Given SP flash đang chạy Then có dải "FLASH hh:mm:ss" (đếm theo server_now) và thanh "Đã bán x/y"; hết giờ hoặc hết suất → tự về card thường không cần tải lại trang.
- AC4: Given SP hết hàng Then ảnh xám, overlay "Hết hàng", nút khóa, không tem %, không chip.
- AC5: Given bấm "Thêm vào giỏ" Then nút đổi thành bộ đếm − n + trong 3 giây, toast cố định đáy màn hình, badge giỏ cập nhật; thẻ flash trên trang chủ bấm được và có nút mua (sửa U1).
- AC6: Given mobile 390px Then lưới 2 cột; nút nổi Zalo/Messenger gom thành 1 nút "Chat" không che nút giỏ.
- AC7: grep: không còn chuỗi "Date xa"/"Tặng quà"/"Giá thùng" trong ProductCard; e2e `data-testid="product-link"` còn nguyên.
- AC8: Playwright screenshot 390px và 1280px khớp mockup A cho 4 trạng thái; Lighthouse a11y ≥ 95; nút ≥44×44px.

## Test bắt buộc
Unit: hàm pct/savings/làm tròn, giới hạn 3 icon. E2E: AC1–AC6 trên mock mode. Kiểm tra CLS (width/height ảnh) và không tăng bundle >5KB gzip.

## Code notes (code ghi)
## Test report (test ghi)
## Review (review ghi)
## Changelog trạng thái
- 2026-12-07 plan → PLANNED (ước lượng 2 ngày FE)
