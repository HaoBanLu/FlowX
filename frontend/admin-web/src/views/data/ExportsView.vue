<script setup lang="ts">
import { computed, onActivated, onDeactivated, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import type { ExportTask } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
const props = defineProps<{ type: 'clicks' | 'visits' }>()
defineOptions({ name: 'ExportsView' })
const items = ref<ExportTask[]>([]),
  busy = ref(false),
  status = ref('')
const visible = computed(() =>
  items.value.filter(
    (x) =>
      (x.type === props.type || x.type === 'clicks' || x.type === 'visits') &&
      (!status.value || x.status === status.value)
  )
)
async function load() {
  items.value = (await api.get('/exports')).data.data || []
}
async function create() {
  busy.value = true
  try {
    await api.post('/exports', { type: props.type })
    ElMessage.success('导出任务已创建')
    await load()
  } finally {
    busy.value = false
  }
}
async function download(v: ExportTask) {
  const r = await api.get(`/exports/${v.id}/download`, { responseType: 'blob' }),
    u = URL.createObjectURL(r.data),
    a = document.createElement('a')
  a.href = u
  a.download = `flowx-${v.type}-${v.id}.csv`
  a.click()
  URL.revokeObjectURL(u)
}
let pollTimer: ReturnType<typeof setInterval> | undefined
function syncPoll() {
  clearInterval(pollTimer)
  if (items.value.some((x) => x.status === 'queued' || x.status === 'running'))
    pollTimer = setInterval(load, 10_000)
}
onActivated(() => {
  void load().then(syncPoll)
})
onDeactivated(() => clearInterval(pollTimer))
</script>
<template>
  <div>
    <PageHeader
      title="访问导出"
      description="异步生成访问明细 CSV；有排队或执行中的任务时每 10 秒自动刷新列表"
      ><el-select v-model="status" clearable placeholder="全部状态" style="width: 140px"
        ><el-option label="执行中" value="running" /><el-option label="成功" value="succeeded" /><el-option
          label="失败"
          value="failed" /></el-select
      ><el-button :loading="busy" type="primary" @click="create">导出访问</el-button></PageHeader
    ><el-card class="page-card"
      ><el-table :data="visible"
        ><el-table-column label="数据类型" width="130"
          ><template #default="s">{{ displayLabel(s.row.type) }}</template></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="进度" min-width="180"
          ><template #default="s"
            ><el-progress
              :percentage="s.row.status === 'succeeded' ? 100 : s.row.status === 'failed' ? 100 : 50"
              :status="
                s.row.status === 'failed' ? 'exception' : s.row.status === 'succeeded' ? 'success' : undefined
              " /></template></el-table-column
        ><el-table-column prop="row_count" label="行数" width="110" /><el-table-column
          label="创建时间"
          width="180"
          ><template #default="s">{{ formatTime(s.row.created_at) }}</template></el-table-column
        ><el-table-column label="过期时间" width="180"
          ><template #default="s">{{ formatTime(s.row.expires_at) }}</template></el-table-column
        ><el-table-column
          prop="error"
          label="失败原因"
          min-width="180"
          show-overflow-tooltip /><el-table-column label="操作" width="90" fixed="right"
          ><template #default="s"
            ><el-button
              link
              type="primary"
              :disabled="s.row.status !== 'succeeded'"
              @click="download(s.row as ExportTask)"
              >下载</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无导出任务" /></template></el-table
    ></el-card>
  </div>
</template>
