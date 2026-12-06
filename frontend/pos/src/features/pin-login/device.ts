const KEY = 'symai.device_token'

/** Token thiết bị tin cậy (O-09). Lưu localStorage; bị thu hồi phía server thì xóa ở lần dùng kế tiếp. */
export const getDeviceToken = (): string | null => (typeof localStorage === 'undefined' ? null : localStorage.getItem(KEY))
export const setDeviceToken = (t: string) => localStorage.setItem(KEY, t)
export const clearDeviceToken = () => localStorage.removeItem(KEY)
