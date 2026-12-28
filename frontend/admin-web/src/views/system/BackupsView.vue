<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, type UploadRequestOptions } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { BackupSet, RestoreJob } from '../../api/types'
import CopyText from '../../components/CopyText.vue'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatBytes, formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
defineOptions({ name: 'BackupsView' })
const tab = ref('backups'),
  backups = ref<BackupSet[]>([]),
  restores = ref<RestoreJob[]>([]),
  loading = ref(false),
  uploading = ref(false)
async function load() {
  loading.value = true
  try {
    const [a, b] = await Promise.all([api.get('/backups'), api.get('/restores')])
    backups.value = a.data.data || []
    restores.value = b.data.data || []
  } finally {
    loading.value = false
  }
}
async function create() {
  await api.post('/backups', { source_type: 'postgres' })
  ElMessage.success('备份任务已创建')
  await load()
}
async function download(id: string) {
  const response = await api.get(`/backups/${id}/download`, { responseType: 'blob' })
  const url = URL.createObjectURL(response.data)
  const link = document.createElement('a')
  link.href = url
  link.download = `flowx-${id}.dump`
  link.click()
  URL.revokeObjectURL(url)
}
async function upload(options: UploadRequestOptions) {
  uploading.value = true
  try {
    const body = new FormData()
    body.append('file', options.file)
    await api.post('/backups/upload', body)
    ElMessage.success('备份已上传，正在校验')
    await load()
    options.onSuccess({})
  } finally {
    uploading.value = false
  }
}
async function restore(item: BackupSet) {
  await confirmAction(
    '恢复属于高风险操作。任务创建后必须由另一位管理员审批，并先完成隔离验证。',
    '申请恢复',
    { type: 'warning', confirmButtonText: '确认申请' }
  )
  await api.post('/restores', { backup_set_id: item.id })
  ElMessage.success('恢复申请已创建')
  tab.value = 'restores'
  await load()
}
async function approve(item: RestoreJob) {
  await confirmAction('确认以另一管理员身份批准此恢复任务？', '审批恢复', { type: 'warning' })
  await api.post(`/restores/${item.id}/approve`)
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="备份与恢复" description="自动保留最近 3 个已验证备份，恢复采用双人审批"
      ><el-upload :show-file-list="false" accept=".dump" :http-request="upload"
        ><el-button :loading="uploading">上传备份</el-button></el-upload
      ><el-button type="primary" @click="create">立即备份业务数据库</el-button></PageHeader
    ><el-alert
      title="生产恢复必须由非申请人审批；备份上传后先进行文件完整性校验，恢复先在隔离环境验证。"
      type="info"
      :closable="false"
      show-icon
    /><el-card class="page-card backup-card"
      ><el-tabs v-model="tab"
        ><el-tab-pane label="备份集" name="backups"
          ><el-table v-loading="loading" :data="backups"
            ><el-table-column label="创建时间" width="180"
              ><template #default="scope">{{ formatTime(scope.row.created_at) }}</template></el-table-column
            ><el-table-column label="环境" width="110"
              ><template #default="scope">{{
                displayLabel(scope.row.environment)
              }}</template></el-table-column
            ><el-table-column label="类型" width="110"
              ><template #default="scope">{{
                displayLabel(scope.row.backup_type)
              }}</template></el-table-column
            ><el-table-column label="状态" width="120"
              ><template #default="scope"><StatusTag :value="scope.row.status" /></template></el-table-column
            ><el-table-column label="大小" width="110"
              ><template #default="scope">{{ formatBytes(scope.row.size_bytes) }}</template></el-table-column
            ><el-table-column label="文件校验值" min-width="220"
              ><template #default="scope"
                ><CopyText :text="scope.row.sha256 || '--'" /></template></el-table-column
            ><el-table-column label="操作" width="160" fixed="right"
              ><template #default="scope"
                ><el-button link :disabled="scope.row.status !== 'completed'" @click="download(scope.row.id)"
                  >下载</el-button
                ><el-button
                  link
                  type="danger"
                  :disabled="scope.row.status !== 'completed'"
                  @click="restore(scope.row as BackupSet)"
                  >申请恢复</el-button
                ></template
              ></el-table-column
            ><template #empty><el-empty description="暂无备份" /></template></el-table></el-tab-pane
        ><el-tab-pane label="恢复任务" name="restores"
          ><el-table v-loading="loading" :data="restores"
            ><el-table-column label="申请时间" width="180"
              ><template #default="scope">{{ formatTime(scope.row.requested_at) }}</template></el-table-column
            ><el-table-column prop="backup_set_id" label="备份集" min-width="220" /><el-table-column
              prop="target_environment"
              label="目标环境"
              width="120"
            /><el-table-column label="状态" width="140"
              ><template #default="scope"><StatusTag :value="scope.row.status" /></template></el-table-column
            ><el-table-column
              prop="validation"
              label="隔离验证结果"
              min-width="200"
              show-overflow-tooltip
            /><el-table-column label="操作" width="100"
              ><template #default="scope"
                ><el-button
                  link
                  type="primary"
                  :disabled="scope.row.status !== 'pending_approval'"
                  @click="approve(scope.row as RestoreJob)"
                  >审批</el-button
                ></template
              ></el-table-column
            ></el-table
          ></el-tab-pane
        ></el-tabs
      ></el-card
    >
  </div>
</template>
<style scoped>
.backup-card {
  margin-top: 16px;
}
</style>
