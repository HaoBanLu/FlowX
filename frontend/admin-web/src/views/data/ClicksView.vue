<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../api/client'
import type { ClickRow, DetailRecord } from '../../api/types'
import CopyText from '../../components/CopyText.vue'
import PageHeader from '../../components/PageHeader.vue'
import { formatTime } from '../../utils/format'
import ListPagination from '../../components/ListPagination.vue'
defineOptions({ name: 'ClicksView' })
const items = ref<ClickRow[]>([]),
  loading = ref(false),
  drawer = ref(false),
  selected = ref<DetailRecord>({}),
  total = ref(0),
  dateRange = ref<string[]>([])
const filter = reactive({ click_id: '', device: '', min_risk: 0, from: '', to: '', page: 1, page_size: 20 })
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
onMounted(load)
watch(
  () => [filter.click_id, filter.device, filter.min_risk, filter.from, filter.to],
  () => {
    filter.page = 1
    load()
  }
)
watch(dateRange, (value) => {
  filter.from = value?.[0] || ''
  filter.to = value?.[1] || ''
})
</script>
<template>
  <div>
    <PageHeader title="点击明细" description="查询入口、设备、风险与完整事件链"
      ><el-button @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="关键词"
          ><el-input
            v-model="filter.click_id"
            clearable
            placeholder="点击编号、渠道、推广活动或渠道参数" /></el-form-item
        ><el-form-item label="设备"
          ><el-select v-model="filter.device" clearable
            ><el-option label="桌面端" value="desktop" /><el-option
              label="移动端"
              value="mobile" /></el-select></el-form-item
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
        ><el-table-column label="点击编号" min-width="230"
          ><template #default="scope"><CopyText :text="scope.row.click_id" /></template></el-table-column
        ><el-table-column
          prop="channel_id"
          label="渠道"
          min-width="170"
          show-overflow-tooltip /><el-table-column
          prop="offer_id"
          label="推广活动"
          min-width="170"
          show-overflow-tooltip /><el-table-column prop="device" label="设备" width="100" /><el-table-column
          prop="browser"
          label="浏览器"
          width="120" /><el-table-column prop="sub1" label="渠道参数" width="140" /><el-table-column
          label="风险分"
          width="100"
          fixed="right"
          ><template #default="scope"
            ><el-tag
              :type="
                scope.row.risk_score >= 70 ? 'danger' : scope.row.risk_score >= 40 ? 'warning' : 'success'
              "
              >{{ scope.row.risk_score || 0 }}</el-tag
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无点击数据" /></template></el-table
      ><ListPagination
        v-model:page="filter.page"
        v-model:page-size="filter.page_size"
        :total="total"
        @change="load" /></el-card
    ><el-drawer v-model="drawer" title="完整点击链路" size="min(680px, 100%)"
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
