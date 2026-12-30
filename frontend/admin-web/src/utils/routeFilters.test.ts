import { describe, expect, it, vi } from 'vitest'
import { readQueryString, replaceRouteQuery } from './routeFilters'

describe('readQueryString', () => {
  it('reads string and array query values', () => {
    const route = { query: { a: '1', b: ['2', '3'] } } as never
    expect(readQueryString(route, 'a')).toBe('1')
    expect(readQueryString(route, 'b')).toBe('2')
    expect(readQueryString(route, 'missing')).toBe('')
  })
})

describe('replaceRouteQuery', () => {
  it('skips replace when query unchanged', () => {
    const replace = vi.fn()
    const route = { query: { channel_id: 'x' } } as never
    const router = { replace } as never
    replaceRouteQuery(router, route, { channel_id: 'x' })
    expect(replace).not.toHaveBeenCalled()
  })

  it('sets and removes keys', () => {
    const replace = vi.fn()
    const route = { query: { channel_id: 'old', keep: '1' } } as never
    const router = { replace } as never
    replaceRouteQuery(router, route, { channel_id: 'new' })
    expect(replace).toHaveBeenCalledWith({
      query: { channel_id: 'new', keep: '1' }
    })
  })
})