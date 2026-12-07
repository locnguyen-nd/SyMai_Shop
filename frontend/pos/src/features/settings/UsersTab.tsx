import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Badge, Card, CardHeader } from '../../components/Card'
import { Button } from '../../components/Button'
import { DataTable, type Column } from '../../components/DataTable'
import { TextField } from '../../components/Field'
import { ROLE_LABEL, type Role } from '../../auth/roles'
import { formatDateTime } from '../../lib/format'
import { Modal } from '../pos/Modal'
import { unwrap, type Schemas } from '@symai/api'
import { api } from '../../lib/api'
import { call, errMsg } from '../admin/http'
import { Notice } from '../admin/ui'
import { getDeviceToken, setDeviceToken } from '../pin-login/device'

type UserRow = Schemas['User'] & { id: number; username: string; full_name: string; role: Role }
const isLocked = (u: UserRow) => !!u.pin_locked_until && new Date(u.pin_locked_until).getTime() > Date.now()
interface DeviceRow { id: number; name: string; created_at: string }

export const isValidPin = (p: string) => /^\d{4,6}$/.test(p)

export function UsersTab({ pinMax, lockMin }: { pinMax: number; lockMin: number }) {
  const qc = useQueryClient()
  const [target, setTarget] = useState<UserRow | null>(null)
  const [pin, setPin] = useState('')
  const [msg, setMsg] = useState<string>()
  const users = useQuery({ queryKey: ['users'], queryFn: async () => (await unwrap(api.GET('/users'))) as UserRow[] })
  const devices = useQuery({ queryKey: ['devices'], queryFn: () => call<{ items: DeviceRow[] }>('GET', '/auth/devices') })
  const setPinM = useMutation({
    mutationFn: () => unwrap(api.PUT('/users/{id}/pin', { params: { path: { id: target!.id } }, body: { pin } })),
    onSuccess: () => { setMsg(`Đã đặt PIN cho ${target!.full_name}`); setTarget(null); setPin(''); void qc.invalidateQueries({ queryKey: ['users'] }) },
  })
  const unlock = useMutation({
    mutationFn: (id: number) => unwrap(api.POST('/users/{id}/pin/unlock', { params: { path: { id } } })),
    onSuccess: () => { setMsg('Đã mở khóa PIN'); void qc.invalidateQueries({ queryKey: ['users'] }) },
  })
  const revoke = useMutation({
    mutationFn: (id: number) => call('DELETE', `/auth/devices/${id}`),
    onSuccess: () => { setMsg('Đã thu hồi thiết bị'); void qc.invalidateQueries({ queryKey: ['devices'] }) },
  })
  const trust = useMutation({
    mutationFn: () => call<{ device_token: string }>('POST', '/auth/devices', { body: { name: `${navigator.platform || 'Thiết bị'} ${new Date().toLocaleDateString('vi-VN')}` } }),
    onSuccess: (r) => { setDeviceToken(r.device_token); setMsg('Đã tin cậy thiết bị này — nhân viên có thể đăng nhập bằng PIN'); void qc.invalidateQueries({ queryKey: ['devices'] }) },
  })
  const cols: Column<UserRow>[] = [
    { key: 'n', header: 'Họ tên', card: 'title', cell: (u) => u.full_name },
    { key: 'u', header: 'Tên đăng nhập', card: 'subtitle', cell: (u) => u.username },
    { key: 'r', header: 'Vai trò', card: 'aside', cell: (u) => <Badge tone={u.role === 'OWNER' ? 'brand' : 'neutral'}>{ROLE_LABEL[u.role]}</Badge> },
    { key: 'p', header: 'PIN', cell: (u) => (isLocked(u) ? <Badge tone="danger">Đang khóa</Badge> : u.has_pin ? 'Đã đặt' : 'Chưa đặt') },
  ]
  const dcols: Column<DeviceRow>[] = [
    { key: 'n', header: 'Thiết bị', card: 'title', cell: (d) => d.name },
    { key: 'c', header: 'Đăng ký lúc', card: 'subtitle', cell: (d) => formatDateTime(d.created_at) },
  ]
  return (
    <div className="flex flex-col gap-4">
      {msg && <Notice tone="ok">{msg}</Notice>}
      <Card>
        <CardHeader title="Người dùng" />
        <DataTable label="Người dùng" rows={users.data} columns={cols} rowKey={(u) => u.id} loading={users.isLoading} error={users.error}
          actions={(u) => (
            <>
              {isLocked(u) && <Button variant="secondary" onClick={() => unlock.mutate(u.id)} loading={unlock.isPending && unlock.variables === u.id}>Mở khóa</Button>}
              <Button variant="secondary" onClick={() => { setPin(''); setPinM.reset(); setTarget(u) }}>{u.has_pin ? 'Đổi PIN' : 'Đặt PIN'}</Button>
            </>
          )} />
        <p className="mt-3 text-sm text-muted">PIN 4–6 chữ số, chỉ dùng trên thiết bị đã tin cậy. Sai {pinMax} lần sẽ khóa {lockMin} phút; đặt lại PIN sẽ mở khóa. Chủ shop luôn đăng nhập được bằng mật khẩu.</p>
      </Card>
      <Card>
        <CardHeader title="Thiết bị tin cậy" actions={<Button onClick={() => trust.mutate()} loading={trust.isPending} disabled={!!getDeviceToken()}>{getDeviceToken() ? 'Thiết bị này đã tin cậy' : 'Tin cậy thiết bị này'}</Button>} />
        {trust.error && <Notice tone="error">{errMsg(trust.error)}</Notice>}
        <DataTable label="Thiết bị tin cậy" rows={devices.data?.items} columns={dcols} rowKey={(d) => d.id} loading={devices.isLoading} error={devices.error} empty="Chưa có thiết bị nào"
          actions={(d) => <Button variant="danger" onClick={() => revoke.mutate(d.id)} loading={revoke.isPending && revoke.variables === d.id}>Thu hồi</Button>} />
      </Card>
      <Modal open={!!target} title={`PIN — ${target?.full_name ?? ''}`} onClose={() => setTarget(null)}>
        <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); if (isValidPin(pin)) setPinM.mutate() }}>
          <TextField label="PIN mới (4–6 chữ số)" inputMode="numeric" type="password" autoComplete="new-password" maxLength={6} value={pin} onChange={(e) => setPin(e.target.value.replace(/\D/g, ''))} error={pin && !isValidPin(pin) ? 'PIN gồm 4–6 chữ số' : undefined} />
          {setPinM.error && <Notice tone="error">{errMsg(setPinM.error)}</Notice>}
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setTarget(null)}>Hủy</Button>
            <Button type="submit" loading={setPinM.isPending} disabled={!isValidPin(pin)}>Lưu PIN</Button>
          </div>
        </form>
      </Modal>
    </div>
  )
}
