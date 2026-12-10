---
name: recommendations
description: Danh mục tính năng/tối ưu đề xuất thêm (chưa vào scope, chờ chủ shop chọn)
---
# Danh mục tính năng & tối ưu có thể thêm (v0.4)

> 06/12 chủ shop đã chốt 16 mục đưa vào spec v0.5 (mục O trong business-requirements). Các mục còn lại bên dưới vẫn là đề xuất chưa chọn.

Chưa vào scope. Công = ngày công code (ước lượng thô). "Gói" = nhóm nên làm cùng nhau. Lịch hiện đã gần hết biên cho go-live 27/12, nên mục "Sau go-live" là mặc định trừ khi chủ shop đổi ưu tiên.

## A. Vận hành hằng ngày (chủ yếu trên điện thoại)
| ID | Tính năng | Công | Lợi ích | Gợi ý |
|---|---|---|---|---|
| A1 | Báo cáo chốt ngày tự gửi Zalo Bot 21:00 (doanh thu, lãi gộp, tiền mặt/CK/nợ, đơn chờ, lô sắp hết hạn) | 0,5 | Không cần mở Admin | Trước go-live |
| A2 | Màn hình đầu "Việc cần làm hôm nay" (đơn chờ, CK chưa gán, lô ≤ 30 ngày, dưới tồn an toàn, nợ quá hạn) | 0,5 | 1 màn thay 5 báo cáo | Trước go-live |
| A3 | Vai trò gọn: nhân viên chỉ thấy Bán hàng/Nhập kho/Kiểm kho | ~0 | Giảm bấm nhầm, bảo vệ giá vốn | Trước go-live |
| A4 | Chốt ca: đếm tiền mặt đầu/cuối ca, lệch hiển thị rõ | 1 | Kiểm soát tiền mặt, thấy ai thu | Sau go-live |
| A5 | Phím tắt/"sản phẩm hay bán" trên POS điện thoại (lưới 12 SP bán chạy) | 0,5 | Bán nhanh hàng không cần quét | Sau go-live |
| A6 | Offline queue cho POS khi mất mạng (đã ghi R3, hiện chỉ có 4G dự phòng) | 3 | Không dừng bán khi rớt mạng | Sau go-live, nếu mạng yếu |

## B. Kho & mua hàng
| ID | Tính năng | Công | Lợi ích | Gợi ý |
|---|---|---|---|---|
| B1 | Gợi ý nhập hàng theo NCC (tốc độ bán 30 ngày, tồn an toàn), gửi danh sách qua Zalo | 1 | Giảm hết hàng và tồn thừa | Sau go-live |
| B2 | Lô cận date → tạo flash sale/giảm giá 1 chạm, không bán dưới vốn | 0,5 | Giảm hàng hết hạn (tiền thật) | Làm nếu còn công |
| B3 | Tem mã vạch nội bộ Code128 cho SP không có mã, in qua máy in đã có | 0,5 | Quét nhanh, bớt gõ tìm | Sau go-live (N-08) |
| B4 | Nhập hàng bằng chụp/đọc phiếu NCC (OCR) | 3+ | Giảm gõ tay | Không khuyến nghị (chưa đủ chính xác) |
| B5 | Cảnh báo giá nhập tăng/giảm so với lần trước khi nhập kho | 0,5 | Phát hiện NCC tăng giá | Sau go-live |

## C. Bán hàng & doanh thu
| ID | Tính năng | Công | Lợi ích | Gợi ý |
|---|---|---|---|---|
| C1 | Nhắc mua lại sữa/bỉm theo chu kỳ của từng khách (Zalo/Messenger trong cửa sổ cho phép, hoặc danh sách gọi) | 1,5 | Tăng đơn lặp, đặc thù mẹ & bé | Sau go-live |
| C2 | Liên kết giới thiệu/mã giới thiệu bạn bè (thưởng điểm) | 1 | Khách mới giá rẻ | Sau go-live |
| C3 | Combo/bán kèm gợi ý ở checkout web ("mua bỉm kèm khăn ướt") | 1 | Tăng giá trị đơn | Sau go-live |
| C4 | Đặt trước hàng sắp về (pre-order) | 1,5 | Giữ khách khi hết hàng | Chưa cần |
| C5 | Tích hợp ship GHN/GHTK in vận đơn | 3 | In vận đơn (shop không thu phí ship) | Chưa cần (A10) |

## D. Tiền & kiểm soát
| ID | Tính năng | Công | Lợi ích | Gợi ý |
|---|---|---|---|---|
| D1 | Nhật ký thao tác (audit): sửa giá, hủy đơn, xóa lô, chỉnh tồn; ai/lúc nào | 0,5 | Chống sai sót/gian lận | Trước go-live (rẻ) |
| D2 | Cảnh báo bán dưới giá vốn tại POS, chặn nếu không phải chủ shop | 0,5 | Bảo vệ lãi | Trước go-live |
| D3 | Phân quyền theo hạn mức giảm giá tay (nhân viên ≤ X%) | 0,5 | Kiểm soát giảm giá | Sau go-live |
| D4 | Xuất file kế toán/thuế (doanh thu theo ngày, theo phương thức) | 1 | Làm sổ sách dễ | Khi có yêu cầu |

## E. Tối ưu kỹ thuật & rủi ro
| ID | Việc | Công | Lợi ích | Gợi ý |
|---|---|---|---|---|
| E1 | Giản lược tích điểm lúc go-live: bỏ hạng tự động và hết hạn điểm (job) | −0,5 | Ít cấu hình, ít bug | Làm ngay (giảm việc) |
| E2 | Backup tự động ra R2 + thử khôi phục hằng tuần, báo Zalo nếu thất bại | 0,5 | Không mất dữ liệu | Trước go-live |
| E3 | Giám sát đơn giản: uptime ping + cảnh báo Zalo khi API/DB lỗi, hàng đợi outbox/print kẹt | 0,5 | Biết sự cố trước khách | Trước go-live |
| E4 | Màn hình "Sức khỏe hệ thống" (agent in online, thông báo DEAD, SePay lỗi) | 0,5 | Chủ shop tự thấy lỗi | Sau go-live |

## Gói đề xuất
- **Gói 1 "Trước go-live" (≈ 2,5 ngày công, đã trừ E1):** A1, A2, A3, D1, D2, E1, E2, E3. Đây là phần đáng làm nhất cho vận hành đơn giản và an toàn, nhưng cộng vào lịch đã vượt biên; cần chuyển tương ứng hạng mục khác sau go-live (xem plan).
- **Gói 2 "Tuần đầu sau go-live" (≈ 4 ngày):** A4, B1, B2, B3, B5, E4.
- **Gói 3 "Tăng doanh thu" (≈ 3,5 ngày):** C1, C2, C3.
