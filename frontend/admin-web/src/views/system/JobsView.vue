<script setup lang="ts">
import { onActivated, onDeactivated, reactive, ref, watch } from 'vue'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { BatchJob } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
import ListPagination from '../../components/ListPagination.vue'
defineOptions({ name: 'JobsView' })
const items = ref<BatchJob[]>([]),
  loading = ref(false),
  total = ref(0),
  filter = reactive({ status: '', page: 1, page_size: 20 })
async function load() {
  loading.value = true
  try {
    const data = (await api.get('/jobs', { params: filter })).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
  } finally {
    loading.value = false
  }
}
async function cancel(id: string) {
  await confirmAction('确认取消这个排队任务？', '取消任务', { type: 'warning' })
  await api.post(`/jobs/${id}/cancel`)
  await load()
}
function showFailedOnly() {
  filter.status = filter.status === 'failed' ? '' : 'failed'
}
let pollTimer: ReturnType<typeof setInterval> | undefined
function syncPoll() {
  clearInterval(pollTimer)
  const busy = items.value.some((j) => j.status === 'queued' || j.status === 'running')
  if (busy) pollTimer = setInterval(load, 8000)
}
onActivated(() => {
  void load().then(syncPoll)
})
onDeactivated(() => clearInterval(pollTimer))
async function download(v: BatchJob) {
  const r = await api.get(`/jobs/${v.id}/download`, { responseType: 'blob' })
  const u = URL.createObjectURL(r.data),
    a = document.createElement('a')
  a.href = u
  a.download = `flowx-job-${v.id}.csv`
  a.click()
  URL.revokeObjectURL(u)
}
watch(
  () => filter.status,
  () => {
    filter.page = 1
    load()
  }
)
watch(items, syncPoll, { deep: true })
</script>
<template>
  <div>
    <PageHeader
      title="批量任务"
      description="查看推广链接批量生成等后台任务进度与下载；有排队或执行中的任务时每 8 秒自动刷新"
      ><el-button :type="filter.status === 'failed' ? 'danger' : 'default'" @click="showFailedOnly"
        >仅失败</el-button
      ><el-select v-model="filter.status" clearable placeholder="全部状态" style="width: 140px"
        ><el-option label="排队中" value="queued" /><el-option label="执行中" value="running" /><el-option
          label="成功"
          value="succeeded" /><el-option label="失败" value="failed" /></el-select
      ><el-button :loading="loading" @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card"
      ><el-table v-loading="loading" :data="items"
        ><el-table-column label="任务类型" min-width="180"
          ><template #default="s">{{ displayLabel(s.row.job_type) }}</template></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="进度" min-width="210"
          ><template #default="s"
            ><el-progress
              :percentage="
                s.row.total_count
                  ? Math.round(((s.row.success_count + s.row.failed_count) * 100) / s.row.total_count)
                  : 0
              "
              :status="
                s.row.status === 'failed' ? 'exception' : s.row.status === 'succeeded' ? 'success' : undefined
              " /></template></el-table-column
        ><el-table-column prop="success_count" label="成功" width="90" /><el-table-column
          prop="failed_count"
          label="失败"
          width="90" /><el-table-column label="更新时间" width="180"
          ><template #default="s">{{ formatTime(s.row.updated_at) }}</template></el-table-column
        ><el-table-column label="操作" width="120" fixed="right"
          ><template #default="s"
            ><el-button link :disabled="s.row.status !== 'queued'" @click="cancel(s.row.id)">取消</el-button
            ><el-button
              link
              type="primary"
              :disabled="s.row.status !== 'succeeded'"
              @click="download(s.row as BatchJob)"
              >结果</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无后台任务" /></template></el-table
      ><ListPagination
        v-model:page="filter.page"
        v-model:page-size="filter.page_size"
        :total="total"
        @change="load"
      />
      ></el-card
    >
  </div>
</template>
