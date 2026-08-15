<script setup lang="ts">
import { ElMessage } from 'element-plus'
const p = defineProps<{ text?: string; max?: number }>()
async function copy() {
  await navigator.clipboard.writeText(p.text || '')
  ElMessage.success('已复制')
}
</script>
<template>
  <span class="copy"
    ><span :title="text">{{
      (text || '--').length > (max || 28) ? (text || '').slice(0, max || 28) + '…' : text || '--'
    }}</span
    ><el-button v-if="text" link type="primary" @click.stop="copy">复制</el-button></span
  >
</template>
<style scoped>
.copy {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
}
.copy > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
