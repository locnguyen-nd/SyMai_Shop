import { describe, expect, it } from 'vitest'
import { appendPin, fetchStaffList, isLocked, pinLogin, pinReady } from './pin'

describe('bàn phím PIN', () => {
  it('tối đa 6 số, bỏ ký tự lạ', () => {
    let p = ''
    for (const k of '12a34567') p = appendPin(p, k)
    expect(p).toBe('123456')
    expect(pinReady('123')).toBe(false)
    expect(pinReady('1234')).toBe(true)
  })
})

describe('đăng nhập PIN trên mock (O-09)', () => {
  let device = ''
  it('chỉ thiết bị đã đăng ký mới xem được danh sách nhân viên', async () => {
    await expect(fetchStaffList('khong-hop-le')).rejects.toMatchObject({ status: 401 })
    const r = await fetch('http://localhost/v1/auth/devices', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer mock.1.1' },
      body: JSON.stringify({ name: 'Quầy' }),
    })
    expect(r.status).toBe(201)
    device = ((await r.json()) as { device_token: string }).device_token
    expect((await fetchStaffList(device)).map((u) => u.full_name)).toContain('Nhân viên Lan')
  })
  it('đúng PIN → token; sai 5 lần → 423 và PIN đúng cũng bị từ chối trong thời gian khóa', async () => {
    expect((await pinLogin(2, '2468', device)).user.role).toBe('STAFF')
    for (let i = 1; i <= 4; i++) await expect(pinLogin(2, '0000', device)).rejects.toMatchObject({ status: 401 })
    const locked = await pinLogin(2, '0000', device).catch((e: unknown) => e)
    expect(isLocked(locked)).toBe(true)
    expect(isLocked(await pinLogin(2, '2468', device).catch((e: unknown) => e))).toBe(true)
  })
  it('đặt lại PIN (OWNER) mở khóa', async () => {
    const r = await fetch('http://localhost/v1/users/2/pin', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer mock.1.1' },
      body: JSON.stringify({ pin: '1357' }),
    })
    expect(r.status).toBe(204)
    expect((await pinLogin(2, '1357', device)).user.id).toBe(2)
  })
  it('thu hồi thiết bị → không đăng nhập PIN được nữa', async () => {
    const list = await (await fetch('http://localhost/v1/auth/devices', { headers: { Authorization: 'Bearer mock.1.1' } })).json() as { items: { id: number }[] }
    await fetch(`http://localhost/v1/auth/devices/${list.items[0].id}`, { method: 'DELETE', headers: { Authorization: 'Bearer mock.1.1' } })
    await expect(pinLogin(2, '1357', device)).rejects.toMatchObject({ status: 401 })
  })
})
