import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import NProgress from 'nprogress'
import { getAccessToken } from '../api/client'
import LoginView from '../views/LoginView.vue'
import AdminLayout from '../views/AdminLayout.vue'
import { useAuthStore } from '../stores/auth'

const pages: RouteRecordRaw[] = [
  { path: 'dashboard', component: () => import('../views/DashboardView.vue'), meta: { title: '工作台' } },
  {
    path: 'alliance/advertisers',
    component: () => import('../views/alliance/AdvertisersView.vue'),
    meta: { title: '广告主' }
  },
  {
    path: 'alliance/channels',
    component: () => import('../views/alliance/ChannelsView.vue'),
    meta: { title: '流量渠道' }
  },
  {
    path: 'alliance/offers',
    component: () => import('../views/alliance/OffersView.vue'),
    meta: { title: '推广活动' }
  },
  {
    path: 'alliance/destinations',
    component: () => import('../views/alliance/DestinationsView.vue'),
    meta: { title: '推广地址' }
  },
  {
    path: 'data/conversions',
    component: () => import('../views/alliance/ConversionsView.vue'),
    meta: { title: '转化明细' }
  },
  { path: 'alliance/conversions', redirect: '/data/conversions' },
  {
    path: 'alliance/postbacks',
    component: () => import('../views/alliance/PostbacksView.vue'),
    meta: { title: '渠道回传' }
  },
  {
    path: 'distribution/links',
    component: () => import('../views/distribution/LinksView.vue'),
    meta: { title: '跟踪链接' }
  },
  {
    path: 'distribution/smart-links',
    component: () => import('../views/distribution/SmartLinksView.vue'),
    meta: { title: '智能链接' }
  },
  {
    path: 'distribution/rules',
    component: () => import('../views/distribution/RulesView.vue'),
    meta: { title: '分发规则' }
  },
  {
    path: 'distribution/jobs',
    component: () => import('../views/system/JobsView.vue'),
    meta: { title: '批量任务' }
  },
  {
    path: 'distribution/domains',
    component: () => import('../views/distribution/DomainsView.vue'),
    meta: { title: '域名端点' }
  },
  {
    path: 'data/clicks',
    component: () => import('../views/data/ClicksView.vue'),
    meta: { title: '点击明细' }
  },
  {
    path: 'data/reports',
    component: () => import('../views/data/ReportsView.vue'),
    meta: { title: '汇总报表' }
  },
  {
    path: 'data/exports',
    component: () => import('../views/data/ExportsView.vue'),
    meta: { title: '导出任务' }
  },
  { path: 'risk/lists', component: () => import('../views/risk/ListsView.vue'), meta: { title: '黑白名单' } },
  {
    path: 'risk/events',
    component: () => import('../views/risk/EventsView.vue'),
    meta: { title: '风险事件' }
  },
  {
    path: 'system/backups',
    component: () => import('../views/system/BackupsView.vue'),
    meta: { title: '备份与恢复' }
  },
  {
    path: 'system/users',
    component: () => import('../views/system/UsersView.vue'),
    meta: { title: '账户管理' }
  },
  {
    path: 'system/status',
    component: () => import('../views/system/StatusView.vue'),
    meta: { title: '系统状态' }
  },
  {
    path: 'system/audit',
    component: () => import('../views/system/AuditView.vue'),
    meta: { title: '操作日志' }
  },
  {
    path: 'system/privacy',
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
  const token = getAccessToken()
  const auth = useAuthStore()
  if (to.path === '/login') {
    if (token) return '/dashboard'
    try {
      await auth.loadSession(true)
      return '/dashboard'
    } catch {
      return true
    }
  }
  if (!auth.user) {
    try {
      await auth.loadSession()
    } catch {
      return `/login?redirect=${encodeURIComponent(to.fullPath)}`
    }
  }
  if (!to.meta.public && !auth.menus.some((x) => x.path === to.path)) return '/403'
  return true
})
router.afterEach(() => NProgress.done())
router.onError(() => NProgress.done())
export default router
