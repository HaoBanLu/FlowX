<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import TrendChart from '../../components/TrendChart.vue'
const range = ref('24h'),
  loading = ref(false),
  points = ref<any[]>([])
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
      (await api.get('/reports/trends', { params: { range: range.value, interval: 'hour' } })).data.data || []
  } finally {
    loading.value = false
  }
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="汇总报表" description="查看流量、转化和利润的时间趋势"
      ><el-select v-model="range" style="width: 140px" @change="load"
        ><el-option label="最近 24 小时" value="24h" /><el-option label="最近 7 天" value="7d" /></el-select
      ><el-button :loading="loading" @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card" v-loading="loading"><TrendChart :labels="labels" :series="series" /></el-card>
  </div>
</template>
