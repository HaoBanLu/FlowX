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
    ui.visit({ path: '/alliance/advertisers', title: '广告主', name: 'AdvertisersView' })
    ui.visit({ path: '/alliance/offers', title: '推广活动', name: 'OffersView' })
    expect(ui.cachedNames).toEqual(['DashboardView', 'AdvertisersView', 'OffersView'])

    ui.close('/alliance/advertisers')
    expect(ui.cachedNames).toEqual(['DashboardView', 'OffersView'])

    ui.evicted = 'OffersView'
    expect(ui.cachedNames).toEqual(['DashboardView'])
  })

  it('keeps the pinned dashboard tab when closing all tabs', () => {
    const ui = useUiStore()
    ui.initialize('user-a')
    ui.visit({ path: '/data/clicks', title: '点击明细', name: 'ClicksView' })
    ui.closeAll()
    expect(ui.visited.map((item) => item.path)).toEqual(['/dashboard'])
  })
})
