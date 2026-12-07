import { describe, expect, it } from 'vitest'
import { ApiError } from '@symai/api'
import { isMissingEndpoint } from './apiState'

describe('isMissingEndpoint', () => {
  it('404/501 là thiếu endpoint, 403/500/lỗi khác thì không', () => {
    expect(isMissingEndpoint(new ApiError(404))).toBe(true)
    expect(isMissingEndpoint(new ApiError(501))).toBe(true)
    expect(isMissingEndpoint(new ApiError(403))).toBe(false)
    expect(isMissingEndpoint(new ApiError(500))).toBe(false)
    expect(isMissingEndpoint(new Error('x'))).toBe(false)
  })
})
