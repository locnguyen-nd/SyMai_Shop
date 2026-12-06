/** Thông tin liên hệ lưu cho lần sau (wireframes mục 3) + đơn vừa đặt cho trang thành công. */
const CONTACT = 'symai.contact.v1'
const LAST_ORDER = 'symai.lastOrder.v1'

export interface Contact {
  name: string
  phone: string
  address: string
  fulfillment: 'DELIVERY' | 'PICKUP'
  payment: 'COD' | 'BANK_TRANSFER'
}

export function loadContact(): Partial<Contact> {
  try {
    return JSON.parse(localStorage.getItem(CONTACT) ?? '{}')
  } catch {
    return {}
  }
}
export function saveContact(c: Contact) {
  try {
    localStorage.setItem(CONTACT, JSON.stringify(c))
  } catch {
    /* ignore */
  }
}
export function saveLastOrder(o: unknown) {
  try {
    sessionStorage.setItem(LAST_ORDER, JSON.stringify(o))
  } catch {
    /* ignore */
  }
}
export function loadLastOrder<T>(): T | null {
  try {
    const v = sessionStorage.getItem(LAST_ORDER)
    return v ? (JSON.parse(v) as T) : null
  } catch {
    return null
  }
}

const VOUCHERS = 'symai.vouchers.v1'
export function loadSavedVouchers(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(VOUCHERS) ?? '[]')
    return Array.isArray(v) ? v : []
  } catch {
    return []
  }
}
export function saveVoucher(code: string) {
  const list = [...new Set([...loadSavedVouchers(), code])]
  try {
    localStorage.setItem(VOUCHERS, JSON.stringify(list))
  } catch {
    /* ignore */
  }
  return list
}

/** Kết quả tra cứu điểm (để đổi điểm ở checkout, hết hạn 15 phút theo redeem_token). */
const REDEEM = 'symai.redeem.v1'
export interface RedeemSession {
  token: string
  balance: number
  name: string
  phone: string
  at: number
}
export function saveRedeem(r: RedeemSession) {
  try {
    sessionStorage.setItem(REDEEM, JSON.stringify(r))
  } catch {
    /* ignore */
  }
}
export function loadRedeem(): RedeemSession | null {
  try {
    const r = JSON.parse(sessionStorage.getItem(REDEEM) ?? 'null') as RedeemSession | null
    return r && Date.now() - r.at < 15 * 60_000 ? r : null
  } catch {
    return null
  }
}
