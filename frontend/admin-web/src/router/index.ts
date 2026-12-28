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
    path: 'alliance/advertisers',
    name: 'AdvertisersView',
    component: () => import('../views/alliance/AdvertisersView.vue'),
    meta: { title: '广告主' }
  },
  {
    path: 'alliance/channels',
    name: 'ChannelsView',
    component: () => import('../views/alliance/ChannelsView.vue'),
    meta: { title: '流量渠道' }
  },
  {
    path: 'alliance/offers',
    name: 'OffersView',
    component: () => import('../views/alliance/OffersView.vue'),
    meta: { title: '推广活动' }
  },
  {
    path: 'alliance/destinations',
    name: 'DestinationsView',
    component: () => import('../views/alliance/DestinationsView.vue'),
    meta: { title: '推广地址' }
  },
  {
    path: 'data/conversions',
    name: 'ConversionsView',
    component: () => import('../views/alliance/ConversionsView.vue'),
    meta: { title: '转化明细' }
  },
  { path: 'alliance/conversions', redirect: '/data/conversions' },
  {
    path: 'alliance/postbacks',
    name: 'PostbacksView',
    component: () => import('../views/alliance/PostbacksView.vue'),
    meta: { title: '渠道回传' }
  },
  {
    path: 'distribution/links',
    name: 'LinksView',
    component: () => import('../views/distribution/LinksView.vue'),
    meta: { title: '跟踪链接' }
  },
  {
    path: 'distribution/smart-links',
    name: 'SmartLinksView',
    component: () => import('../views/distribution/SmartLinksView.vue'),
    meta: { title: '智能链接' }
  },
  {
    path: 'distribution/rules',
    name: 'RulesView',
    component: () => import('../views/distribution/RulesView.vue'),
    meta: { title: '分发规则' }
  },
  {
    path: 'distribution/jobs',
    name: 'JobsView',
    component: () => import('../views/system/JobsView.vue'),
    meta: { title: '批量任务' }
  },
  {
    path: 'distribution/domains',
    name: 'DomainsView',
    component: () => import('../views/distribution/DomainsView.vue'),
    meta: { title: '域名端点' }
  },
  {
    path: 'data/clicks',
    name: 'ClicksView',
    component: () => import('../views/data/ClicksView.vue'),
    meta: { title: '点击明细' }
  },
  {
    path: 'data/reports',
    name: 'ReportsView',
    component: () => import('../views/data/ReportsView.vue'),
    meta: { title: '汇总报表' }
  },
  {
    path: 'data/exports',
    name: 'ExportsView',
    component: () => import('../views/data/ExportsView.vue'),
    meta: { title: '导出任务' }
  },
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
  if (!to.meta.public && !auth.menus.some((x) => x.path === to.path)) return '/403'
  return true
})
router.afterEach(() => NProgress.done())
router.onError(() => NProgress.done())
export default router
