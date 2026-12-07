import { describe, expect, it } from 'vitest'
import { LABEL_COLOR_KEYS, LABEL_ICON_KEYS, colorOf, iconPath, isKnownIcon, splitCardLabels } from './index'

describe('@symai/ui', () => {
  it('7 màu theo spec, khóa lạ rơi về brand', () => {
    expect(LABEL_COLOR_KEYS).toEqual(['mint', 'brand', 'amber', 'rose', 'sky', 'violet', 'slate'])
    expect(colorOf('xyz')).toBe(colorOf('brand'))
    expect(colorOf(undefined)).toBe(colorOf('brand'))
  })
  it('mọi icon có đường vẽ; khóa lạ rơi về tag', () => {
    expect(LABEL_ICON_KEYS.length).toBeGreaterThanOrEqual(20)
    for (const k of LABEL_ICON_KEYS) expect(iconPath(k).length).toBeGreaterThan(5)
    expect(isKnownIcon('gift')).toBe(true)
    expect(isKnownIcon('nope')).toBe(false)
    expect(iconPath('nope')).toBe(iconPath('tag'))
  })
  it('splitCardLabels: tối đa 3 icon + phần dư', () => {
    const r = splitCardLabels([1, 2, 3, 4, 5])
    expect(r.shown).toEqual([1, 2, 3])
    expect(r.rest).toEqual([4, 5])
    expect(splitCardLabels(undefined)).toEqual({ shown: [], rest: [] })
  })
})
