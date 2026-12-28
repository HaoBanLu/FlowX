<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Channel, DomainEndpoint, Offer, TrackingLink } from '../../api/types'
import { useAuthStore } from '../../stores/auth'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
import ListPagination from '../../components/ListPagination.vue'
defineOptions({ name: 'LinksView' })
const navigator = window.navigator
const auth = useAuthStore(),
  items = ref<TrackingLink[]>([]),
  channels = ref<Channel[]>([]),
  offers = ref<Offer[]>([]),
  domains = ref<DomainEndpoint[]>([]),
  drawer = ref(false),
  batchDrawer = ref(false),
  editDrawer = ref(false),
  saving = ref(false),
  selected = ref<TrackingLink[]>([]),
  total = ref(0),
  filter = reactive({ keyword: '', status: '', link_type: 'tracking', page: 1, page_size: 20 })
const form = reactive({
  channel_id: '',
  offer_id: '',
  domain_endpoint_id: '',
  allowed_params: ['sub1', 'sub2', 'utm_source'],
  fallback_url: ''
})
const batch = reactive({ ...form, count: 100, idempotency_key: '' })
const editForm = reactive({
  id: '',
  allowed_params: [] as string[],
  fallback_url: '',
  expires_at: null as string | null
})
async function load() {
  const data = (await api.get('/links', { params: filter })).data.data
  items.value = data?.items || []
  total.value = data?.total || 0
  if (auth.user?.role_code !== 'channel')
    [channels.value, offers.value, domains.value] = await Promise.all(
      ['/channels', '/offers', '/domain-endpoints'].map((x) => api.get(x).then((r) => r.data.data || []))
    )
}
async function save() {
  saving.value = true
  try {
    await api.post('/links', form)
    drawer.value = false
    ElMessage.success('链接已创建')
    await load()
  } finally {
    saving.value = false
  }
}
async function createBatch() {
  saving.value = true
  try {
    batch.idempotency_key = crypto.randomUUID()
    await api.post('/links/batch', batch)
    batchDrawer.value = false
    ElMessage.success('批量任务已提交')
  } finally {
    saving.value = false
  }
}
async function status(row: TrackingLink, value: string) {
  await confirmAction(`确认${value === 'active' ? '启用' : '停用'}链接 ${row.short_code}？`, '链接状态', {
    type: 'warning'
  })
  await api.post(`/links/${row.id}/status`, { status: value })
  await load()
}
async function bulkStatus(value: string) {
  await api.post('/links/batch-update', {
    ids: selected.value.map((x) => x.id),
    status: value,
    idempotency_key: crypto.randomUUID()
  })
  ElMessage.success('批量更新已提交')
}
async function copyLink(url: string) {
  await navigator.clipboard.writeText(url)
  ElMessage.success('已复制')
}
function openEdit(row: TrackingLink) {
  Object.assign(editForm, {
    id: row.id,
    allowed_params: [...(row.allowed_params || [])],
    fallback_url: row.fallback_url || '',
    expires_at: row.expires_at || null
  })
  editDrawer.value = true
}
async function saveEdit() {
  saving.value = true
  try {
    await api.patch(`/links/${editForm.id}`, editForm)
    editDrawer.value = false
    ElMessage.success('链接配置已更新')
    await load()
  } finally {
    saving.value = false
  }
}
onMounted(load)
watch(
  () => [filter.keyword, filter.status],
  () => {
    filter.page = 1
    load()
  }
)
</script>
<template>
  <div>
    <PageHeader title="跟踪链接" description="创建、筛选和批量管理渠道推广链接"
      ><template v-if="auth.user?.role_code !== 'channel'"
        ><el-button :disabled="!selected.length" @click="bulkStatus('disabled')">批量停用</el-button
        ><el-button @click="batchDrawer = true">批量创建</el-button
        ><el-button type="primary" @click="drawer = true">创建链接</el-button></template
      ></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="关键词"
          ><el-input v-model="filter.keyword" clearable placeholder="短码、渠道或推广活动" /></el-form-item
        ><el-form-item label="状态"
          ><el-select v-model="filter.status" clearable
            ><el-option label="启用" value="active" /><el-option
              label="停用"
              value="disabled" /></el-select></el-form-item></el-form
      ><el-table :data="items" @selection-change="selected = $event"
        ><el-table-column
          v-if="auth.user?.role_code !== 'channel'"
          type="selection"
          width="45" /><el-table-column prop="short_code" label="短码" width="150" /><el-table-column
          label="访问地址"
          min-width="300"
          ><template #default="s"><CopyText :text="s.row.url" /></template></el-table-column
        ><el-table-column prop="channel_name" label="渠道" min-width="140" /><el-table-column
          prop="offer_name"
          label="推广活动"
          min-width="150" /><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column prop="config_version" label="版本" width="80" /><el-table-column
          label="操作"
          width="160"
          fixed="right"
          ><template #default="s"
            ><el-button link type="primary" @click="copyLink(s.row.url)">复制</el-button
            ><el-button
              v-if="auth.user?.role_code !== 'channel'"
              link
              @click="openEdit(s.row as TrackingLink)"
              >配置</el-button
            ><el-button
              v-if="auth.user?.role_code !== 'channel'"
              link
              :type="s.row.status === 'active' ? 'danger' : 'primary'"
              @click="status(s.row as TrackingLink, s.row.status === 'active' ? 'disabled' : 'active')"
              >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无跟踪链接" /></template></el-table
      ><ListPagination
        v-model:page="filter.page"
        v-model:page-size="filter.page_size"
        :total="total"
        @change="load" /></el-card
    ><el-drawer v-model="drawer" title="创建跟踪链接" size="min(560px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="渠道" required
          ><el-select v-model="form.channel_id"
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="推广活动" required
          ><el-select v-model="form.offer_id"
            ><el-option
              v-for="x in offers"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="域名端点" required
          ><el-select v-model="form.domain_endpoint_id"
            ><el-option
              v-for="x in domains"
              :key="x.id"
              :label="`${x.hostname}:${x.port}`"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="回退地址"
          ><el-input v-model="form.fallback_url" placeholder="可选安全访问地址" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" @click="save">创建</el-button></template
      ></el-drawer
    ><el-drawer v-model="batchDrawer" title="批量创建链接" size="min(560px,100%)"
      ><el-alert
        title="单次最多创建 100,000 条，任务会异步执行并可在任务中心追踪。"
        type="info"
        :closable="false"
      /><el-form label-position="top" style="margin-top: 18px"
        ><el-form-item label="渠道"
          ><el-select v-model="batch.channel_id"
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="推广活动"
          ><el-select v-model="batch.offer_id"
            ><el-option
              v-for="x in offers"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="域名"
          ><el-select v-model="batch.domain_endpoint_id"
            ><el-option
              v-for="x in domains"
              :key="x.id"
              :label="`${x.hostname}:${x.port}`"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="数量"
          ><el-input-number v-model="batch.count" :min="1" :max="100000" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="batchDrawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" @click="createBatch">提交任务</el-button></template
      ></el-drawer
    ><el-drawer v-model="editDrawer" title="编辑链接配置" size="min(560px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="允许透传参数"
          ><el-select v-model="editForm.allowed_params" multiple
            ><el-option
              v-for="x in [
                'sub1',
                'sub2',
                'sub3',
                'sub4',
                'sub5',
                'utm_source',
                'utm_medium',
                'utm_campaign',
                'creative_id'
              ]"
              :key="x"
              :label="x"
              :value="x" /></el-select></el-form-item
        ><el-form-item label="回退地址"
          ><el-input v-model="editForm.fallback_url" placeholder="可选 HTTPS 地址" /></el-form-item
        ><el-form-item label="有效期"
          ><el-date-picker
            v-model="editForm.expires_at"
            type="datetime"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            clearable /></el-form-item></el-form
      ><template #footer
        ><el-button @click="editDrawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" @click="saveEdit">保存</el-button></template
      ></el-drawer
    >
  </div>
</template>
