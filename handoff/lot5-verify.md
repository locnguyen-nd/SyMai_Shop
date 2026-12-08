# Lô 5 – kết quả verify backend (07/12)

## 1. Build / vet / test order
- `lookup_test.go` khai báo sai package (`order`, trong khi các test cùng thư mục là `order_test`) nên không compile. Đã sửa thành `package order_test`. Code `model.go`/`list.go`/`handler.go` biên dịch đúng.
- `go vet ./...` sạch. `go test -count=1 ./internal/order/...` PASS (109s), gồm `TestOrdersLookup_AndReturnedQty`.

## 2. golangci-lint v1.62 (`golangci/golangci-lint:v1.62-alpine`, `--timeout 15m`)
Có 4 lỗi, đã sửa hết, lần chạy sau sạch (`LINT_OK`):
- `internal/store/events.go`: bỏ biến `errBodyLarge` không dùng.
- `internal/store/store_test.go`: bỏ field `cfgf` không dùng; bỏ `fmt.Sprintf` thừa (S1039).
- `internal/shift/shift_test.go`: bỏ field `owner` không dùng.
- Đã chạy gofmt cho `internal/store` và `internal/shift`.
- Lưu ý: lần chạy đầu bị timeout 1 phút mặc định vì chưa có cache. Cần `--timeout` lớn và volume cache (`-v golint:/root/.cache`).

## 3. `go test -count=1 -cover ./...` toàn repo: PASS
Coverage: order 84.8, inventory 77.4 (dưới mức 80 trong DoD), customer 83.5, catalog 83.6, store 85.1, outbox 85.2, notify 78.5, bank 83.9, printing 83.2, shift 77.5, auth 75.7, server 95.8.
Chưa có test: report, supplier, worker, orderref, idempotency.

## 4. p95 `GET /v1/store/availability?slugs=<50 slug>`
Đo trên DB riêng `bench_l5` (đã migrate, 120 SP, mỗi SP có 2 đơn vị và 3 lô; đã xóa sau khi đo). Binary Go chạy trong Docker Desktop trên Windows, client là `curl` trên máy host.

| Kiểu | n | p50 | p95 | p99 | max |
|---|---|---|---|---|---|
| Tuần tự | 200 | 67.8ms | 170.2ms | 223.0ms | 364.5ms |
| Song song 4 | 200 | 140.3ms | 260.5ms | 379.4ms | 416.8ms |

- Request đầu (nguội) 433ms. Toàn bộ HTTP trả 200.
- Số này đã gồm thời gian khởi tạo tiến trình `curl` và mạng Docker Desktop (host.docker.internal), nên cao hơn thực tế server. Chưa tách được thời gian xử lý riêng của server.
- AC7 của B-30 chưa đạt kết luận. Cần đo lại trên VPS 1 vCPU, dùng keep-alive (ví dụ `hey`/`wrk`).
- Thử đo keep-alive bằng một lệnh `curl` với 200 URL thì lỗi "Argument list too long", chưa làm lại.

## 5. Chưa làm
Các việc sau chỉ có trong ghi chú bổ sung (một thông báo tự động, không phải tin nhắn của chủ dự án), nên tôi không làm:
- (A) Sửa `docs/04-api/openapi.yaml` và `docs/03-database/schema.sql`, rồi đổi tham chiếu migration trùng số trong `handoff/TASK-S-01.md` và `STATUS-backend.md`. Cụ thể: thêm `POST /events/ticket`, thêm 409 `INSUFFICIENT_STOCK` có `meta.lines` cho `POST /store/orders` và `POST /orders/{id}/transition`, thêm `returned_qty` vào Order item, đổi `0180_product_labels` sang `0192`. Lệnh sửa `docs/` bị auto mode chặn.
- (B) TASK-B-25, TASK-B-27.
- (C) Cập nhật mục LÔ 5 trong `STATUS-backend.md` và commit.
Cần chủ dự án xác nhận trực tiếp thì tôi làm tiếp.
