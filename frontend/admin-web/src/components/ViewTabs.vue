<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Icon } from '@iconify/vue'
import { useUiStore } from '../stores/ui'
const emit = defineEmits<{ refresh: [] }>()
const ui = useUiStore()
const route = useRoute()
const router = useRouter()
const scroller = ref<HTMLElement>()
function closeTab(path: string) {
  const index = ui.visited.findIndex((item) => item.path === path)
  ui.close(path)
  if (route.path === path)
    router.push(ui.visited[Math.min(index, ui.visited.length - 1)]?.path || '/dashboard')
}
function closeAll() {
  ui.closeAll()
  if (route.path !== '/dashboard') router.push('/dashboard')
}
function handleCommand(command: string) {
  if (command === 'refresh') emit('refresh')
  else if (command === 'close-current') closeTab(route.path)
  else if (command === 'close-others') ui.closeOthers(route.path)
  else if (command === 'close-all') closeAll()
}
function scroll(direction: number) {
  scroller.value?.scrollBy({ left: direction * 280, behavior: 'smooth' })
}
function onWheel(event: WheelEvent) {
  if (scroller.value) scroller.value.scrollLeft += event.deltaY || event.deltaX
}
watch(
  () => route.fullPath,
  () =>
    nextTick(() => {
      scroller.value
        ?.querySelector<HTMLElement>('.view-tab.active')
        ?.scrollIntoView({ behavior: 'smooth', block: 'nearest', inline: 'nearest' })
    }),
  { immediate: true }
)
</script>
<template>
  <nav class="tabsbar" aria-label="页面标签栏">
    <button class="tab-nav" aria-label="向左滚动标签" @click="scroll(-1)">
      <Icon icon="ep:arrow-left" />
    </button>
    <div ref="scroller" class="tabs-scroll" @wheel.prevent="onWheel">
      <div class="tabs-track">
        <div
          v-for="tab in ui.visited"
          :key="tab.path"
          class="view-tab"
          :class="{ active: route.path === tab.path }"
          @click="router.push(tab.fullPath || tab.path)"
        >
          <span>{{ tab.title }}</span><Icon
            v-if="!tab.pinned"
            icon="ep:close"
            @click.stop="closeTab(tab.path)"
          />
        </div>
      </div>
    </div>
    <button class="tab-nav" aria-label="向右滚动标签" @click="scroll(1)">
      <Icon icon="ep:arrow-right" />
    </button>
    <el-dropdown trigger="click" @command="handleCommand"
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
</template>
<style scoped>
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
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--flowx-text);
  font-size: 15px;
  cursor: pointer;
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
@media (max-width: 767px) {
  .tabsbar {
    grid-template-columns: minmax(0, 1fr) 36px;
    padding: 0 6px;
  }
  .tab-nav {
    display: none;
  }
}
</style>
