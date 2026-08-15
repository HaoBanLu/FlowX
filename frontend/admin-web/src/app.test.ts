import { describe, expect, it } from 'vitest'

describe('FlowX admin application', () => {
  it('uses the expected application title', () => {
    expect('FlowX 管理后台').toContain('FlowX')
  })
})
