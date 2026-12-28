import type { MenuNode } from '../stores/auth'

export type LayoutMode = 'side' | 'mixed'

export function menuIconName(name: string) {
  return `ep:${name.replace(/([a-z])([A-Z])/g, '$1-$2').toLowerCase()}`
}

function containsPath(node: MenuNode, path: string): boolean {
  return node.path === path || node.children.some((child) => containsPath(child, path))
}

export function findRootMenu(tree: MenuNode[], path: string): MenuNode | undefined {
  return tree.find((root) => containsPath(root, path))
}

export function firstLeafPath(node: MenuNode): string {
  return node.children.length ? firstLeafPath(node.children[0]) : node.path
}

export function sideMenuItems(tree: MenuNode[], mode: LayoutMode, path: string): MenuNode[] {
  if (mode === 'side') return tree
  return findRootMenu(tree, path)?.children ?? []
}
