<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Icon } from '@iconify/vue'
import type { MenuNode } from '../stores/auth'
import { findRootMenu, firstLeafPath, menuIconName } from '../utils/menu'
const props = defineProps<{ items: MenuNode[] }>()
const route = useRoute()
const router = useRouter()
const active = computed(() => findRootMenu(props.items, route.path)?.id ?? '')
function select(id: string) {
  const node = props.items.find((item) => item.id === id)
  if (node) router.push(firstLeafPath(node))
}
</script>
<template>
  <el-menu class="top-menu" mode="horizontal" :default-active="active" @select="select">
    <el-menu-item v-for="item in items" :key="item.id" :index="item.id"
      ><Icon :icon="menuIconName(item.icon || 'menu')" /><span>{{ item.name }}</span></el-menu-item
    >
  </el-menu>
</template>
<style scoped>
.top-menu {
  --el-menu-active-color: var(--flowx-primary);
  --el-menu-text-color: var(--flowx-text);
  --el-menu-hover-text-color: var(--flowx-primary);
  --el-menu-hover-bg-color: transparent;
  flex: 1;
  min-width: 0;
  height: 64px;
  border-bottom: 0;
  background: transparent;
}
.top-menu :deep(.el-menu-item) {
  height: 64px;
  gap: 8px;
  color: var(--flowx-text);
  border-bottom-width: 3px;
}
.top-menu :deep(.el-menu-item.is-active) {
  color: var(--flowx-primary);
  border-bottom-color: var(--flowx-primary);
  background: transparent;
}
.iconify {
  font-size: 17px;
  flex: none;
}
</style>
