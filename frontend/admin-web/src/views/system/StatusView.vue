<script setup lang="ts">
import { onActivated, ref } from 'vue'
import { Icon } from '@iconify/vue'
import { api } from '../../api/client'
import type { SystemStatus } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import { formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
defineOptions({ name: 'StatusView' })
const data = ref<SystemStatus>({ dependencies: {} }),
  loading = ref(false)
async function load() {
  loading.value = true
  try {
    data.value = (await api.get('/system/status')).data.data || { dependencies: {} }
  } finally {
    loading.value = false
  }
}
onActivated(load)
</script>
<template>
  <div>
    <PageHeader title="系统状态" description="查看核心服务与基础设施依赖健康状态"
      ><el-button :loading="loading" @click="load"><Icon icon="ep:refresh" /> 刷新</el-button></PageHeader
    >
    <div class="status-grid">
      <el-card v-for="(healthy, name) in data.dependencies" :key="name" class="status-card"
        ><div class="status-icon" :class="{ danger: !healthy }">
          <Icon :icon="healthy ? 'ep:circle-check-filled' : 'ep:warning-filled'" />
        </div>
        <div>
          <strong>{{ displayLabel(name) }}</strong>
          <p>{{ healthy ? '运行正常' : '连接异常，请立即检查' }}</p>
        </div>
        <el-tag :type="healthy ? 'success' : 'danger'">{{ healthy ? '正常' : '异常' }}</el-tag></el-card
      >
    </div>
    <el-empty v-if="!Object.keys(data.dependencies || {}).length" description="暂无依赖状态" />
    <p class="checked">最近检查：{{ formatTime(data.checked_at) }}</p>
  </div>
</template>
<style scoped>
.status-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}
.status-card :deep(.el-card__body) {
  display: flex;
  align-items: center;
  gap: 14px;
}
.status-card .el-tag {
  margin-left: auto;
}
.status-icon {
  font-size: 28px;
  color: #34b27b;
}
.status-icon.danger {
  color: #ef5b5b;
}
.status-card p {
  margin: 5px 0 0;
  color: var(--flowx-muted);
  font-size: 13px;
}
.checked {
  text-align: right;
  color: var(--flowx-muted);
  font-size: 13px;
}
@media (max-width: 1023px) {
  .status-grid {
    grid-template-columns: 1fr 1fr;
  }
}
@media (max-width: 767px) {
  .status-grid {
    grid-template-columns: 1fr;
  }
}
</style>
