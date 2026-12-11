# SEO và thương hiệu Sỹ Mai Shop

Phạm vi: storefront https://symaishop.com (Astro SSG). Tài liệu này gồm phần kỹ thuật đã làm trong code và các việc **chủ shop tự làm** để lên top tìm kiếm (đặc biệt tìm kiếm địa phương ở Yên Thành).

> Kỳ vọng thực tế: web mới thường cần 4–12 tuần để Google lập chỉ mục và xếp hạng ổn định. "Top" cho cụm từ có địa phương (vd "sữa bỉm Yên Thành") khả thi nhanh nhất qua **Google Business Profile**, không phải qua website.

## 1. Đã làm trong code

| Hạng mục | Vị trí |
|---|---|
| title/description theo trang, canonical, hreflang `vi`/`x-default` | `src/layouts/Base.astro` |
| Open Graph + Twitter card (ảnh 1200×630 có logo), `og:type=article` cho bài kiến thức | `Base.astro`, `public/og-default.png` |
| JSON-LD: Store (địa chỉ, SĐT, giờ mở cửa, sameAs, hasMap), WebSite + SearchAction, Product + Offer (giá, tồn, ship, đổi trả), BreadcrumbList, Article | `src/lib/seo.ts`, các trang |
| `sitemap-index.xml` tự sinh (loại trang giỏ/tra cứu/điểm), `robots.txt` | `astro.config.mjs`, `public/robots.txt` |
| URL slug tiếng Việt không dấu (`/san-pham/sua-meiji-so-0-800g`) | API trả `slug` |
| Trang 404 có ô tìm kiếm, `noindex` | `src/pages/404.astro` |
| Ảnh webp + `srcset`, `loading=lazy`, kích thước cố định (CLS), font self-host preload | components |
| Logo/favicon/manifest | `public/`, nguồn ở `design/brand/` |

Trang người dùng (giỏ, đặt hàng thành công, tra cứu đơn, điểm, so sánh) có `noindex`.

Kiểm tra sau khi deploy:
- Rich Results Test: https://search.google.com/test/rich-results (dán URL một trang sản phẩm, trang chủ, một bài kiến thức).
- PageSpeed Insights: https://pagespeed.web.dev (mục tiêu mobile: LCP < 2,5s, CLS < 0,1).
- Facebook Sharing Debugger (https://developers.facebook.com/tools/debug/) bấm "Scrape Again" để làm mới ảnh chia sẻ cũ; Zalo tự cập nhật sau vài giờ.

## 2. Google Search Console (làm ngay, ~15 phút)

1. Vào https://search.google.com/search-console, đăng nhập Gmail của shop.
2. Chọn **Domain** (không chọn URL prefix), nhập `symaishop.com`.
3. Google đưa 1 bản ghi **TXT** (`google-site-verification=...`). Vào Cloudflare → `symaishop.com` → **DNS → Records → Add record**: Type `TXT`, Name `@`, Content dán đúng chuỗi, **Proxy không áp dụng với TXT**. Lưu rồi bấm **Verify** ở Search Console (nếu chưa được, đợi vài phút).
4. Menu **Sitemaps** → nhập `sitemap-index.xml` → Submit. Trạng thái "Thành công" là đạt.
5. Menu **Kiểm tra URL**: dán `https://symaishop.com/` → "Yêu cầu lập chỉ mục". Làm tương tự cho 5–10 trang chính (danh mục, khuyến mãi, giới thiệu, vài sản phẩm bán chạy).
6. Mỗi tuần xem **Hiệu suất** (truy vấn, trang) và **Lập chỉ mục trang** (lỗi). Sitemap tự cập nhật mỗi lần web build lại (build đêm).

Tương tự có thể đăng ký Bing Webmaster Tools (nhập lại từ Search Console, 2 phút).

## 3. Google Business Profile (quan trọng nhất cho Yên Thành)

Đây là thứ giúp shop hiện trên Google Maps và khung "gần bạn" khi mẹ bỉm tìm "sữa bỉm gần đây".

1. https://business.google.com → **Thêm doanh nghiệp** → tên **Sỹ Mai Shop** (đúng tên trên bảng hiệu, không nhồi từ khóa).
2. Loại hình chính: **Cửa hàng đồ dùng cho trẻ em** (Baby store). Loại phụ: Cửa hàng sữa/Cửa hàng tạp hóa nếu có.
3. Địa chỉ: Thị Tứ Thọ Thành, Xã Thọ Thành, Yên Thành, Nghệ An. Ghim đúng vị trí trên bản đồ. Bật **phục vụ khu vực**: Yên Thành và các xã lân cận (nếu giao hàng).
4. SĐT `0965 789 728`, website `https://symaishop.com`, giờ mở cửa `07:00–21:30` mọi ngày.
5. Xác minh (video hoặc bưu thiếp/điện thoại tùy Google yêu cầu): quay cửa hàng, bảng hiệu, quầy hàng.
6. Thêm **ít nhất 10 ảnh thật**: mặt tiền, quầy sữa, quầy bỉm, chủ shop, hàng date mới. Ảnh thật hiệu quả hơn ảnh stock. Dùng logo mới (`design/brand/logo-red-on-white.png`) làm ảnh đại diện và ảnh bìa dùng `og-default.png`.
7. Mô tả (750 ký tự): chính hãng, date xa, giao tận nơi miễn phí trong Yên Thành, nhận đặt qua Zalo.
8. Thêm **sản phẩm** (6–10 mặt hàng bán chạy kèm giá) và đăng **bài cập nhật** mỗi tuần (khuyến mãi, hàng mới về).
9. **Xin đánh giá 5 sao**: gửi link đánh giá cho khách quen qua Zalo, mục tiêu 20 đánh giá trong 2 tháng đầu. Luôn trả lời đánh giá.
10. **NAP nhất quán**: Tên, Địa chỉ, SĐT phải giống hệt ở Google, website, Facebook, Zalo OA, hóa đơn.

## 4. Từ khóa và kế hoạch nội dung

Nhóm từ khóa theo ý định mua (ưu tiên làm trang/bài trước):

| Nhóm | Ví dụ | Trang đích |
|---|---|---|
| Địa phương | sữa bỉm Yên Thành, cửa hàng mẹ và bé Yên Thành, mua sữa Nghệ An | Trang chủ, Giới thiệu, Google Business |
| Sản phẩm + hãng | sữa Meiji số 0 800g, bỉm Bobby size M, sữa Morinaga số 1 | Trang sản phẩm |
| Danh mục | sữa bột cho bé 6–12 tháng, bỉm quần size L | `/danh-muc` |
| Câu hỏi của mẹ | chọn size bỉm theo cân nặng, bảo quản sữa sau khi mở lon, Meiji hay Morinaga | Bài `/kien-thuc/...` |

Kế hoạch bài viết (1–2 bài/tuần, 600–1000 chữ, có ảnh thật, mỗi bài link tới 2–3 sản phẩm liên quan):
1. Bảng chọn size bỉm theo cân nặng (đã có, bổ sung bảng).
2. So sánh sữa Nhật: Meiji, Morinaga, Glico.
3. Cách đọc hạn sử dụng và số lô trên lon sữa.
4. Bé táo bón khi đổi sữa công thức: nên làm gì.
5. Thực đơn ăn dặm 7 ngày cho bé 6 tháng.
6. Combo bỉm tiết kiệm theo thùng.

Mẹo: tên sản phẩm trong hệ thống nên có dạng "Hãng + dòng + số + quy cách" (vd "Sữa Meiji số 0 800g") vì đó là cách mẹ gõ tìm; mô tả sản phẩm nên có 2–3 câu riêng, không sao chép nguyên văn nhà sản xuất.

## 5. Tín hiệu bên ngoài (làm dần)

- Đăng link website ở **Facebook fanpage/trang "Nguyễn Mai"** (mục Giới thiệu, nút "Mua ngay"), Zalo OA/Zalo cá nhân (mục tiểu sử), tem/hóa đơn (đã có QR).
- Đăng sản phẩm mới + link lên nhóm mẹ bỉm sữa địa phương (đúng quy định nhóm).
- Nhờ trang tin/cộng đồng Yên Thành nhắc đến cửa hàng kèm link.

## 6. Việc cần chủ shop cung cấp

- Link Facebook thật và username Messenger (đang dùng `m.me/symaishop` tạm) để điền vào `sameAs` và nút chat.
- Tọa độ/liên kết Google Maps của shop sau khi tạo Business Profile (đặt `PUBLIC_SHOP_MAPS_URL`).
- Ảnh cửa hàng thật để thay ảnh minh họa.
