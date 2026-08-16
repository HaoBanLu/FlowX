import { defineStore } from 'pinia'
import { api, clearAccessToken, saveAccessToken } from '../api/client'

export interface User {
  id: string
  username: string
  name: string
  role_code: string
}
export interface Menu {
  id: string
  parent_id: string | null
  name: string
  path: string
  icon: string
  sort_order: number
}
export interface MenuNode extends Menu {
  children: MenuNode[]
}

export const useAuthStore = defineStore('auth', {
  state: () => ({ user: null as User | null, menus: [] as Menu[] }),
  getters: {
    roleName: (state) =>
      ({ admin: '系统管理员', operator: '运营人员', finance: '财务人员', channel: '渠道用户' })[
        state.user?.role_code || ''
      ] || '未知角色',
    menuTree: (state): MenuNode[] => {
      const nodes = new Map(state.menus.map((item) => [item.id, { ...item, children: [] } as MenuNode]))
      const roots: MenuNode[] = []
      for (const node of nodes.values()) {
        const parent = node.parent_id ? nodes.get(node.parent_id) : null
        if (parent) parent.children.push(node)
        else roots.push(node)
      }
      const sort = (items: MenuNode[]): MenuNode[] =>
        items
          .sort((a, b) => a.sort_order - b.sort_order)
          .map((item) => {
            item.children = sort(item.children)
            return item
          })
      return sort(roots)
    }
  },
  actions: {
    async login(username: string, password: string, remember: boolean) {
      const { data } = await api.post('/auth/login', { username, password, remember })
      saveAccessToken(data.data.access_token, remember)
      this.user = data.data.user
      await this.loadMenus()
    },
    async loadSession(silent = false) {
      const [{ data: me }, { data: menus }] = await Promise.all([
        api.get('/auth/me', { silent }),
        api.get('/auth/menus', { silent })
      ])
      this.user = me.data
      this.menus = menus.data
    },
    async loadMenus() {
      this.menus = (await api.get('/auth/menus')).data.data
    },
    async logout() {
      if (this.user?.username) {
        localStorage.setItem('flowx_remembered_username', this.user.username)
        document.cookie = `flowx_remembered_username=${encodeURIComponent(this.user.username)}; Path=/; Max-Age=${30 * 24 * 60 * 60}; SameSite=Lax`
      }
      try {
        await api.post('/auth/logout')
      } finally {
        clearAccessToken()
      }
      this.user = null
      this.menus = []
    }
  }
})
