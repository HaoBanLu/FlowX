import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import NProgress from 'nprogress'
import LoginView from '../views/LoginView.vue'
import AdminLayout from '../views/AdminLayout.vue'
import { useAuthStore } from '../stores/auth'

// Route names must equal the page component names so <keep-alive include> can match them.
const pages: RouteRecordRaw[] = [
  {
    path: 'dashboard',
    name: 'DashboardView',
    component: () => import('../views/DashboardView.vue'),
    meta: { title: '工作台' }
  },
  {
    path: 'distribution/customers',
    name: 'CustomersView',
    component: () => import('../views/distribution/CustomersView.vue'),
    meta: { title: '客户' }
  },
  {
    path: 'distribution/customer-links',
    name: 'CustomerLinksView',
    component: () => import('../views/distribution/CustomerLinksView.vue'),
    meta: { title: '客户链接' }
  },
  {
    path: 'distribution/channels',
    name: 'RelayChannelsView',
    component: () => import('../views/distribution/RelayChannelsView.vue'),
    meta: { title: '渠道' }
  },
  {
    path: 'distribution/links',
    name: 'LinksView',
    component: () => import('../views/distribution/LinksView.vue'),
    meta: { title: '推广链接' }
  },
  {
    path: 'distribution/domains',
    name: 'DomainsView',
    component: () => import('../views/distribution/DomainsView.vue'),
    meta: { title: '入口域名' }
  },
  {
    path: 'distribution/retain',
    name: 'RetainView',
    component: () => import('../views/distribution/RetainView.vue'),
    meta: { title: '留存与换链' }
  },
  {
    path: 'distribution/jobs',
    name: 'JobsView',
    component: () => import('../views/system/JobsView.vue'),
    meta: { title: '批量任务' }
  },
  {
    path: 'distribution/reports',
    name: 'DistributionReportsView',
    component: () => import('../views/distribution/DistributionReportsView.vue'),
    meta: { title: '转发报表' }
  },
  {
    path: 'distribution/clicks',
    name: 'ClicksView',
    component: () => import('../views/data/ClicksView.vue'),
    meta: { title: '访问明细' }
  },
  {
    path: 'distribution/exports',
    name: 'DistributionExportsView',
    component: () => import('../views/distribution/DistributionExportsView.vue'),
    meta: { title: '访问导出' }
  },
  { path: 'data/clicks', redirect: '/distribution/clicks' },
  { path: 'data/reports', redirect: '/distribution/reports' },
  { path: 'data/exports', redirect: '/distribution/exports' },
  {
    path: 'risk/lists',
    name: 'ListsView',
    component: () => import('../views/risk/ListsView.vue'),
    meta: { title: '黑白名单' }
  },
  {
    path: 'risk/events',
    name: 'EventsView',
    component: () => import('../views/risk/EventsView.vue'),
    meta: { title: '风险事件' }
  },
  {
    path: 'system/telegram',
    name: 'TelegramView',
    component: () => import('../views/system/TelegramView.vue'),
    meta: { title: 'Telegram 设置' }
  },
  {
    path: 'system/backups',
    name: 'BackupsView',
    component: () => import('../views/system/BackupsView.vue'),
    meta: { title: '备份与恢复' }
  },
  {
    path: 'system/users',
    name: 'UsersView',
    component: () => import('../views/system/UsersView.vue'),
    meta: { title: '账户管理' }
  },
  {
    path: 'system/status',
    name: 'StatusView',
    component: () => import('../views/system/StatusView.vue'),
    meta: { title: '系统状态' }
  },
  {
    path: 'system/audit',
    name: 'AuditView',
    component: () => import('../views/system/AuditView.vue'),
    meta: { title: '操作日志' }
  },
  {
    path: 'system/privacy',
    name: 'PrivacyView',
    component: () => import('../views/system/PrivacyView.vue'),
    meta: { title: '隐私删除' }
  },
  {
    path: '403',
    component: () => import('../views/errors/ForbiddenView.vue'),
    meta: { title: '无权访问', public: true }
  },
  {
    path: '_refresh',
    component: () => import('../views/errors/RefreshView.vue'),
    meta: { title: '刷新', public: true }
  }
]

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/login', component: LoginView, meta: { title: '登录', public: true } },
    { path: '/', component: AdminLayout, children: [{ path: '', redirect: '/dashboard' }, ...pages] },
    {
      path: '/:pathMatch(.*)*',
      component: () => import('../views/errors/NotFoundView.vue'),
      meta: { title: '页面不存在', public: true }
    }
  ]
})

router.beforeEach(async (to) => {
  NProgress.start()
  document.title = `${String(to.meta.title || '管理后台')} · FlowX`
  const auth = useAuthStore()
  if (to.path === '/login') {
    if (auth.user) return '/dashboard'
    try {
      await auth.loadSession(true)
      return '/dashboard'
    } catch {
      return true
    }
  }
  if (!auth.user) {
    try {
      await auth.loadSession(true)
    } catch {
      return `/login?redirect=${encodeURIComponent(to.fullPath)}`
    }
  }
  const legacyDataRoutes: Record<string, string> = {
    '/data/reports': '/distribution/reports',
    '/data/exports': '/distribution/exports',
    '/data/clicks': '/distribution/clicks'
  }
  if (legacyDataRoutes[to.path]) return legacyDataRoutes[to.path]
  if (!to.meta.public && !auth.menus.some((x) => x.path === to.path)) return '/403'
  return true
})
router.afterEach(() => NProgress.done())
router.onError(() => NProgress.done())
export default router
