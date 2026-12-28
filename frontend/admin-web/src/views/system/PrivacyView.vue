<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { PrivacyDeletion } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
import { formatTime } from '../../utils/format'
defineOptions({ name: 'PrivacyView' })
const items = ref<PrivacyDeletion[]>([]),
  drawer = ref(false),
  submitting = ref(false),
  form = reactive({ subject_id: '', reason: '', confirm: '' })
async function load() {
  items.value = (await api.get('/privacy/deletions')).data.data || []
}
async function submit() {
  await confirmAction('该操作将不可逆删除对应分析明细，审计摘要会永久保留。', '最终确认', {
    type: 'error',
    confirmButtonText: '确认提交删除'
  })
  submitting.value = true
  try {
    await api.post('/privacy/deletions', { subject_id: form.subject_id, reason: form.reason })
    ElMessage.success('删除请求已进入审计队列')
    drawer.value = false
    Object.assign(form, { subject_id: '', reason: '', confirm: '' })
    await load()
  } finally {
    submitting.value = false
  }
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="隐私删除" description="处理匿名主体的数据删除请求并保留合规审计"
      ><el-button @click="load">刷新</el-button
      ><el-button type="danger" @click="drawer = true">创建删除请求</el-button></PageHeader
    ><el-alert
      title="仅接受系统生成的匿名主体编号；任务删除分析数据库明细并保留不可逆请求摘要。"
      type="info"
      :closable="false"
      show-icon
    /><el-card class="page-card privacy-card"
      ><el-table :data="items"
        ><el-table-column label="主体摘要" min-width="220"
          ><template #default="s"><CopyText :text="s.row.subject_hash || '--'" /></template></el-table-column
        ><el-table-column label="状态" width="120"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column prop="reason" label="原因" min-width="220" /><el-table-column
          label="申请时间"
          width="180"
          ><template #default="s">{{ formatTime(s.row.requested_at) }}</template></el-table-column
        ><el-table-column label="完成时间" width="180"
          ><template #default="s">{{ formatTime(s.row.completed_at) }}</template></el-table-column
        ><template #empty><el-empty description="暂无隐私删除请求" /></template></el-table></el-card
    ><el-drawer v-model="drawer" title="创建隐私删除请求" size="min(540px,100%)"
      ><el-alert
        title="危险操作：提交后不可撤销，请核对匿名主体 ID。"
        type="error"
        :closable="false"
      /><el-form label-position="top" style="margin-top: 18px"
        ><el-form-item label="匿名主体 ID" required
          ><el-input v-model="form.subject_id" maxlength="32" class="mono" /></el-form-item
        ><el-form-item label="删除原因" required
          ><el-input
            v-model="form.reason"
            type="textarea"
            maxlength="500"
            show-word-limit
            :rows="4" /></el-form-item
        ><el-form-item label="输入 DELETE 确认"><el-input v-model="form.confirm" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button
          type="danger"
          :loading="submitting"
          :disabled="form.subject_id.length !== 32 || !form.reason || form.confirm !== 'DELETE'"
          @click="submit"
          >提交删除请求</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
<style scoped>
.privacy-card {
  margin-top: 16px;
}
</style>
