<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../../api/client'
import type { Channel, ClickRow, Customer, DetailRecord } from '../../api/types'
import { useAuthStore } from '../../stores/auth'
import { asList } from '../../utils/list'
import CopyText from '../../components/CopyText.vue'
import PageHeader from '../../components/PageHeader.vue'
import { formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
import ListPagination from '../../components/ListPagination.vue'
import { readQueryString, replaceRouteQuery } from '../../utils/routeFilters'
defineOptions({ name: 'ClicksView' })
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const canPickCustomer = computed(() => ['admin', 'operator', 'finance'].includes(auth.user?.role_code || ''))
const canPickChannel = computed(() => auth.user?.role_code !== 'channel')
const customers = ref<Customer[]>([])
const channels = ref<Channel[]>([])
const customerNameById = computed(() => new Map(customers.value.map((c) => [c.id, c.name])))
const items = ref<ClickRow[]>([]),
  loading = ref(false),
  drawer = ref(false),
  selected = ref<DetailRecord>({}),
  total = ref(0),
  dateRange = ref<string[]>([])
const filter = reactive({
  click_id: '',
  customer_id: '',
  channel_id: '',
  device: '',
  visit_kind: '',
  overflow: '' as '' | '1',
  min_risk: 0,
  from: '',
  to: '',
  page: 1,
  page_size: 20
})
const pageDescription = computed(() => {
  const parts: string[] = ['查询入口、客户分配、溢出、留存和风险']
  const customer = customerNameById.value.get(filter.customer_id)
  if (customer) parts.unshift(`当前客户：${customer}`)
  return parts.join('；')
})
function applyRouteFilters() {
  const overflow = readQueryString(route, 'overflow')
  filter.overflow = overflow === '1' ? '1' : ''
  const kind = readQueryString(route, 'visit_kind')
  filter.visit_kind = kind
  const minRisk = readQueryString(route, 'min_risk')
  filter.min_risk = minRisk ? Math.min(100, Math.max(0, Number(minRisk) || 0)) : 0
  filter.customer_id = readQueryString(route, 'customer_id')
  filter.channel_id = readQueryString(route, 'channel_id')
}
async function loadFilters() {
  if (canPickCustomer.value) {
    customers.value = asList<Customer>((await api.get('/customers')).data.data)
  }
  if (canPickChannel.value) {
    channels.value = asList<Channel>((await api.get('/channels')).data.data)
  }
}
function quickOverflowOnly() {
  filter.overflow = filter.overflow === '1' ? '' : '1'
}
async function load() {
  loading.value = true
  try {
    const data = (await api.get('/reports/clicks', { params: filter })).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
  } finally {
    loading.value = false
  }
}
async function inspect(row: ClickRow) {
  selected.value = { ...row }
  try {
    selected.value = (await api.get(`/trace/${row.click_id}`)).data.data || row
  } catch {
    /* retain summary when trace is not available */
  }
  drawer.value = true
}
onMounted(async () => {
  await loadFilters()
  applyRouteFilters()
  await load()
})
watch(
  () => [
    readQueryString(route, 'overflow'),
    readQueryString(route, 'visit_kind'),
    readQueryString(route, 'min_risk'),
    readQueryString(route, 'customer_id'),
    readQueryString(route, 'channel_id')
  ],
  () => {
    applyRouteFilters()
    filter.page = 1
    load()
  }
)
watch(
  () => [
    filter.click_id,
    filter.customer_id,
    filter.channel_id,
    filter.device,
    filter.visit_kind,
    filter.overflow,
    filter.min_risk,
    filter.from,
    filter.to
  ],
  () => {
    filter.page = 1
    load()
  }
)
watch(dateRange, (value) => {
  filter.from = value?.[0] || ''
  filter.to = value?.[1] || ''
})
watch(
  () => filter.overflow,
  (overflow) => {
    const current = readQueryString(route, 'overflow')
    if ((overflow === '1' ? '1' : '') === current) return
    replaceRouteQuery(router, route, { overflow })
  }
)
watch(
  () => filter.visit_kind,
  (visitKind) => {
    if (readQueryString(route, 'visit_kind') === visitKind) return
    replaceRouteQuery(router, route, { visit_kind: visitKind })
  }
)
watch(
  () => filter.min_risk,
  (minRisk) => {
    const s = minRisk > 0 ? String(minRisk) : ''
    if (readQueryString(route, 'min_risk') === s) return
    replaceRouteQuery(router, route, { min_risk: s })
  }
)
watch(
  () => filter.customer_id,
  (customerId) => {
    if (readQueryString(route, 'customer_id') === customerId) return
    replaceRouteQuery(router, route, { customer_id: customerId })
  }
)
watch(
  () => filter.channel_id,
  (channelId) => {
    if (readQueryString(route, 'channel_id') === channelId) return
    replaceRouteQuery(router, route, { channel_id: channelId })
  }
)
</script>
<template>
  <div>
    <PageHeader title="访问明细" :description="pageDescription"
      ><el-button :type="filter.overflow === '1' ? 'primary' : 'default'" @click="quickOverflowOnly"
        >仅溢出</el-button
      ><el-button @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card"
      ><p class="field-hint" style="margin: 0 0 12px">
        「计费」为是表示该次打开计入客户 IP 收入；溢出行为仍可能产生 PV，但是分配给其它客户。
      </p>
      <el-form inline
        ><el-form-item label="访问编号"><el-input v-model="filter.click_id" clearable /></el-form-item
        ><el-form-item v-if="canPickCustomer && customers.length" label="客户"
          ><el-select v-model="filter.customer_id" clearable filterable
            ><el-option v-for="x in customers" :key="x.id" :label="x.name" :value="x.id" /></el-select></el-form-item
        ><el-form-item v-if="canPickChannel && channels.length" label="渠道"
          ><el-select v-model="filter.channel_id" clearable filterable
            ><el-option v-for="x in channels" :key="x.id" :label="x.name" :value="x.id" /></el-select></el-form-item
        ><el-form-item label="设备"
          ><el-select v-model="filter.device" clearable
            ><el-option label="桌面端" value="desktop" /><el-option
              label="移动端"
              value="mobile" /></el-select></el-form-item
        ><el-form-item label="类型"
          ><el-select v-model="filter.visit_kind" clearable
            ><el-option label="转发" value="relay" /><el-option
              label="留存"
              value="retain" /></el-select></el-form-item
        ><el-form-item label="最低风险分"
          ><el-input-number v-model="filter.min_risk" :min="0" :max="100" /></el-form-item
        ><el-form-item label="时间"
          ><el-date-picker
            v-model="dateRange"
            type="datetimerange"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            start-placeholder="开始时间"
            end-placeholder="结束时间"
            clearable /></el-form-item></el-form
      ><el-table v-loading="loading" :data="items" @row-click="inspect"
        ><el-table-column label="时间" width="180"
          ><template #default="scope">{{ formatTime(scope.row.occurred_at) }}</template></el-table-column
        ><el-table-column label="访问编号" min-width="220"
          ><template #default="scope"
            ><CopyText :text="scope.row.visit_id || scope.row.click_id" /></template></el-table-column
        ><el-table-column v-if="canPickCustomer" label="客户" min-width="120" show-overflow-tooltip
          ><template #default="scope">{{
            customerNameById.get(scope.row.customer_id) || scope.row.customer_id || '—'
          }}</template></el-table-column
        ><el-table-column prop="host" label="入口" min-width="160" show-overflow-tooltip /><el-table-column
          prop="path"
          label="路径"
          min-width="140" /><el-table-column label="类型" width="90"
          ><template #default="scope">{{ displayLabel(scope.row.visit_kind) }}</template></el-table-column
        ><el-table-column prop="ip_seq" label="当日次第" width="90" /><el-table-column label="溢出" width="80"
          ><template #default="scope">{{ scope.row.overflow ? '是' : '否' }}</template></el-table-column
        ><el-table-column label="计费" width="80"
          ><template #default="scope">{{ scope.row.billed_ip ? '是' : '否' }}</template></el-table-column
        ><el-table-column prop="device" label="设备" width="90" /><el-table-column
          label="风险分"
          width="90"
          fixed="right"
          ><template #default="scope"
            ><el-tag
              :type="
                scope.row.risk_score >= 70 ? 'danger' : scope.row.risk_score >= 40 ? 'warning' : 'success'
              "
              >{{ scope.row.risk_score || 0 }}</el-tag
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无访问数据" /></template></el-table
      ><ListPagination
        v-model:page="filter.page"
        v-model:page-size="filter.page_size"
        :total="total"
        @change="load" /></el-card
    ><el-drawer v-model="drawer" title="访问详情" size="min(680px, 100%)"
      ><el-descriptions :column="1" border
        ><el-descriptions-item v-for="(value, key) in selected" :key="key" :label="String(key)">
          <pre>{{ typeof value === 'object' ? JSON.stringify(value, null, 2) : value }}</pre>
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
  font-family: inherit;
}
</style>
