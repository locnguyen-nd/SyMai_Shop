import { describe, expect, it } from 'vitest'
import { diff, mismatches } from './reconcile'

describe('đối soát migrate', () => {
  it('phát hiện chênh lệch tồn kho', () => {
    const rows = [{ metric: 'Điểm', source: 10, imported: 10 }, { metric: 'Tồn', source: 1284, imported: 1282 }]
    expect(diff(rows[1])).toBe(-2)
    expect(mismatches(rows).map((r) => r.metric)).toEqual(['Tồn'])
  })
})
