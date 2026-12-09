import { ApiError, unwrap, type paths } from '@symai/api'
import { api } from '../../lib/api'

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
type Raw = {
  request: (method: Method, url: string, init?: { body?: unknown; headers?: Record<string, string> }) => Promise<{ data?: unknown; error?: unknown; response: Response }>
}

/**
 * Cầu nối cho các endpoint admin mà openapi chưa mô tả schema response (CRUD marketing, báo cáo...).
 * Chạy trên cùng client có kiểu `api` (Bearer + tự refresh 401 + ApiError) — không còn fetch riêng.
 * Endpoint đã có schema (settings, users, migrate, stock-value...) hãy gọi thẳng `api.GET/PATCH/...` + `unwrap`.
 */
export async function call<T = unknown>(
  method: Method,
  path: string,
  opts: { body?: unknown; idempotencyKey?: string; headers?: Record<string, string> } = {},
): Promise<T> {
  const headers = { ...opts.headers }
  if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey
  const data = await unwrap((api as unknown as Raw).request(method, path, { body: opts.body, headers }))
  return data as T
}

/** Khóa đường dẫn hợp lệ theo spec — dùng cho helper có kiểu. */
export type ApiPath = keyof paths

/** Thông báo tiếng Việt cho mã lỗi nghiệp vụ lô 5–6 (backend trả câu tiếng Anh ở `detail`). */
export const CODE_MESSAGE: Record<string, string> = {
  PROMOTION_OVERLAP: 'Đã có chương trình khác cùng mức ưu tiên áp cho sản phẩm này trong khoảng thời gian đó. Đổi giờ hoặc bỏ sản phẩm trùng.',
  PROMOTION_IN_USE: 'Chương trình đã có đơn nên không đổi được giá, sản phẩm hay thời gian bắt đầu. Chỉ được kéo dài/rút ngắn hoặc tắt.',
  VOUCHER_IN_USE: 'Voucher đã được dùng nên không đổi mã hoặc loại. Hãy tắt voucher rồi tạo mã mới.',
  LIMIT_BELOW_USED: 'Tổng số lượt không được nhỏ hơn số lượt đã dùng.',
  CODE_EXISTS: 'Mã này đã tồn tại.',
  SLUG_EXISTS: 'Đường dẫn (slug) này đã được dùng.',
  CATEGORY_IN_USE: 'Danh mục đã được dùng, hãy tắt thay vì xóa.',
  STOCKTAKE_SCOPE_BUSY: 'Phạm vi này đang có phiên kiểm kho khác. Hoàn tất hoặc hủy phiên đó trước.',
  NOT_REVIEW: 'Phiên kiểm kho chưa ở bước chờ duyệt.',
  NOT_COUNTING: 'Phiên kiểm kho không còn ở trạng thái đang đếm.',
  STOCKTAKE_NOT_COUNTING: 'Phiên kiểm kho không còn ở trạng thái đang đếm.',
  PRODUCT_OUT_OF_SCOPE: 'Sản phẩm này nằm ngoài phạm vi phiên kiểm kho.',
  STOCKTAKE_NOT_CANCELLABLE: 'Phiên đã duyệt hoặc đã hủy nên không hủy được nữa.',
  INSUFFICIENT_POINTS: 'Khách không đủ điểm để đổi.',
  AMOUNT_EXCEEDS_DEBT: 'Số tiền lớn hơn công nợ còn lại.',
  SUPPLIER_HAS_DEBT: 'Nhà cung cấp còn công nợ. Thanh toán hết nợ rồi mới xóa được.',
  CUSTOMER_HAS_DEBT: 'Khách còn công nợ. Thu hết nợ rồi mới xóa được.',
  LAST_OWNER: 'Không thể khóa hoặc hạ quyền chủ shop cuối cùng.',
}

export const errMsg = (e: unknown) => {
  if (e instanceof ApiError && CODE_MESSAGE[e.code]) return CODE_MESSAGE[e.code]
  return e instanceof Error ? e.message : 'Có lỗi xảy ra'
}
