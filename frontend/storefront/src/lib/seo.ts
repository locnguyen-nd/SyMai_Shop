import { FACEBOOK_URL, SHOP, SITE_NAME, SITE_URL, ZALO_URL } from './config'
import type { Product } from './types'

const abs = (u: string) => new URL(u, SITE_URL).toString()

/** JSON-LD Store/LocalBusiness đầy đủ (H-08): PostalAddress, điện thoại, giờ mở cửa, sameAs. */
export function storeJsonLd() {
  return {
    '@context': 'https://schema.org',
    '@type': 'Store',
    '@id': `${SITE_URL}/#store`,
    name: SITE_NAME,
    url: SITE_URL,
    image: abs('/og-default.png'),
    logo: abs('/icon-512.png'),
    description: 'Cửa hàng sữa bột, bỉm tã, đồ ăn dặm chính hãng cho mẹ và bé tại Yên Thành, Nghệ An.',
    hasMap: SHOP.mapsUrl,
    areaServed: { '@type': 'AdministrativeArea', name: `${SHOP.district}, ${SHOP.region}` },
    telephone: SHOP.hotlineIntl,
    priceRange: '₫₫',
    address: {
      '@type': 'PostalAddress',
      streetAddress: 'Thị Tứ Thọ Thành',
      addressLocality: SHOP.district,
      addressRegion: SHOP.region,
      addressCountry: 'VN',
    },
    openingHoursSpecification: [
      {
        '@type': 'OpeningHoursSpecification',
        dayOfWeek: ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'],
        opens: '07:00',
        closes: '21:30',
      },
    ],
    sameAs: [ZALO_URL, FACEBOOK_URL],
  }
}

/** WebSite + ô tìm kiếm (sitelinks search box) cho trang chủ. */
export function websiteJsonLd() {
  return {
    '@context': 'https://schema.org',
    '@type': 'WebSite',
    '@id': `${SITE_URL}/#website`,
    url: SITE_URL,
    name: SITE_NAME,
    inLanguage: 'vi-VN',
    publisher: { '@id': `${SITE_URL}/#store` },
    potentialAction: {
      '@type': 'SearchAction',
      target: { '@type': 'EntryPoint', urlTemplate: `${SITE_URL}/danh-muc?q={search_term_string}` },
      'query-input': 'required name=search_term_string',
    },
  }
}

export function breadcrumbJsonLd(items: { name: string; path: string }[]) {
  return {
    '@context': 'https://schema.org',
    '@type': 'BreadcrumbList',
    itemListElement: items.map((it, i) => ({ '@type': 'ListItem', position: i + 1, name: it.name, item: abs(it.path) })),
  }
}

/** Product JSON-LD: offer theo từng đơn vị, miễn phí ship, đổi trả 7 ngày (khớp chính sách đổi trả). */
export function productJsonLd(p: Product, validUntil: string) {
  const url = abs(`/san-pham/${p.slug}`)
  const offers = p.units.map((u) => ({
    '@type': 'Offer',
    name: u.name,
    sku: `${p.slug}-${u.unit_id}`,
    url,
    priceCurrency: 'VND',
    price: u.price,
    priceValidUntil: validUntil,
    itemCondition: 'https://schema.org/NewCondition',
    availability: u.in_stock ? 'https://schema.org/InStock' : 'https://schema.org/OutOfStock',
    seller: { '@id': `${SITE_URL}/#store` },
    shippingDetails: {
      '@type': 'OfferShippingDetails',
      shippingRate: { '@type': 'MonetaryAmount', value: 0, currency: 'VND' },
      shippingDestination: { '@type': 'DefinedRegion', addressCountry: 'VN', addressRegion: 'Nghệ An' }, // freeship trong Yên Thành
    },
    hasMerchantReturnPolicy: {
      '@type': 'MerchantReturnPolicy',
      applicableCountry: 'VN',
      returnPolicyCategory: 'https://schema.org/MerchantReturnFiniteReturnWindow',
      merchantReturnDays: 7,
      merchantReturnLink: abs('/chinh-sach/doi-tra'),
    },
  }))
  return {
    '@context': 'https://schema.org',
    '@type': 'Product',
    '@id': `${url}#product`,
    name: p.name,
    sku: p.slug,
    image: p.images.map(abs),
    description: p.description ?? p.name,
    brand: { '@type': 'Brand', name: p.brand },
    offers,
  }
}
