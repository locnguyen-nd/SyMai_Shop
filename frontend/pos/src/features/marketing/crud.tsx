import { useState, type ReactNode } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '../../components/Button'
import { Card, CardHeader } from '../../components/Card'
import { DataTable, type Column } from '../../components/DataTable'
import { Modal } from '../pos/Modal'
import { call, errMsg } from '../admin/http'
import { Notice } from '../admin/ui'

export interface FormCtx<T> {
  value: T
  set: (patch: Partial<T>) => void
  isNew: boolean
}

/**
 * Danh sách + hộp thoại thêm/sửa/xóa dùng chung cho các tab marketing.
 * `idKey` là khóa trong URL (id | code | slug). Lỗi 422 của mock hiện trong hộp thoại.
 */
export function CrudTab<T extends Record<string, unknown>>({
  name, title, idKey, columns, blank, form, addLabel, canSave, wide, filter, toInput, saver,
}: {
  name: string
  title: string
  idKey: string
  columns: Column<T>[]
  blank: () => T
  form: (ctx: FormCtx<T>) => ReactNode
  addLabel: string
  canSave?: (v: T) => boolean
  wide?: boolean
  filter?: (r: T) => boolean
  /** Chuyển bản ghi sang body theo schema input (backend cấm trường lạ). */
  toInput?: (v: T, isNew: boolean) => unknown
  /** Thay hoàn toàn bước lưu (vd. bài viết lên lịch gọi thêm /publish). */
  saver?: (v: T, isNew: boolean) => Promise<unknown>
}) {
  const qc = useQueryClient()
  const [editing, setEditing] = useState<{ value: T; isNew: boolean } | null>(null)
  const [notice, setNotice] = useState<string>()
  const list = useQuery({ queryKey: ['admin', name], queryFn: () => call<{ items: T[] } | T[]>('GET', `/admin/${name}?limit=500`) })
  const save = useMutation({
    mutationFn: ({ value, isNew }: { value: T; isNew: boolean }) => {
      if (saver) return saver(value, isNew)
      const body = toInput ? toInput(value, isNew) : value
      return isNew ? call('POST', `/admin/${name}`, { body }) : call('PUT', `/admin/${name}/${encodeURIComponent(String(value[idKey]))}`, { body })
    },
    onSuccess: () => {
      setEditing(null)
      setNotice('Đã lưu')
      void qc.invalidateQueries({ queryKey: ['admin', name] })
    },
  })
  const del = useMutation({
    mutationFn: (v: T) => call('DELETE', `/admin/${name}/${encodeURIComponent(String(v[idKey]))}`),
    onSuccess: () => {
      setEditing(null)
      setNotice('Đã xóa')
      void qc.invalidateQueries({ queryKey: ['admin', name] })
    },
  })
  const all = list.data ? (Array.isArray(list.data) ? list.data : list.data.items) : undefined
  const rows = all ? (filter ? all.filter(filter) : all) : undefined
  const open = (value: T, isNew: boolean) => {
    save.reset()
    del.reset()
    setNotice(undefined)
    setEditing({ value, isNew })
  }
  return (
    <Card>
      <CardHeader title={title} actions={<Button onClick={() => open(blank(), true)}>{addLabel}</Button>} />
      {notice && <div className="mb-3"><Notice tone="ok">{notice}</Notice></div>}
      <DataTable label={title} rows={rows} columns={columns} rowKey={(r) => String(r[idKey])} loading={list.isLoading} error={list.error} onRetry={() => void list.refetch()} onRowClick={(r) => open(r, false)} empty="Chưa có mục nào" />
      <Modal open={!!editing} title={editing?.isNew ? addLabel : `Sửa — ${title}`} onClose={() => setEditing(null)} wide={wide}>
        {editing && (
          <form
            className="flex flex-col gap-4 p-4"
            onSubmit={(e) => {
              e.preventDefault()
              save.mutate(editing)
            }}
          >
            {form({ value: editing.value, isNew: editing.isNew, set: (p) => setEditing({ ...editing, value: { ...editing.value, ...p } }) })}
            {(save.error || del.error) && <Notice tone="error">{errMsg(save.error ?? del.error)}</Notice>}
            <div className="flex flex-wrap justify-end gap-2">
              {!editing.isNew && <Button variant="danger" onClick={() => del.mutate(editing.value)} loading={del.isPending}>Xóa</Button>}
              <Button variant="secondary" onClick={() => setEditing(null)}>Hủy</Button>
              <Button type="submit" loading={save.isPending} disabled={canSave ? !canSave(editing.value) : false}>Lưu</Button>
            </div>
          </form>
        )}
      </Modal>
    </Card>
  )
}
