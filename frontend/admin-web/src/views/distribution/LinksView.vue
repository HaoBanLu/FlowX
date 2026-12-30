<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Channel, EntryDomain, EntryPort, PromoLink } from '../../api/types'
import { asList } from '../../utils/list'
import { useAuthStore } from '../../stores/auth'
import { loadPromoPrefs, savePromoPrefs } from '../../utils/promoPrefs'
import { copyText } from '../../utils/clipboard'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
import ListPagination from '../../components/ListPagination.vue'
import { readQueryString, replaceRouteQuery } from '../../utils/routeFilters'
defineOptions({ name: 'LinksView' })
const route = useRoute()
const router = useRouter()
const auth = useAuthStore(),
  items = ref<PromoLink[]>([]),
  channels = ref<Channel[]>([]),
  domains = ref<EntryDomain[]>([]),
  ports = ref<EntryPort[]>([]),
  drawer = ref(false),
  batchDrawer = ref(false),
  saving = ref(false),
  preview = ref<{ hostname: string; path: string; url: string }[]>([]),
  total = ref(0),
  filter = reactive({ keyword: '', status: '', channel_id: '', page: 1, page_size: 20 })
const form = reactive({
  channel_id: '',
  domain_id: '',
  port: 8088,
  path_mode: 'prefix',
  custom_path: '',
  hostname: ''
})
const batch = reactive({
  channel_id: '',
  domain_id: '',
  port: 8088,
  path_mode: 'prefix' as string,
  custom_path: '',
  hostname: '',
  count: 5,
  idempotency_key: ''
})
const activeChannelName = computed(() => channels.value.find((c) => c.id === filter.channel_id)?.name || '')
const pageDescription = computed(() =>
  activeChannelName.value
    ? `当前筛选渠道：${activeChannelName.value}。可按渠道批量出链并复制完整地址`
    : '按渠道、入口域名和端口生成可复制的完整地址。同渠道可一次同步生成最多 20 条（默认 5 条）'
)
function applyPromoDefaults(target: typeof form) {
  const prefs = loadPromoPrefs()
  if (prefs.channel_id) target.channel_id = prefs.channel_id
  if (prefs.domain_id) target.domain_id = prefs.domain_id
  if (prefs.port) target.port = prefs.port
  if (prefs.path_mode) target.path_mode = prefs.path_mode
  if (!target.channel_id && channels.value.length) {
    target.channel_id = channels.value.find((c) => c.status === 'active')?.id || channels.value[0].id
  }
  if (!target.domain_id && domains.value.length) {
    target.domain_id = domains.value.find((d) => d.status === 'active')?.id || domains.value[0].id
  }
}
function rememberPromo(target: { channel_id: string; domain_id: string; port: number; path_mode: string }) {
  savePromoPrefs({
    channel_id: target.channel_id,
    domain_id: target.domain_id,
    port: target.port,
    path_mode: target.path_mode
  })
}
async function load() {
  const data = (await api.get('/promo-links', { params: filter })).data.data
  items.value = data?.items || []
  total.value = data?.total || 0
  if (auth.user?.role_code !== 'channel') {
    channels.value = asList<Channel>((await api.get('/channels')).data.data)
    domains.value = asList<EntryDomain>((await api.get('/entry-domains')).data.data)
    ports.value = asList<EntryPort>((await api.get('/entry-ports')).data.data).filter((x) => x.enabled)
    applyPromoDefaults(form)
    applyPromoDefaults(batch)
  }
}
function openCreate() {
  applyPromoDefaults(form)
  drawer.value = true
}
function openBatch(count = 5) {
  applyPromoDefaults(batch)
  batch.count = count
  preview.value = []
  batchDrawer.value = true
}
async function save() {
  saving.value = true
  try {
    await api.post('/promo-links', form)
    rememberPromo(form)
    drawer.value = false
    ElMessage.success('推广链接已创建')
    await load()
  } finally {
    saving.value = false
  }
}
async function quickBatch(count: number) {
  applyPromoDefaults(batch)
  batch.count = count
  if (!batch.channel_id || !batch.domain_id) {
    openBatch(count)
    return
  }
  saving.value = true
  try {
    const payload = {
      channel_id: batch.channel_id,
      domain_id: batch.domain_id,
      port: batch.port,
      path_mode: batch.path_mode,
      custom_path: batch.custom_path,
      hostname: batch.hostname,
      count
    }
    const data = (await api.post('/promo-links/quick-batch', payload)).data.data
    rememberPromo(batch)
    const urls = (data?.items || []).map((x: PromoLink) => x.url).filter(Boolean)
    if (urls.length) await copyText(urls.join('\n'), `已生成 ${urls.length} 条并复制全部地址`)
    else ElMessage.success(`已生成 ${data?.count || count} 条推广链接`)
    await load()
  } finally {
    saving.value = false
  }
}
async function previewBatch() {
  preview.value = (await api.post('/promo-links/preview', batch)).data.data?.items || []
}
async function createBatch() {
  saving.value = true
  try {
    batch.idempotency_key = crypto.randomUUID()
    const res = await api.post('/promo-links/batch', batch)
    rememberPromo(batch)
    batchDrawer.value = false
    const jobId = res.data.data?.job_id
    ElMessage.success('批量任务已提交')
    if (jobId) {
      try {
        await ElMessageBox.confirm('任务已排队，是否前往批量任务页查看进度？', '批量生成', {
          confirmButtonText: '查看任务',
          cancelButtonText: '留在此页',
          closeOnClickModal: false
        })
        await router.push({ name: 'JobsView' })
      } catch {
        /* stay */
      }
    }
  } finally {
    saving.value = false
  }
}
async function status(row: PromoLink, value: string) {
  await confirmAction(
    `确认将链接 ${row.short_code} 设为${value === 'retained' ? '留存' : value === 'active' ? '投放中' : '停用'}？`,
    '链接状态',
    { type: 'warning' }
  )
  await api.post(`/promo-links/${row.id}/status`, { status: value })
  await load()
}
async function send(row: PromoLink) {
  await api.post(`/promo-links/${row.id}/telegram`)
  ElMessage.success('已加入 Telegram 发送队列')
}
async function copyChannelActive() {
  const urls = items.value.filter((x) => x.status === 'active').map((x) => x.url)
  if (!urls.length) {
    ElMessage.warning('当前列表没有投放中的链接')
    return
  }
  await copyText(urls.join('\n'), `已复制 ${urls.length} 条投放中链接`)
}
function applyRouteFilters() {
  const channelId = readQueryString(route, 'channel_id')
  const status = readQueryString(route, 'status')
  if (channelId) {
    filter.channel_id = channelId
    batch.channel_id = channelId
  }
  if (status) filter.status = status
}
onMounted(async () => {
  applyRouteFilters()
  await load()
})
watch(
  () => [readQueryString(route, 'channel_id'), readQueryString(route, 'status')],
  () => {
    applyRouteFilters()
    filter.page = 1
    load()
  }
)
watch(
  () => [filter.keyword, filter.status, filter.channel_id],
  () => {
    filter.page = 1
    load()
  }
)
watch(
  () => filter.channel_id,
  (channelId) => {
    if (readQueryString(route, 'channel_id') === channelId) return
    replaceRouteQuery(router, route, { channel_id: channelId })
  }
)
watch(
  () => filter.status,
  (status) => {
    if (readQueryString(route, 'status') === status) return
    replaceRouteQuery(router, route, { status })
  }
)
</script>
<template>
  <div>
    <PageHeader
      title="推广链接"
      :description="pageDescription"
      ><el-button @click="load">刷新</el-button
      ><el-button @click="copyChannelActive">复制本页投放中</el-button
      ><el-button v-if="auth.user?.role_code !== 'channel'" @click="openBatch(5)">批量生成</el-button
      ><el-button
        v-if="auth.user?.role_code !== 'channel'"
        type="success"
        :loading="saving"
        @click="quickBatch(5)"
        >同渠道生成 5 条</el-button
      ><el-button v-if="auth.user?.role_code !== 'channel'" type="primary" @click="openCreate"
        >创建链接</el-button
      ></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="关键词"><el-input v-model="filter.keyword" clearable /></el-form-item
        ><el-form-item v-if="channels.length" label="渠道"
          ><el-select v-model="filter.channel_id" clearable filterable
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="状态"
          ><el-select v-model="filter.status" clearable
            ><el-option label="投放中" value="active" /><el-option label="留存" value="retained" /><el-option
              label="停用"
              value="disabled" /></el-select></el-form-item></el-form
      ><el-table :data="items"
        ><el-table-column prop="channel_name" label="渠道" min-width="120" /><el-table-column
          prop="hostname"
          label="主机"
          min-width="160" /><el-table-column prop="port" label="端口" width="80" /><el-table-column
          prop="path"
          label="路径"
          min-width="140" /><el-table-column label="完整地址" min-width="260"
          ><template #default="s"><CopyText :text="s.row.url" /></template></el-table-column
        ><el-table-column label="状态" width="100"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column v-if="auth.user?.role_code !== 'channel'" label="操作" width="220" fixed="right"
          ><template #default="s"
            ><el-button link @click="send(s.row as PromoLink)">发到群</el-button
            ><el-button link @click="status(s.row as PromoLink, 'retained')">转留存</el-button
            ><el-button link type="danger" @click="status(s.row as PromoLink, 'disabled')"
              >停用</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无推广链接" /></template></el-table
      ><ListPagination
        v-model:page="filter.page"
        v-model:page-size="filter.page_size"
        :total="total"
        @change="load"
    /></el-card>
    <el-drawer v-model="drawer" title="创建推广链接" size="min(520px,100%)" append-to-body
      ><el-form label-position="top"
        ><el-form-item label="渠道" required
          ><el-select v-model="form.channel_id" filterable
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="入口域名" required
          ><el-select v-model="form.domain_id" filterable
            ><el-option
              v-for="x in domains"
              :key="x.id"
              :label="x.hostname"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="端口" required
          ><el-select v-model="form.port"
            ><el-option
              v-for="x in ports"
              :key="x.port"
              :label="String(x.port)"
              :value="x.port" /></el-select></el-form-item
        ><el-form-item label="路径形态"
          ><el-select v-model="form.path_mode"
            ><el-option label="平台前缀 + 短码" value="prefix" /><el-option
              label=".html 结尾"
              value="html" /><el-option label="自定义路径" value="custom" /></el-select></el-form-item
        ><el-form-item v-if="form.path_mode === 'custom'" label="自定义路径"
          ><el-input v-model="form.custom_path" placeholder="/promo/a" /></el-form-item
        ><el-form-item label="指定主机名（可空）"><el-input v-model="form.hostname" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="saving"
          :disabled="!form.channel_id || !form.domain_id"
          @click="save"
          >创建</el-button
        ></template
      ></el-drawer
    >
    <el-drawer v-model="batchDrawer" title="批量生成推广链接" size="min(560px,100%)" append-to-body
      ><el-alert
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 12px"
        title="不超过 20 条会立即生成并复制；更多请点生成走后台任务"
      />
      <el-form label-position="top"
        ><el-form-item label="渠道" required
          ><el-select v-model="batch.channel_id" filterable
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="入口域名" required
          ><el-select v-model="batch.domain_id" filterable
            ><el-option
              v-for="x in domains"
              :key="x.id"
              :label="x.hostname"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="端口"
          ><el-select v-model="batch.port"
            ><el-option
              v-for="x in ports"
              :key="x.port"
              :label="String(x.port)"
              :value="x.port" /></el-select></el-form-item
        ><el-form-item label="路径形态"
          ><el-select v-model="batch.path_mode"
            ><el-option label="平台前缀 + 短码" value="prefix" /><el-option
              label=".html 结尾"
              value="html" /><el-option label="自定义路径" value="custom" /></el-select></el-form-item
        ><el-form-item v-if="batch.path_mode === 'custom'" label="自定义路径"
          ><el-input v-model="batch.custom_path" placeholder="/promo/a" /></el-form-item
        ><el-form-item label="数量"
          ><el-input-number v-model="batch.count" :min="1" :max="1000" /></el-form-item
        ><div style="display: flex; gap: 8px; flex-wrap: wrap"
          ><el-button @click="previewBatch">预览</el-button
          ><el-button
            type="success"
            :loading="saving"
            :disabled="!batch.channel_id || !batch.domain_id || batch.count > 20"
            @click="quickBatch(batch.count)"
            >立即生成（≤20）</el-button
          ></div
        >
        <el-table v-if="preview.length" :data="preview" size="small" style="margin-top: 12px"
          ><el-table-column prop="url" label="预览地址" /></el-table
        ></el-form
      ><template #footer
        ><el-button @click="batchDrawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="saving"
          :disabled="!batch.channel_id || !batch.domain_id"
          @click="createBatch"
          >提交后台任务</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>