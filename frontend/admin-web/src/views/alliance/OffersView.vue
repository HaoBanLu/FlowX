<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Advertiser, Offer } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import ListPagination from '../../components/ListPagination.vue'
import { formatMoney } from '../../utils/format'
import { displayLabel } from '../../utils/display'
defineOptions({ name: 'OffersView' })
const items = ref<Offer[]>([]),
  advertisers = ref<Advertiser[]>([]),
  drawer = ref(false),
  saving = ref(false),
  editing = ref<string | null>(null),
  total = ref(0),
  query = reactive({ name: '', status: '', page: 1, page_size: 20 })
const form = reactive({
  advertiser_id: '',
  name: '',
  billing_type: 'cpa',
  revenue_amount: '0.000000',
  default_cost_amount: '0.000000',
  currency: 'CNY',
  daily_budget: null as string | null,
  daily_click_cap: null as number | null,
  daily_conversion_cap: null as number | null,
  attribution_window_hours: 720
})
async function load() {
  const [o, a] = await Promise.all([
    api.get('/offers', { params: query }),
    api.get('/advertisers', { params: { limit: 200 } })
  ])
  items.value = o.data.data?.items || []
  total.value = o.data.data?.total || 0
  advertisers.value = a.data.data || []
}
function open(v?: Offer) {
  editing.value = v?.id || null
  Object.assign(
    form,
    v || {
      advertiser_id: '',
      name: '',
      billing_type: 'cpa',
      revenue_amount: '0.000000',
      default_cost_amount: '0.000000',
      currency: 'CNY',
      daily_budget: null,
      daily_click_cap: null,
      daily_conversion_cap: null,
      attribution_window_hours: 720
    }
  )
  drawer.value = true
}
async function save() {
  saving.value = true
  try {
    if (editing.value) await api.patch(`/offers/${editing.value}`, form)
    else await api.post('/offers', form)
    drawer.value = false
    ElMessage.success('推广活动已保存')
    await load()
  } finally {
    saving.value = false
  }
}
async function status(v: Offer, next: string) {
  const impact = (await api.get(`/offers/${v.id}/impact`)).data.data
  await confirmAction(
    `确认将 ${v.name} 设置为${next === 'active' ? '启用' : '暂停'}？关联推广地址 ${impact.destinations} 个、链接 ${impact.links} 条、历史转化 ${impact.conversions} 条。`,
    '推广活动状态',
    { type: 'warning' }
  )
  await api.post(`/offers/${v.id}/status`, { status: next })
  await load()
}
onMounted(load)
watch(
  () => [query.name, query.status],
  () => {
    query.page = 1
    load()
  }
)
</script>
<template>
  <div>
    <PageHeader title="推广活动" description="配置广告主项目、计费价格、预算与每日限额"
      ><el-input v-model="query.name" clearable placeholder="搜索推广活动" style="width: 200px" /><el-button
        type="primary"
        @click="open()"
        >新增推广活动</el-button
      ></PageHeader
    ><el-card class="page-card"
      ><el-table :data="items"
        ><el-table-column prop="name" label="名称" min-width="180" /><el-table-column
          label="计费方式"
          width="120"
          ><template #default="s">{{ displayLabel(s.row.billing_type) }}</template></el-table-column
        ><el-table-column label="收入单价" width="130"
          ><template #default="s">{{ formatMoney(s.row.revenue_amount) }}</template></el-table-column
        ><el-table-column label="渠道成本" width="130"
          ><template #default="s">{{ formatMoney(s.row.default_cost_amount) }}</template></el-table-column
        ><el-table-column label="日预算" width="130"
          ><template #default="s">{{
            s.row.daily_budget ? formatMoney(s.row.daily_budget) : '不限'
          }}</template></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="操作" width="170" fixed="right"
          ><template #default="s"
            ><el-button link @click="open(s.row as Offer)">编辑</el-button
            ><el-button
              v-if="s.row.status !== 'active'"
              link
              type="primary"
              @click="status(s.row as Offer, 'active')"
              >启用</el-button
            ><el-button v-else link type="warning" @click="status(s.row as Offer, 'paused')"
              >暂停</el-button
            ></template
          ></el-table-column
        ></el-table
      ><ListPagination
        v-model:page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        @change="load"
      />
      ></el-card
    ><el-drawer v-model="drawer" :title="editing ? '编辑推广活动' : '新增推广活动'" size="min(680px,100%)"
      ><el-form label-position="top"
        ><el-divider content-position="left">基础信息</el-divider
        ><el-row :gutter="14"
          ><el-col :sm="12"
            ><el-form-item label="广告主" required
              ><el-select v-model="form.advertiser_id"
                ><el-option
                  v-for="a in advertisers"
                  :key="a.id"
                  :label="a.name"
                  :value="a.id" /></el-select></el-form-item></el-col
          ><el-col :sm="12"
            ><el-form-item label="名称" required
              ><el-input v-model="form.name" /></el-form-item></el-col></el-row
        ><el-divider content-position="left">计费</el-divider
        ><el-row :gutter="14"
          ><el-col :sm="8"
            ><el-form-item label="计费类型"
              ><el-select v-model="form.billing_type"
                ><el-option
                  v-for="v in ['cpc', 'cpa', 'cpl', 'cps', 'revshare']"
                  :key="v"
                  :value="v"
                  :label="v.toUpperCase()" /></el-select></el-form-item></el-col
          ><el-col :sm="8"
            ><el-form-item label="收入单价"><el-input v-model="form.revenue_amount" /></el-form-item></el-col
          ><el-col :sm="8"
            ><el-form-item label="渠道成本"
              ><el-input v-model="form.default_cost_amount" /></el-form-item></el-col></el-row
        ><el-divider content-position="left">预算与限额</el-divider
        ><el-row :gutter="14"
          ><el-col :sm="8"
            ><el-form-item label="日预算"
              ><el-input v-model="form.daily_budget" clearable /></el-form-item></el-col
          ><el-col :sm="8"
            ><el-form-item label="每日点击限额"
              ><el-input-number v-model="form.daily_click_cap" :min="0" /></el-form-item></el-col
          ><el-col :sm="8"
            ><el-form-item label="每日转化限额"
              ><el-input-number
                v-model="form.daily_conversion_cap"
                :min="0" /></el-form-item></el-col></el-row
        ><el-form-item label="归因窗口（小时）"
          ><el-input-number v-model="form.attribution_window_hours" :min="1" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="saving"
          :disabled="!form.name || !form.advertiser_id"
          @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
