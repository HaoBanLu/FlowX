<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../../api/client'
import type { Channel, Customer, PromoLink, ReportOverview, TrendPoint } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import TrendChart from '../../components/TrendChart.vue'
import { useAuthStore } from '../../stores/auth'
import { formatMoney, formatNumber } from '../../utils/format'
import { asList } from '../../utils/list'
import { readQueryString, replaceRouteQuery } from '../../utils/routeFilters'
defineProps<{ scope?: 'distribution' }>()
defineOptions({ name: 'ReportsView' })
const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const range = ref('24h'),
  loading = ref(false),
  overview = ref<Partial<ReportOverview>>({}),
  points = ref<TrendPoint[]>([]),
  channels = ref<Channel[]>([]),
  customers = ref<Customer[]>([]),
  links = ref<PromoLink[]>([])
const filter = reactive({ channel_id: '', customer_id: '', link_id: '' })
const labels = computed(() =>
  points.value.map((item) =>
    new Date(item.bucket).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit' })
  )
)
const series = computed(() => [
  { name: '入口 PV', data: points.value.map((item) => Number(item.clicks || 0)) },
  { name: '独立访客', data: points.value.map((item) => Number(item.unique_visitors || 0)) }
])
function applyRouteFilters() {
  const channelId = readQueryString(route, 'channel_id')
  const customerId = readQueryString(route, 'customer_id')
  if (channelId) filter.channel_id = channelId
  if (customerId) filter.customer_id = customerId
}
async function load() {
  loading.value = true
  try {
    const params = { range: range.value, interval: 'hour', ...filter }
    overview.value = (await api.get('/reports/overview', { params })).data.data || {}
    points.value = (await api.get('/reports/trends', { params })).data.data || []
  } finally {
    loading.value = false
  }
}
onMounted(async () => {
  if (['admin', 'operator', 'finance'].includes(auth.user?.role_code || '')) {
    channels.value = asList<Channel>((await api.get('/channels')).data.data)
    if (auth.user?.role_code !== 'channel')
      customers.value = asList<Customer>((await api.get('/customers')).data.data)
    links.value = asList<PromoLink>((await api.get('/promo-links')).data.data)
  }
  applyRouteFilters()
  await load()
})
watch(
  () => [readQueryString(route, 'channel_id'), readQueryString(route, 'customer_id')],
  () => {
    applyRouteFilters()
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
  () => filter.customer_id,
  (customerId) => {
    if (readQueryString(route, 'customer_id') === customerId) return
    replaceRouteQuery(router, route, { customer_id: customerId })
  }
)
function openOverflowClicks() {
  router.push({ path: '/distribution/clicks', query: { overflow: '1' } })
}
</script>
<template>
  <div>
    <PageHeader title="转发报表" description="按渠道、客户和链接查看入口 PV、IP、收入与留存"
      ><el-select v-model="range" style="width: 140px" @change="load"
        ><el-option label="最近 24 小时" value="24h" /><el-option label="最近 7 天" value="7d" /><el-option
          label="最近 30 天"
          value="30d" /></el-select
      ><el-select
        v-if="channels.length"
        v-model="filter.channel_id"
        clearable
        filterable
        placeholder="全部渠道"
        style="width: 150px"
        @change="load"
        ><el-option v-for="x in channels" :key="x.id" :label="x.name" :value="x.id" /></el-select
      ><el-select
        v-if="customers.length"
        v-model="filter.customer_id"
        clearable
        filterable
        placeholder="全部客户"
        style="width: 150px"
        @change="load"
        ><el-option v-for="x in customers" :key="x.id" :label="x.name" :value="x.id" /></el-select
      ><el-select
        v-if="links.length"
        v-model="filter.link_id"
        clearable
        filterable
        placeholder="全部链接"
        style="width: 160px"
        @change="load"
        ><el-option v-for="x in links" :key="x.id" :label="x.short_code" :value="x.id" /></el-select
      ><el-button :loading="loading" @click="load">刷新</el-button></PageHeader
    >
    <p class="field-hint" style="margin: 0 0 12px">
      独立 IP 与计费 IP 可能不同：同一 IP 可产生多次入口 PV，但按客户规则只对 IP 计费；溢出行表示超出 N 次后分配给其他客户。
      <el-button link type="primary" @click="openOverflowClicks">查看溢出明细</el-button>
    </p>
    <el-row :gutter="12" style="margin-bottom: 16px">
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>入口 PV</div>
          <strong>{{ formatNumber(overview.pv || overview.clicks) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>独立 IP</div>
          <strong>{{ formatNumber(overview.unique_ips) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>计费 IP</div>
          <strong>{{ formatNumber(overview.billed_ips) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>溢出打开</div>
          <strong>{{ formatNumber(overview.overflow) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>预估收入</div>
          <strong>{{ formatMoney(overview.revenue) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>预估毛利</div>
          <strong>{{ formatMoney(overview.profit) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>留存访问</div>
          <strong>{{ formatNumber(overview.retain_visits) }}</strong></el-card
        ></el-col
      >
      <el-col :xs="12" :sm="8" :md="6"
        ><el-card
          ><div>独立访客（UV）</div>
          <strong>{{ formatNumber(overview.unique_visitors) }}</strong></el-card
        ></el-col
      >
    </el-row>
    <el-card class="page-card" v-loading="loading"><TrendChart :labels="labels" :series="series" /></el-card>
  </div>
</template>
