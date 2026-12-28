<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import type { Channel, Offer, TrackingLink, TrendPoint } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import TrendChart from '../../components/TrendChart.vue'
import { useAuthStore } from '../../stores/auth'
defineOptions({ name: 'ReportsView' })
const auth = useAuthStore()
const range = ref('24h'),
  loading = ref(false),
  points = ref<TrendPoint[]>([]),
  channels = ref<Channel[]>([]),
  offers = ref<Offer[]>([]),
  links = ref<TrackingLink[]>([])
const filter = reactive({ channel_id: '', offer_id: '', link_id: '' })
const labels = computed(() =>
  points.value.map((item) =>
    new Date(item.bucket).toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit' })
  )
)
const series = computed(() => [
  { name: '点击', data: points.value.map((item) => Number(item.clicks || 0)) },
  { name: '转化', data: points.value.map((item) => Number(item.conversions || 0)) },
  { name: '利润', data: points.value.map((item) => Number(item.profit || 0)) }
])
async function load() {
  loading.value = true
  try {
    points.value =
      (await api.get('/reports/trends', { params: { range: range.value, interval: 'hour', ...filter } })).data
        .data || []
  } finally {
    loading.value = false
  }
}
onMounted(async () => {
  if (['admin', 'operator'].includes(auth.user?.role_code || '')) {
    const [c, o, l] = await Promise.all([api.get('/channels'), api.get('/offers'), api.get('/links')])
    channels.value = c.data.data || []
    offers.value = o.data.data || []
    links.value = l.data.data || []
  }
  await load()
})
</script>
<template>
  <div>
    <PageHeader title="汇总报表" description="查看流量、转化和利润的时间趋势"
      ><el-select v-model="range" style="width: 140px" @change="load"
        ><el-option label="最近 24 小时" value="24h" /><el-option label="最近 7 天" value="7d" /></el-select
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
        v-if="offers.length"
        v-model="filter.offer_id"
        clearable
        filterable
        placeholder="全部推广活动"
        style="width: 170px"
        @change="load"
        ><el-option v-for="x in offers" :key="x.id" :label="x.name" :value="x.id" /></el-select
      ><el-select
        v-if="links.length"
        v-model="filter.link_id"
        clearable
        filterable
        placeholder="全部链接"
        style="width: 150px"
        @change="load"
        ><el-option v-for="x in links" :key="x.id" :label="x.short_code" :value="x.id" /></el-select
      ><el-button :loading="loading" @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card" v-loading="loading"><TrendChart :labels="labels" :series="series" /></el-card>
  </div>
</template>
