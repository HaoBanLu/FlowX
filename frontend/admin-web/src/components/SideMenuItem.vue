<script setup lang="ts">
import { Icon } from '@iconify/vue'
import type { MenuNode } from '../stores/auth'
import { menuIconName } from '../utils/menu'
defineProps<{ item: MenuNode }>()
</script>
<template>
  <el-sub-menu v-if="item.children?.length" :index="item.path">
    <template #title
      ><Icon :icon="menuIconName(item.icon || 'folder')" /><span>{{ item.name }}</span></template
    >
    <SideMenuItem v-for="child in item.children" :key="child.id" :item="child" />
  </el-sub-menu>
  <el-menu-item v-else :index="item.path"
    ><Icon :icon="menuIconName(item.icon || 'menu')" /><template #title>{{
      item.name
    }}</template></el-menu-item
  >
</template>
<style scoped>
.iconify {
  font-size: 18px;
  margin-right: 12px;
  flex: none;
}
</style>
