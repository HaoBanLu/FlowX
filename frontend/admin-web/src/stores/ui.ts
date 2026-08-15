import { defineStore } from 'pinia'
export interface VisitedView {
  path: string
  title: string
  pinned?: boolean
}
const maxVisitedTabs = 12
const fallbackTabs: VisitedView[] = [{ path: '/dashboard', title: '工作台', pinned: true }]
function read<T>(key: string, fallback: T): T {
  try {
    return JSON.parse(localStorage.getItem(key) || '') as T
  } catch {
    return fallback
  }
}

export const useUiStore = defineStore('ui', {
  state: () => ({
    userKey: 'guest',
    collapsed: false,
    mobileOpen: false,
    dark: false,
    visited: [...fallbackTabs]
  }),
  actions: {
    initialize(userId?: string) {
      this.userKey = userId || 'guest'
      this.collapsed = read(`flowx:${this.userKey}:collapsed`, false)
      this.dark = read(`flowx:${this.userKey}:dark`, false)
      this.visited = read(`flowx:${this.userKey}:tabs`, fallbackTabs)
      this.applyTheme()
    },
    save(key: string, value: unknown) {
      localStorage.setItem(`flowx:${this.userKey}:${key}`, JSON.stringify(value))
    },
    toggleCollapsed() {
      this.collapsed = !this.collapsed
      this.save('collapsed', this.collapsed)
    },
    toggleDark() {
      this.dark = !this.dark
      this.applyTheme()
      this.save('dark', this.dark)
    },
    applyTheme() {
      document.documentElement.classList.toggle('dark', this.dark)
    },
    visit(view: VisitedView) {
      const existing = this.visited.find((item) => item.path === view.path)
      if (existing) existing.title = view.title
      else {
        while (this.visited.length >= maxVisitedTabs) {
          const removable = this.visited.findIndex((item) => !item.pinned)
          if (removable < 0) break
          this.visited.splice(removable, 1)
        }
        this.visited.push(view)
      }
      this.save('tabs', this.visited)
    },
    close(path: string) {
      this.visited = this.visited.filter((item) => item.pinned || item.path !== path)
      this.save('tabs', this.visited)
    },
    closeOthers(path: string) {
      this.visited = this.visited.filter((item) => item.pinned || item.path === path)
      this.save('tabs', this.visited)
    },
    closeAll() {
      this.visited = this.visited.filter((item) => item.pinned)
      this.save('tabs', this.visited)
    }
  }
})
