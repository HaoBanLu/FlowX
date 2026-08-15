<script setup lang="ts">
import { Icon } from '@iconify/vue'
import type { MenuNode } from '../stores/auth'
defineProps<{ item: MenuNode }>()
const iconName = (name: string) => `ep:${name.replace(/([a-z])([A-Z])/g, '$1-$2').toLowerCase()}`
</script>
<template>
  <el-sub-menu v-if="item.children?.length" :index="item.path">
    <template #title
      ><Icon :icon="iconName(item.icon || 'folder')" /><span>{{ item.name }}</span></template
    >
    <SideMenuItem v-for="child in item.children" :key="child.id" :item="child" />
  </el-sub-menu>
  <el-menu-item v-else :index="item.path"
    ><Icon :icon="iconName(item.icon || 'menu')" /><template #title>{{ item.name }}</template></el-menu-item
  >
</template>
<style scoped>
.iconify {
  font-size: 18px;
  margin-right: 12px;
  flex: none;
}
</style>
