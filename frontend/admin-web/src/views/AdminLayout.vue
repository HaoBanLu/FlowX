<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Icon } from '@iconify/vue'
import AccountSecurityDrawer from '../components/AccountSecurityDrawer.vue'
import SideMenuItem from '../components/SideMenuItem.vue'
import TopMenu from '../components/TopMenu.vue'
import ViewTabs from '../components/ViewTabs.vue'
import { useAuthStore } from '../stores/auth'
import { useUiStore } from '../stores/ui'
import { sideMenuItems } from '../utils/menu'
const auth = useAuthStore()
const ui = useUiStore()
const router = useRouter()
const route = useRoute()
const viewportWidth = ref(window.innerWidth)
const securityDrawer = ref(false)
const mobile = computed(() => viewportWidth.value < 768)
const mixed = computed(() => ui.layoutMode === 'mixed' && !mobile.value)
const sideItems = computed(() =>
  mobile.value ? auth.menuTree : sideMenuItems(auth.menuTree, ui.layoutMode, route.path)
)
const showSidebar = computed(() => mobile.value || sideItems.value.length > 0)
const currentTitle = computed(() =>
  String(route.meta.title || auth.menus.find((item) => item.path === route.path)?.name || 'FlowX')
)
const breadcrumbs = computed(() => {
  const current = auth.menus.find((item) => item.path === route.path)
  const parent = current?.parent_id ? auth.menus.find((item) => item.id === current.parent_id) : null
  return [parent?.name, current?.name || currentTitle.value].filter(Boolean) as string[]
})
function resize() {
  viewportWidth.value = window.innerWidth
  if (viewportWidth.value >= 768 && viewportWidth.value < 1200) ui.collapsed = true
  if (viewportWidth.value >= 768) ui.mobileOpen = false
}
function toggleMenu() {
  if (mobile.value) ui.mobileOpen = !ui.mobileOpen
  else ui.toggleCollapsed()
}
async function logout() {
  const account = auth.user?.username || ''
  await auth.logout()
  await router.replace({ path: '/login', query: account ? { account } : undefined })
}
function refresh() {
  const path = route.fullPath
  ui.evicted = String(route.name || '')
  router.replace('/_refresh').then(() =>
    nextTick(() => {
      ui.evicted = ''
      router.replace(path)
    })
  )
}
async function fullscreen() {
  if (document.fullscreenElement) await document.exitFullscreen()
  else await document.documentElement.requestFullscreen()
}
function visitCurrent() {
  if (route.path !== '/_refresh')
    ui.visit({
      path: route.path,
      fullPath: route.fullPath,
      title: currentTitle.value,
      name: route.name ? String(route.name) : undefined
    })
}
watch(
  () => route.fullPath,
  () => {
    visitCurrent()
    ui.mobileOpen = false
  },
  { immediate: true }
)
onMounted(async () => {
  if (!auth.user) await auth.loadSession()
  ui.initialize(auth.user?.id)
  visitCurrent()
  resize()
  window.addEventListener('resize', resize)
})
onBeforeUnmount(() => window.removeEventListener('resize', resize))
</script>
<template>
  <div
    class="admin-shell"
    :class="{ collapsed: ui.collapsed, 'layout-mixed': mixed, 'no-sidebar': !showSidebar }"
  >
    <div v-if="ui.mobileOpen" class="mobile-mask" @click="ui.mobileOpen = false" />
    <aside v-if="showSidebar" class="sidebar" :class="{ open: ui.mobileOpen }">
      <div v-if="!mixed" class="brand">
        <span class="brand-mark">F</span><strong v-show="!ui.collapsed || ui.mobileOpen">FlowX</strong>
      </div>
      <el-scrollbar class="menu-scroll"
        ><el-menu
          router
          :default-active="route.path"
          :collapse="ui.collapsed && !ui.mobileOpen"
          :collapse-transition="false"
          unique-opened
          ><SideMenuItem v-for="item in sideItems" :key="item.id" :item="item" /></el-menu
      ></el-scrollbar>
      <div v-show="!ui.collapsed || ui.mobileOpen" class="sidebar-version">FlowX 管理后台</div>
    </aside>
    <section class="workspace">
      <header class="topbar">
        <div class="topbar-left">
          <div v-if="mixed" class="brand topbar-brand">
            <span class="brand-mark">F</span><strong>FlowX</strong>
          </div>
          <button v-if="showSidebar" class="icon-btn" aria-label="切换菜单" @click="toggleMenu">
            <Icon :icon="mobile ? 'ep:menu' : ui.collapsed ? 'ep:expand' : 'ep:fold'" />
          </button>
          <TopMenu v-if="mixed" :items="auth.menuTree" />
          <el-breadcrumb v-else separator="/"
            ><el-breadcrumb-item v-for="item in breadcrumbs" :key="item">{{
              item
            }}</el-breadcrumb-item></el-breadcrumb
          >
        </div>
        <div class="topbar-actions">
          <button class="icon-btn hide-mobile" aria-label="刷新页面" @click="refresh">
            <Icon icon="ep:refresh" /></button
          ><button class="icon-btn hide-mobile" aria-label="全屏" @click="fullscreen">
            <Icon icon="ep:full-screen" /></button
          ><el-tooltip :content="ui.layoutMode === 'mixed' ? '切换为左侧菜单' : '切换为顶部+左侧菜单'"
            ><button class="icon-btn hide-mobile" aria-label="切换布局" @click="ui.toggleLayout">
              <Icon icon="ep:grid" /></button></el-tooltip
          ><button class="icon-btn" aria-label="切换主题" @click="ui.toggleDark">
            <Icon :icon="ui.dark ? 'ep:sunny' : 'ep:moon'" /></button
          ><el-dropdown trigger="click"
            ><button class="user-button">
              <el-avatar :size="30">{{ auth.user?.name?.slice(0, 1) || 'U' }}</el-avatar><span
                class="hide-mobile"
                >{{ auth.user?.name }}</span
              ><Icon icon="ep:arrow-down" /></button
            ><template #dropdown
              ><el-dropdown-menu
                ><el-dropdown-item disabled>{{ auth.roleName }}</el-dropdown-item
                ><el-dropdown-item @click="securityDrawer = true">账户安全</el-dropdown-item
                ><el-dropdown-item divided @click="logout">退出登录</el-dropdown-item></el-dropdown-menu
              ></template
            ></el-dropdown
          >
        </div>
      </header>
      <ViewTabs @refresh="refresh" />
      <main class="page-main">
        <router-view v-slot="{ Component, route: viewRoute }">
          <keep-alive :include="ui.cachedNames" :max="12">
            <component :is="Component" :key="viewRoute.path" />
          </keep-alive>
        </router-view>
      </main>
    </section>
    <AccountSecurityDrawer v-model="securityDrawer" />
  </div>
</template>
<style scoped>
.admin-shell {
  min-height: 100vh;
  background: var(--flowx-bg);
}
.sidebar {
  position: fixed;
  inset: 0 auto 0 0;
  width: 240px;
  display: flex;
  flex-direction: column;
  background: var(--flowx-sidebar);
  border-right: 1px solid var(--flowx-border);
  z-index: 30;
  transition:
    width 0.22s,
    transform 0.22s;
}
.collapsed .sidebar {
  width: 72px;
}
.brand {
  height: 64px;
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 0 20px;
  overflow: hidden;
}
.topbar-brand {
  flex: none;
  padding: 0 12px 0 0;
}
.brand-mark {
  display: grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  color: #fff;
  font-weight: 800;
  background: linear-gradient(135deg, #6c63ff, #4f8cff);
  box-shadow: 0 6px 16px rgb(93 95 239/30%);
}
.brand strong {
  font-size: 21px;
}
.menu-scroll {
  flex: 1;
}
.sidebar :deep(.el-menu) {
  border: 0;
  background: transparent;
  padding: 8px;
}
.sidebar :deep(.el-menu-item),
.sidebar :deep(.el-sub-menu__title) {
  height: 48px;
  border-radius: 9px;
  margin: 3px 0;
  color: var(--flowx-text);
}
.sidebar :deep(.el-menu-item.is-active) {
  color: #fff;
  background: linear-gradient(100deg, #6566ef, #7778f3);
  box-shadow: 0 5px 14px rgb(93 95 239/22%);
}
.sidebar-version {
  padding: 16px 22px;
  color: var(--flowx-muted);
  font-size: 11px;
  white-space: nowrap;
}
.workspace {
  min-height: 100vh;
  margin-left: 240px;
  transition: margin-left 0.22s;
}
.collapsed .workspace {
  margin-left: 72px;
}
.no-sidebar .workspace {
  margin-left: 0;
}
.topbar {
  position: sticky;
  top: 0;
  height: 64px;
  padding: 0 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  background: var(--flowx-header);
  border-bottom: 1px solid var(--flowx-border);
  backdrop-filter: blur(12px);
  z-index: 20;
}
.layout-mixed .topbar {
  position: fixed;
  inset: 0 0 auto 0;
  z-index: 40;
}
.layout-mixed .sidebar {
  top: 64px;
}
.layout-mixed .workspace {
  padding-top: 64px;
}
.topbar-left,
.topbar-actions,
.user-button {
  display: flex;
  align-items: center;
  gap: 12px;
}
.topbar-left {
  flex: 1;
  min-width: 0;
}
.topbar-actions {
  flex: none;
}
.icon-btn,
.user-button {
  border: 0;
  background: transparent;
  color: var(--flowx-text);
  cursor: pointer;
}
.icon-btn {
  width: 38px;
  height: 38px;
  flex: none;
  display: grid;
  place-items: center;
  border-radius: 9px;
  font-size: 19px;
}
.icon-btn:hover {
  background: var(--flowx-bg);
  color: var(--flowx-primary);
}
.user-button {
  height: 42px;
  padding: 0 6px;
  border-radius: 10px;
}
.page-main {
  padding: 22px;
  min-width: 0;
}
.mobile-mask {
  display: none;
}
@media (max-width: 767px) {
  .sidebar,
  .collapsed .sidebar {
    width: 250px;
    transform: translateX(-100%);
    box-shadow: 10px 0 30px rgb(0 0 0/12%);
  }
  .sidebar.open {
    transform: none;
  }
  .workspace,
  .collapsed .workspace {
    margin-left: 0;
  }
  .mobile-mask {
    display: block;
    position: fixed;
    inset: 0;
    background: rgb(0 0 0/42%);
    z-index: 29;
  }
  .topbar {
    padding: 0 10px;
  }
  .topbar :deep(.el-breadcrumb),
  .hide-mobile {
    display: none;
  }
  .page-main {
    padding: 12px;
  }
  .user-button {
    gap: 4px;
  }
}
</style>
