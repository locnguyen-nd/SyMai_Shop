import { describe, expect, it } from 'vitest'
import { canImport } from './logic'

const ok = [{ check: 'Tồn', expected: '1', actual: '1', ok: true }]
describe('canImport', () => {
  it('cần lần dry_run gần nhất SUCCEEDED và mọi đối soát khớp', () => {
    expect(canImport(undefined)).toBe(false)
    expect(canImport([{ id: 1, step: 'validate', status: 'SUCCEEDED' }])).toBe(false)
    expect(canImport([{ id: 1, step: 'dry_run', status: 'SUCCEEDED', reconciliation: ok }])).toBe(true)
    expect(canImport([{ id: 1, step: 'dry_run', status: 'SUCCEEDED', reconciliation: [...ok, { check: 'Nợ', ok: false }] }])).toBe(false)
    expect(canImport([{ id: 1, step: 'dry_run', status: 'SUCCEEDED', reconciliation: ok }, { id: 2, step: 'dry_run', status: 'RUNNING' }])).toBe(false)
  })
})
