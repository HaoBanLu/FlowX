<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api/client'
import { formatTime } from '../utils/format'
import { useRoute, useRouter } from 'vue-router'
import { Icon } from '@iconify/vue'
import SideMenuItem from '../components/SideMenuItem.vue'
import { useAuthStore } from '../stores/auth'
import { useUiStore } from '../stores/ui'
const auth = useAuthStore(),
  ui = useUiStore(),
  router = useRouter(),
  route = useRoute()
const viewportWidth = ref(window.innerWidth)
const tabsScroller = ref<HTMLElement>()
const securityDrawer = ref(false)
const securitySaving = ref(false)
const securityForm = reactive({ display_name: '', current_password: '', new_password: '' })
const sessions = ref<any[]>([])
const mobile = computed(() => viewportWidth.value < 768)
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
async function openSecurity() {
  Object.assign(securityForm, { display_name: auth.user?.name || '', current_password: '', new_password: '' })
  securityDrawer.value = true
  sessions.value = (await api.get('/auth/sessions')).data.data || []
}
async function saveSecurity() {
  securitySaving.value = true
  try {
    await api.patch('/auth/profile', securityForm)
    if (auth.user) auth.user.name = securityForm.display_name
    securityDrawer.value = false
    ElMessage.success('账户信息已更新')
  } finally {
    securitySaving.value = false
  }
}
async function revokeOthers() {
  await api.delete('/auth/sessions/others')
  sessions.value = sessions.value.filter((x) => x.current)
  ElMessage.success('其他登录会话已退出')
}
function refresh() {
  const path = route.fullPath
  router.replace('/_refresh').then(() => nextTick(() => router.replace(path)))
}
async function fullscreen() {
  if (document.fullscreenElement) await document.exitFullscreen()
  else await document.documentElement.requestFullscreen()
}
function closeTab(path: string) {
  const index = ui.visited.findIndex((item) => item.path === path)
  ui.close(path)
  if (route.path === path)
    router.push(ui.visited[Math.min(index, ui.visited.length - 1)]?.path || '/dashboard')
}
function closeAllTabs() {
  ui.closeAll()
  if (route.path !== '/dashboard') router.push('/dashboard')
}
function handleTabCommand(command: string) {
  if (command === 'refresh') refresh()
  else if (command === 'close-current') closeTab(route.path)
  else if (command === 'close-others') ui.closeOthers(route.path)
  else if (command === 'close-all') closeAllTabs()
}
function scrollTabs(direction: number) {
  tabsScroller.value?.scrollBy({ left: direction * 280, behavior: 'smooth' })
}
function onTabsWheel(event: WheelEvent) {
  if (tabsScroller.value) tabsScroller.value.scrollLeft += event.deltaY || event.deltaX
}
function revealActiveTab() {
  nextTick(() => {
    tabsScroller.value?.querySelector<HTMLElement>('.view-tab.active')?.scrollIntoView({
      behavior: 'smooth',
      block: 'nearest',
      inline: 'nearest'
    })
  })
}
watch(
  () => route.fullPath,
  () => {
    if (route.path !== '/_refresh') ui.visit({ path: route.path, title: currentTitle.value })
    ui.mobileOpen = false
    revealActiveTab()
  },
  { immediate: true }
)
onMounted(async () => {
  if (!auth.user) await auth.loadSession()
  ui.initialize(auth.user?.id)
  if (route.path !== '/_refresh') ui.visit({ path: route.path, title: currentTitle.value })
  revealActiveTab()
  resize()
  window.addEventListener('resize', resize)
})
onBeforeUnmount(() => window.removeEventListener('resize', resize))
</script>
<template>
  <div class="admin-shell" :class="{ collapsed: ui.collapsed }">
    <div v-if="ui.mobileOpen" class="mobile-mask" @click="ui.mobileOpen = false" />
    <aside class="sidebar" :class="{ open: ui.mobileOpen }">
      <div class="brand">
        <span class="brand-mark">F</span><strong v-show="!ui.collapsed || ui.mobileOpen">FlowX</strong>
      </div>
      <el-scrollbar class="menu-scroll"
        ><el-menu
          router
          :default-active="route.path"
          :collapse="ui.collapsed && !ui.mobileOpen"
          :collapse-transition="false"
          unique-opened
          ><SideMenuItem v-for="item in auth.menuTree" :key="item.id" :item="item" /></el-menu
      ></el-scrollbar>
      <div class="sidebar-version" v-show="!ui.collapsed || ui.mobileOpen">FlowX 管理后台</div>
    </aside>
    <section class="workspace">
      <header class="topbar">
        <div class="topbar-left">
          <button class="icon-btn" aria-label="切换菜单" @click="toggleMenu">
            <Icon :icon="mobile ? 'ep:menu' : ui.collapsed ? 'ep:expand' : 'ep:fold'" /></button
          ><el-breadcrumb separator="/"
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
          ><button class="icon-btn" aria-label="切换主题" @click="ui.toggleDark">
            <Icon :icon="ui.dark ? 'ep:sunny' : 'ep:moon'" /></button
          ><el-dropdown trigger="click"
            ><button class="user-button">
              <el-avatar :size="30">{{ auth.user?.name?.slice(0, 1) || 'U' }}</el-avatar
              ><span class="hide-mobile">{{ auth.user?.name }}</span
              ><Icon icon="ep:arrow-down" /></button
            ><template #dropdown
              ><el-dropdown-menu
                ><el-dropdown-item disabled>{{ auth.roleName }}</el-dropdown-item
                ><el-dropdown-item @click="openSecurity">账户安全</el-dropdown-item
                ><el-dropdown-item divided @click="logout">退出登录</el-dropdown-item></el-dropdown-menu
              ></template
            ></el-dropdown
          >
        </div>
      </header>
      <nav class="tabsbar" aria-label="页面标签栏">
        <button class="tab-nav" aria-label="向左滚动标签" @click="scrollTabs(-1)">
          <Icon icon="ep:arrow-left" />
        </button>
        <div ref="tabsScroller" class="tabs-scroll" @wheel.prevent="onTabsWheel">
          <div class="tabs-track">
            <div
              v-for="tab in ui.visited"
              :key="tab.path"
              class="view-tab"
              :class="{ active: route.path === tab.path }"
              @click="router.push(tab.path)"
            >
              <span>{{ tab.title }}</span
              ><Icon v-if="!tab.pinned" icon="ep:close" @click.stop="closeTab(tab.path)" />
            </div>
          </div>
        </div>
        <button class="tab-nav" aria-label="向右滚动标签" @click="scrollTabs(1)">
          <Icon icon="ep:arrow-right" />
        </button>
        <el-dropdown trigger="click" @command="handleTabCommand"
          ><button class="tab-more" aria-label="标签页操作"><Icon icon="ep:more-filled" /></button
          ><template #dropdown
            ><el-dropdown-menu
              ><el-dropdown-item command="refresh">刷新当前</el-dropdown-item
              ><el-dropdown-item command="close-current" :disabled="route.path === '/dashboard'"
                >关闭当前</el-dropdown-item
              ><el-dropdown-item command="close-others" divided>关闭其他</el-dropdown-item
              ><el-dropdown-item command="close-all">关闭全部</el-dropdown-item></el-dropdown-menu
            ></template
          ></el-dropdown
        >
      </nav>
      <main class="page-main">
        <router-view v-slot="{ Component }">
          <component :is="Component" :key="route.fullPath" />
        </router-view>
      </main>
    </section>
    <el-drawer v-model="securityDrawer" title="账户安全" size="min(480px, 100%)">
      <el-form label-position="top">
        <el-form-item label="显示名称" required
          ><el-input v-model="securityForm.display_name"
        /></el-form-item>
        <el-divider content-position="left">修改密码（可选）</el-divider>
        <el-form-item label="当前密码"
          ><el-input
            v-model="securityForm.current_password"
            type="password"
            show-password
            autocomplete="current-password"
        /></el-form-item>
        <el-form-item label="新密码"
          ><el-input
            v-model="securityForm.new_password"
            type="password"
            show-password
            autocomplete="new-password"
            placeholder="至少 12 位"
        /></el-form-item>
      </el-form>
      <el-divider content-position="left">登录会话</el-divider>
      <div v-for="item in sessions" :key="item.id" class="session-row">
        <div>
          <strong>{{ item.current ? '当前会话' : '其他会话' }}</strong>
          <div class="muted">{{ item.user_agent || '未知浏览器' }}</div>
          <div class="muted">登录于 {{ formatTime(item.created_at) }}</div>
        </div>
        <el-tag :type="item.current ? 'success' : 'info'">{{ item.current ? '当前' : '有效' }}</el-tag>
      </div>
      <el-button v-if="sessions.some((x) => !x.current)" type="danger" plain @click="revokeOthers"
        >退出其他会话</el-button
      >
      <template #footer
        ><el-button @click="securityDrawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="securitySaving"
          :disabled="
            !securityForm.display_name || (!!securityForm.new_password && !securityForm.current_password)
          "
          @click="saveSecurity"
          >保存</el-button
        ></template
      >
    </el-drawer>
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
.session-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 0;
  border-bottom: 1px solid var(--flowx-border);
}
.workspace {
  min-height: 100vh;
  margin-left: 240px;
  transition: margin-left 0.22s;
}
.collapsed .workspace {
  margin-left: 72px;
}
.topbar {
  position: sticky;
  top: 0;
  height: 64px;
  padding: 0 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: var(--flowx-header);
  border-bottom: 1px solid var(--flowx-border);
  backdrop-filter: blur(12px);
  z-index: 20;
}
.topbar-left,
.topbar-actions,
.user-button {
  display: flex;
  align-items: center;
  gap: 12px;
}
.icon-btn,
.user-button,
.tab-nav,
.tab-more {
  border: 0;
  background: transparent;
  color: var(--flowx-text);
  cursor: pointer;
}
.icon-btn {
  width: 38px;
  height: 38px;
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
.tabsbar {
  height: 42px;
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr) 32px 36px;
  align-items: center;
  gap: 3px;
  padding: 0 8px;
  background: var(--flowx-card);
  border-bottom: 1px solid var(--flowx-border);
  overflow: hidden;
}
.tabs-scroll {
  overflow-x: auto;
  scrollbar-width: none;
  overscroll-behavior-x: contain;
}
.tabs-scroll::-webkit-scrollbar {
  display: none;
}
.tabs-track {
  height: 42px;
  min-width: max-content;
  display: flex;
  align-items: end;
  gap: 5px;
  padding-top: 6px;
}
.tab-nav,
.tab-more {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  font-size: 15px;
}
.tab-nav:hover,
.tab-more:hover {
  color: var(--flowx-primary);
  background: var(--flowx-bg);
}
.view-tab {
  height: 36px;
  min-width: max-content;
  padding: 0 12px;
  display: flex;
  align-items: center;
  gap: 8px;
  border: 1px solid transparent;
  border-radius: 8px 8px 0 0;
  color: var(--flowx-muted);
  font-size: 13px;
  cursor: pointer;
}
.view-tab.active {
  color: var(--flowx-primary);
  background: var(--flowx-bg);
  border-color: var(--flowx-border);
  border-bottom-color: var(--flowx-bg);
}
.page-main {
  padding: 22px;
  min-width: 0;
}
.fade-slide-enter-active,
.fade-slide-leave-active {
  transition: all 0.15s;
}
.fade-slide-enter-from {
  opacity: 0;
  transform: translateX(8px);
}
.fade-slide-leave-to {
  opacity: 0;
  transform: translateX(-5px);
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
  .tabsbar {
    grid-template-columns: minmax(0, 1fr) 36px;
    padding: 0 6px;
  }
  .tab-nav {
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
