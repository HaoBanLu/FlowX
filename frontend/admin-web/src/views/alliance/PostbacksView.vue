<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Channel, PostbackDelivery, PostbackTemplate } from '../../api/types'
import { useAuthStore } from '../../stores/auth'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
import { formatTime } from '../../utils/format'
defineOptions({ name: 'PostbacksView' })
const auth = useAuthStore(),
  templates = ref<PostbackTemplate[]>([]),
  deliveries = ref<PostbackDelivery[]>([]),
  channels = ref<Channel[]>([]),
  drawer = ref(false),
  saving = ref(false),
  tab = ref('templates'),
  detail = ref<PostbackDelivery | null>(null),
  editingId = ref(''),
  form = reactive({ channel_id: '', name: '', url_template: '', http_method: 'GET' })
async function load() {
  templates.value = (await api.get('/postback-templates')).data.data || []
  deliveries.value = (await api.get('/postback-deliveries')).data.data || []
  if (auth.user?.role_code !== 'channel') channels.value = (await api.get('/channels')).data.data || []
}
async function save() {
  saving.value = true
  try {
    if (editingId.value) {
      await api.patch(`/postback-templates/${editingId.value}`, form)
      ElMessage.success('回传模板已更新')
    } else {
      const r = await api.post('/postback-templates', form)
      ElMessage.success(`模板已创建；请立即安全保存一次性密钥：${r.data.data.signing_secret}`)
    }
    drawer.value = false
    await load()
  } finally {
    saving.value = false
  }
}
function openTemplate(row?: PostbackTemplate) {
  editingId.value = row?.id || ''
  Object.assign(form, {
    channel_id: row?.channel_id || '',
    name: row?.name || '',
    url_template: row?.url_template || '',
    http_method: row?.http_method || 'GET'
  })
  drawer.value = true
}
async function toggleTemplate(row: PostbackTemplate) {
  const status = row.status === 'active' ? 'disabled' : 'active'
  await confirmAction(`确认${status === 'active' ? '启用' : '停用'}回传模板“${row.name}”吗？`, '模板状态', {
    type: 'warning'
  })
  await api.post(`/postback-templates/${row.id}/status`, { status })
  await load()
}
async function retry(id: string) {
  await api.post(`/postback-deliveries/${id}/retry`)
  ElMessage.success('已加入重试队列')
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="渠道回传" description="配置转化通知模板并追踪每次投递结果"
      ><el-button :loading="saving" @click="load">刷新</el-button
      ><el-button v-if="auth.user?.role_code !== 'channel'" type="primary" @click="openTemplate()"
        >新增模板</el-button
      ></PageHeader
    ><el-card class="page-card"
      ><el-tabs v-model="tab"
        ><el-tab-pane label="回传模板" name="templates"
          ><el-table :data="templates"
            ><el-table-column prop="name" label="名称" min-width="160" /><el-table-column
              prop="channel_id"
              label="渠道"
              min-width="200"
              show-overflow-tooltip /><el-table-column
              prop="http_method"
              label="请求方式"
              width="90" /><el-table-column label="回传地址模板" min-width="320"
              ><template #default="s"
                ><CopyText :text="s.row.url_template" masked /></template></el-table-column
            ><el-table-column label="状态" width="110"
              ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
            ><el-table-column v-if="auth.user?.role_code !== 'channel'" label="操作" width="130" fixed="right"
              ><template #default="s"
                ><el-button link @click="openTemplate(s.row as PostbackTemplate)">编辑</el-button
                ><el-button
                  link
                  :type="s.row.status === 'active' ? 'warning' : 'primary'"
                  @click="toggleTemplate(s.row as PostbackTemplate)"
                  >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
                ></template
              ></el-table-column
            ><template #empty><el-empty description="暂无回传模板" /></template></el-table></el-tab-pane
        ><el-tab-pane label="投递记录" name="deliveries"
          ><el-table :data="deliveries" @row-click="detail = $event"
            ><el-table-column
              prop="conversion_id"
              label="转化 ID"
              min-width="210"
              show-overflow-tooltip /><el-table-column label="状态" width="110"
              ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
            ><el-table-column prop="attempt_count" label="次数" width="80" /><el-table-column
              prop="last_http_status"
              label="响应状态码"
              width="90" /><el-table-column
              prop="last_error"
              label="错误原因"
              min-width="220"
              show-overflow-tooltip /><el-table-column label="最后投递" width="180"
              ><template #default="s">{{
                formatTime(s.row.updated_at || s.row.last_attempt_at)
              }}</template></el-table-column
            ><el-table-column label="操作" width="90" fixed="right"
              ><template #default="s"
                ><el-button
                  v-if="auth.user?.role_code !== 'channel'"
                  link
                  :disabled="s.row.status === 'succeeded'"
                  @click.stop="retry(s.row.id)"
                  >重试</el-button
                ></template
              ></el-table-column
            ><template #empty
              ><el-empty description="暂无投递记录" /></template></el-table></el-tab-pane></el-tabs></el-card
    ><el-drawer v-model="drawer" :title="editingId ? '编辑回传模板' : '新增回传模板'" size="min(620px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="渠道" required
          ><el-select v-model="form.channel_id" :disabled="!!editingId"
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :value="x.id"
              :label="x.name" /></el-select></el-form-item
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="请求方法"
          ><el-radio-group v-model="form.http_method"
            ><el-radio-button value="GET">GET</el-radio-button
            ><el-radio-button value="POST">POST</el-radio-button></el-radio-group
          ></el-form-item
        ><el-form-item label="安全回传地址模板" required
          ><el-input
            v-model="form.url_template"
            placeholder="https://partner.example/cb?click={click_id}&order={order_id}"
          />
          <div class="muted">支持 click_id、order_id、amount、payout 等受控宏变量</div></el-form-item
        ></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="saving"
          :disabled="!form.channel_id || !form.name || !form.url_template.startsWith('https://')"
          @click="save"
          >{{ editingId ? '保存' : '创建模板' }}</el-button
        ></template
      ></el-drawer
    ><el-drawer
      :model-value="!!detail"
      @update:model-value="detail = null"
      title="投递详情"
      size="min(600px,100%)"
      ><el-descriptions v-if="detail" :column="1" border
        ><el-descriptions-item v-for="(v, k) in detail" :key="k" :label="String(k)">{{
          v
        }}</el-descriptions-item></el-descriptions
      ></el-drawer
    >
  </div>
</template>
