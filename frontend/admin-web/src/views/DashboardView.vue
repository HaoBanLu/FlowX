<script setup lang="ts">
import { computed, onActivated, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Icon } from '@iconify/vue'
import { api } from '../api/client'
import type { ReportOverview, TrendPoint } from '../api/types'
import PageHeader from '../components/PageHeader.vue'
import TrendChart from '../components/TrendChart.vue'
import { formatMoney, formatNumber, formatPercent } from '../utils/format'
defineOptions({ name: 'DashboardView' })
const overview = ref<Partial<ReportOverview>>({}),
  points = ref<TrendPoint[]>([]),
  health = ref<Record<string, boolean>>({}),
  alerts = ref<Record<string, number>>({}),
  loading = ref(false)
const router = useRouter()
const dependencyNames: Record<string, string> = {
  clickhouse: '分析数据库',
  kafka: '事件队列',
  postgres: '业务数据库',
  valkey: '高速缓存'
}
const alertItems = computed(() => [
  { label: '域名端点异常', value: alerts.value.domain_errors || 0, path: '/distribution/domains' },
  { label: '推广地址异常', value: alerts.value.destination_errors || 0, path: '/alliance/destinations' },
  { label: '回传失败', value: alerts.value.postback_failures || 0, path: '/alliance/postbacks' },
  { label: '批量任务失败', value: alerts.value.job_failures || 0, path: '/distribution/jobs' }
])
const cards = computed(() => [
  {
    label: '点击',
    value: formatNumber(overview.value.clicks),
    icon: 'ep:mouse',
    color: '#5d5fef',
    path: '/data/clicks'
  },
  {
    label: '独立访客',
    value: formatNumber(overview.value.unique_visitors),
    icon: 'ep:user',
    color: '#4389f7',
    path: '/data/clicks'
  },
  {
    label: '转化',
    value: formatNumber(overview.value.conversions),
    icon: 'ep:circle-check',
    color: '#34b27b',
    path: '/data/conversions'
  },
  {
    label: '利润',
    value: formatMoney(overview.value.profit),
    icon: 'ep:wallet',
    color: '#f59e0b',
    path: '/data/reports'
  },
  {
    label: '收入',
    value: formatMoney(overview.value.revenue),
    icon: 'ep:money',
    color: '#10a7a0',
    path: '/data/reports'
  },
  {
    label: '成本',
    value: formatMoney(overview.value.cost),
    icon: 'ep:price-tag',
    color: '#ef5b5b',
    path: '/data/reports'
  },
  {
    label: '转化率',
    value: formatPercent(overview.value.cvr),
    icon: 'ep:data-line',
    color: '#8b5cf6',
    path: '/data/reports'
  },
  {
    label: '投资回报率',
    value: formatPercent(overview.value.roi),
    icon: 'ep:trend-charts',
    color: '#ec4899',
    path: '/data/reports'
  }
])
const labels = computed(() =>
  points.value.map((item) =>
    new Date(item.bucket).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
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
    const [summary, trends, status, alertSummary] = await Promise.all([
      api.get('/reports/overview'),
      api.get('/reports/trends', { params: { range: '24h', interval: 'hour' } }),
      api.get('/system/status'),
      api.get('/dashboard/alerts')
    ])
    overview.value = summary.data.data || {}
    points.value = trends.data.data || []
    health.value = status.data.data?.dependencies || {}
    alerts.value = alertSummary.data.data || {}
  } finally {
    loading.value = false
  }
}
onActivated(load)
</script>
<template>
  <div v-loading="loading">
    <PageHeader title="工作台" description="最近 24 小时运营概览"
      ><el-button @click="load"><Icon icon="ep:refresh" /> 刷新</el-button></PageHeader
    >
    <div class="metric-grid">
      <el-card
        v-for="card in cards"
        :key="card.label"
        class="metric-card"
        role="button"
        tabindex="0"
        @click="router.push(card.path)"
        @keyup.enter="router.push(card.path)"
        ><div class="metric-icon" :style="{ color: card.color, background: `${card.color}16` }">
          <Icon :icon="card.icon" />
        </div>
        <div>
          <div class="metric-label">{{ card.label }}</div>
          <strong>{{ card.value }}</strong>
        </div></el-card
      >
    </div>
    <el-row :gutter="18"
      ><el-col :xs="24" :lg="17"
        ><el-card class="page-card"
          ><template #header><strong>运营趋势</strong></template
          ><TrendChart :labels="labels" :series="series" /></el-card></el-col
      ><el-col :xs="24" :lg="7"
        ><el-card class="page-card health-card"
          ><template #header><strong>系统健康</strong></template
          ><el-empty v-if="!Object.keys(health).length" description="暂无依赖状态" :image-size="70" />
          <div
            v-for="(ok, name) in health"
            :key="name"
            class="health-row"
            role="button"
            tabindex="0"
            @click="router.push('/system/status')"
          >
            <span>{{ dependencyNames[String(name)] || name }}</span><el-tag
              :type="ok ? 'success' : 'danger'"
              effect="light"
              >{{ ok ? '正常' : '异常' }}</el-tag
            >
          </div>
          <el-divider />
          <div
            v-for="item in alertItems"
            :key="item.label"
            class="summary-row actionable"
            role="button"
            tabindex="0"
            @click="router.push(item.path)"
          >
            <span>{{ item.label }}</span><strong :class="{ danger: item.value > 0 }">{{ item.value }}</strong>
          </div>
          <el-divider />
          <div class="summary-row actionable" role="button" tabindex="0" @click="router.push('/risk/events')">
            <span>高风险点击</span><strong>{{ formatNumber(overview.risk_clicks) }}</strong>
          </div>
          <div class="summary-row">
            <span>每次点击收益</span><strong>{{ formatMoney(overview.epc) }}</strong>
          </div></el-card
        ></el-col
      ></el-row
    >
  </div>
</template>
<style scoped>
.metric-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
  margin-bottom: 18px;
}
.metric-card :deep(.el-card__body) {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 18px;
}
.metric-icon {
  width: 46px;
  height: 46px;
  border-radius: 12px;
  display: grid;
  place-items: center;
  font-size: 23px;
}
.metric-label {
  font-size: 13px;
  color: var(--flowx-muted);
  margin-bottom: 7px;
}
.metric-card strong {
  font-size: 22px;
}
.metric-card,
.health-row[role='button'],
.actionable {
  cursor: pointer;
}
.metric-card:hover {
  border-color: var(--el-color-primary-light-5);
  transform: translateY(-1px);
}
.health-card {
  height: 100%;
}
.health-row,
.summary-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  min-height: 43px;
}
.summary-row {
  color: var(--flowx-muted);
}
.summary-row strong {
  color: var(--flowx-text);
}
.summary-row strong.danger {
  color: var(--el-color-danger);
}
@media (max-width: 1199px) {
  .metric-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}
@media (max-width: 767px) {
  .metric-grid {
    grid-template-columns: 1fr 1fr;
    gap: 10px;
  }
  .metric-card :deep(.el-card__body) {
    padding: 13px;
    gap: 9px;
  }
  .metric-icon {
    width: 38px;
    height: 38px;
  }
  .metric-card strong {
    font-size: 17px;
  }
  .health-card {
    margin-top: 18px;
  }
}
</style>
