<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import type { AuditLog, DetailRecord } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import CopyText from '../../components/CopyText.vue'
import { formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
defineOptions({ name: 'AuditView' })
const items = ref<AuditLog[]>([]),
  loading = ref(false),
  drawer = ref(false),
  selected = ref<DetailRecord>({}),
  filter = reactive({ keyword: '', action: '' })
const visible = computed(() =>
  items.value.filter(
    (x) =>
      (!filter.keyword || JSON.stringify(x).toLowerCase().includes(filter.keyword.toLowerCase())) &&
      (!filter.action || x.action?.includes(filter.action))
  )
)
async function load() {
  loading.value = true
  try {
    items.value = (await api.get('/audit-logs')).data.data || []
  } finally {
    loading.value = false
  }
}
function inspect(row: AuditLog) {
  selected.value = { ...row }
  drawer.value = true
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="操作日志" description="审计登录、配置、财务及敏感数据操作"
      ><el-button :loading="loading" @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="关键词"
          ><el-input v-model="filter.keyword" clearable placeholder="操作者、资源或请求编号" /></el-form-item
        ><el-form-item label="动作"
          ><el-input
            v-model="filter.action"
            clearable
            placeholder="例如 backup.create" /></el-form-item></el-form
      ><el-table v-loading="loading" :data="visible" @row-click="inspect"
        ><el-table-column label="时间" width="180"
          ><template #default="s">{{ formatTime(s.row.created_at) }}</template></el-table-column
        ><el-table-column
          prop="actor_id"
          label="操作者"
          min-width="200"
          show-overflow-tooltip /><el-table-column label="动作" min-width="160"
          ><template #default="s">{{ displayLabel(s.row.action) }}</template></el-table-column
        ><el-table-column label="资源" width="140"
          ><template #default="s">{{ displayLabel(s.row.resource_type) }}</template></el-table-column
        ><el-table-column label="资源 ID" min-width="200"
          ><template #default="s"><CopyText :text="s.row.resource_id || '--'" /></template></el-table-column
        ><el-table-column prop="request_id" label="请求编号" min-width="180" show-overflow-tooltip /><template
          #empty
          ><el-empty description="暂无审计日志" /></template></el-table></el-card
    ><el-drawer v-model="drawer" title="操作详情" size="min(620px,100%)"
      ><el-descriptions :column="1" border
        ><el-descriptions-item v-for="(v, k) in selected" :key="k" :label="String(k)">
          <pre>{{ typeof v === 'object' ? JSON.stringify(v, null, 2) : v }}</pre>
        </el-descriptions-item></el-descriptions
      ></el-drawer
    >
  </div>
</template>
<style scoped>
pre {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
