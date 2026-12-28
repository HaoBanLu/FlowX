import { describe, expect, it } from 'vitest'
import type { MenuNode } from '../stores/auth'
import { findRootMenu, firstLeafPath, menuIconName, sideMenuItems } from './menu'

function node(id: string, path: string, children: MenuNode[] = []): MenuNode {
  return { id, parent_id: null, name: id, path, icon: 'Link', sort_order: 0, children }
}

const tree = [
  node('dashboard', '/dashboard'),
  node('alliance', '/alliance', [
    node('advertisers', '/alliance/advertisers'),
    node('offers', '/alliance/offers')
  ]),
  node('system', '/system', [node('settings', '/system/settings', [node('users', '/system/users')])])
]

describe('menu helpers', () => {
  it('converts Element Plus icon names to Iconify names', () => {
    expect(menuIconName('DataAnalysis')).toBe('ep:data-analysis')
  })

  it('finds the root menu that owns a nested path', () => {
    expect(findRootMenu(tree, '/alliance/offers')?.id).toBe('alliance')
    expect(findRootMenu(tree, '/system/users')?.id).toBe('system')
    expect(findRootMenu(tree, '/missing')).toBeUndefined()
  })

  it('opens the first leaf page of a root menu', () => {
    expect(firstLeafPath(tree[0])).toBe('/dashboard')
    expect(firstLeafPath(tree[2])).toBe('/system/users')
  })

  it('shows the full tree in side mode and only the active branch in mixed mode', () => {
    expect(sideMenuItems(tree, 'side', '/alliance/offers')).toBe(tree)
    expect(sideMenuItems(tree, 'mixed', '/alliance/offers').map((item) => item.id)).toEqual([
      'advertisers',
      'offers'
    ])
    expect(sideMenuItems(tree, 'mixed', '/dashboard')).toEqual([])
  })
})
