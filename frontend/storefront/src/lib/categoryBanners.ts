export interface CategoryBanner { title?: string; image_url?: string | null; link_url?: string | null }

/** Slug danh mục mà banner trỏ tới: `/danh-muc/<slug>` hoặc `/danh-muc?category=<slug>`; không có → null. */
export function bannerCategory(link: string | null | undefined): string | null {
  if (!link) return null
  const m = /\/danh-muc\/([^/?#]+)/.exec(link) ?? /[?&]category=([^&#]+)/.exec(link)
  return m ? decodeURIComponent(m[1]) : null
}

/**
 * Banner hiển thị theo danh mục đang lọc: có chọn danh mục thì chỉ banner trỏ tới danh mục đó (tối đa 1);
 * "Tất cả" thì mọi banner có ảnh (xoay vòng trong 1 khung).
 */
export function bannersFor(all: CategoryBanner[], cat: string): CategoryBanner[] {
  const withImg = all.filter((b) => b.image_url)
  return cat ? withImg.filter((b) => bannerCategory(b.link_url) === cat).slice(0, 1) : withImg
}
