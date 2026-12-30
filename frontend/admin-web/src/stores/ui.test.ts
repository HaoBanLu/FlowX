import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useUiStore } from './ui'

function memoryStorage() {
  const values = new Map<string, string>()
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    removeItem: (key: string) => void values.delete(key),
    clear: () => values.clear()
  }
}

describe('ui store', () => {
  beforeEach(() => {
    vi.stubGlobal('localStorage', memoryStorage())
    vi.stubGlobal('document', { documentElement: { classList: { toggle: vi.fn() } } })
    setActivePinia(createPinia())
  })

  it('defaults to the mixed layout and persists the choice per user', () => {
    const ui = useUiStore()
    ui.initialize('user-a')
    expect(ui.layoutMode).toBe('mixed')
    ui.toggleLayout()
    expect(ui.layoutMode).toBe('side')

    ui.initialize('user-b')
    expect(ui.layoutMode).toBe('mixed')
    ui.initialize('user-a')
    expect(ui.layoutMode).toBe('side')
  })

  it('caches only pages that are open as tabs', () => {
    const ui = useUiStore()
    ui.initialize('user-a')
    ui.visit({ path: '/distribution/customers', title: '客户', name: 'CustomersView' })
    ui.visit({
      path: '/distribution/links',
      fullPath: '/distribution/links?channel_id=abc',
      title: '推广链接',
      name: 'LinksView'
    })
    expect(ui.cachedNames).toEqual(['DashboardView', 'CustomersView', 'LinksView'])

    ui.close('/distribution/customers')
    expect(ui.cachedNames).toEqual(['DashboardView', 'LinksView'])

    ui.evicted = 'LinksView'
    expect(ui.cachedNames).toEqual(['DashboardView'])
  })

  it('updates fullPath when revisiting the same path', () => {
    const ui = useUiStore()
    ui.initialize('user-a')
    ui.visit({ path: '/distribution/links', fullPath: '/distribution/links', title: '推广链接' })
    ui.visit({
      path: '/distribution/links',
      fullPath: '/distribution/links?channel_id=xyz',
      title: '推广链接'
    })
    expect(ui.visited.find((item) => item.path === '/distribution/links')?.fullPath).toBe(
      '/distribution/links?channel_id=xyz'
    )
  })

  it('keeps the pinned dashboard tab when closing all tabs', () => {
    const ui = useUiStore()
    ui.initialize('user-a')
    ui.visit({ path: '/distribution/clicks', title: '访问明细', name: 'ClicksView' })
    ui.closeAll()
    expect(ui.visited.map((item) => item.path)).toEqual(['/dashboard'])
  })
})
