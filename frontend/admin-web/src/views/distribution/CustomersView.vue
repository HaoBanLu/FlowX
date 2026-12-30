<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Customer } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import ListPagination from '../../components/ListPagination.vue'
import { formatMoney, formatTime } from '../../utils/format'
defineOptions({ name: 'CustomersView' })
const router = useRouter()
const quotaPresets = [3, 5, 10]
const pricePresets = ['0.500000', '1.000000', '2.000000', '5.000000']
const items = ref<Customer[]>([]),
  loading = ref(false),
  drawer = ref(false),
  saving = ref(false),
  editing = ref<string | null>(null),
  total = ref(0),
  query = reactive({ name: '', status: '', page: 1, page_size: 20 }),
  form = reactive({
    name: '',
    ip_price: '0.000000',
    ip_pv_quota: 3,
    daily_ip_cap: null as number | null,
    sort_order: 100,
    remark: ''
  })
async function load() {
  loading.value = true
  try {
    const data = (await api.get('/customers', { params: query })).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
  } finally {
    loading.value = false
  }
}
function open(v?: Customer) {
  editing.value = v?.id || null
  Object.assign(form, {
    name: v?.name || '',
    ip_price: v?.ip_price || '0.000000',
    ip_pv_quota: v?.ip_pv_quota || 3,
    daily_ip_cap: v?.daily_ip_cap ?? null,
    sort_order: v?.sort_order || 100,
    remark: v?.remark || ''
  })
  drawer.value = true
}
async function save() {
  saving.value = true
  try {
    if (editing.value) await api.patch(`/customers/${editing.value}`, form)
    else await api.post('/customers', form)
    drawer.value = false
    ElMessage.success('客户已保存')
    await load()
  } finally {
    saving.value = false
  }
}
function setQuota(n: number) {
  form.ip_pv_quota = n
}
function setPrice(value: string) {
  form.ip_price = value
}
function goLinks(customerId: string) {
  router.push({ path: '/distribution/customer-links', query: { customer_id: customerId } })
}
function goReports(customerId: string) {
  router.push({ path: '/distribution/reports', query: { customer_id: customerId } })
}
function goClicks(customerId: string) {
  router.push({ path: '/distribution/clicks', query: { customer_id: customerId } })
}
async function toggle(v: Customer) {
  await confirmAction(`确认切换客户 ${v.name} 的状态？启用前至少需要一条启用的产品链接。`, '状态变更', {
    type: 'warning'
  })
  await api.post(`/customers/${v.id}/status`, { status: v.status === 'active' ? 'disabled' : 'active' })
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
    <PageHeader
      title="客户"
      description="客户只按 IP 计费：同一访客 IP 当天第 1 次成功打开计 1 个计费 IP，在 N 次配额内可多次转发（只增 PV）"
      ><el-button :loading="loading" @click="load">刷新</el-button
      ><el-button type="primary" @click="open()">新增客户</el-button></PageHeader
    ><el-card class="page-card"
      ><el-alert
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 12px"
        title="高价客户优先接量：列表按 IP 单价从高到低排序；同一 IP 当天先打满单价高的客户 N 次，再溢出给其他客户；计费仍按每个客户 1 IP 计 1 次收入。"
      />
      <el-form inline
        ><el-form-item label="名称"><el-input v-model="query.name" clearable /></el-form-item
        ><el-form-item label="状态"
          ><el-select v-model="query.status" clearable
            ><el-option label="启用" value="active" /><el-option
              label="停用"
              value="disabled" /></el-select></el-form-item></el-form
      ><el-table v-loading="loading" :data="items"
        ><el-table-column prop="name" label="名称" min-width="160" /><el-table-column
          label="IP 单价"
          width="120"
          ><template #default="s">{{ formatMoney(s.row.ip_price) }}</template></el-table-column
        ><el-table-column prop="ip_pv_quota" label="每 IP 次数 N" width="110" /><el-table-column
          prop="sort_order"
          label="排序"
          width="80" /><el-table-column
          label="日 IP 上限"
          width="110"
          ><template #default="s">{{ s.row.daily_ip_cap ?? '不限' }}</template></el-table-column
        ><el-table-column prop="link_count" label="产品链接" width="100" /><el-table-column
          label="状态"
          width="100"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="更新时间" width="180"
          ><template #default="s">{{ formatTime(s.row.updated_at) }}</template></el-table-column
        ><el-table-column label="操作" width="340" fixed="right"
          ><template #default="s"
            ><el-button link @click="goClicks(s.row.id)">明细</el-button
            ><el-button link @click="goReports(s.row.id)">报表</el-button
            ><el-button link @click="goLinks(s.row.id)">产品链接</el-button
            ><el-button link @click="open(s.row as Customer)">编辑</el-button
            ><el-button
              link
              :type="s.row.status === 'active' ? 'danger' : 'primary'"
              @click="toggle(s.row as Customer)"
              >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无客户" /></template></el-table
      ><ListPagination
        v-model:page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        @change="load"
    /></el-card>
    <el-drawer v-model="drawer" :title="editing ? '编辑客户' : '新增客户'" size="min(520px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="IP 单价" required
          ><div style="display: flex; flex-wrap: wrap; gap: 8px; align-items: center; width: 100%"
            ><el-input v-model="form.ip_price" style="max-width: 160px" />
            ><el-button
              v-for="p in pricePresets"
              :key="p"
              size="small"
              @click="setPrice(p)"
              >{{ formatMoney(p) }}</el-button
            ></div
          >
          <div class="field-hint">分配时按单价从高到低；同价时再比排序号</div></el-form-item
        ><el-form-item label="每 IP 入口次数（N）"
          ><div style="display: flex; flex-wrap: wrap; gap: 8px; align-items: center; width: 100%"
            ><el-input-number v-model="form.ip_pv_quota" :min="1" :max="100" />
            ><el-button v-for="n in quotaPresets" :key="n" size="small" @click="setQuota(n)">{{ n }} 次</el-button></div
          >
          <div class="field-hint">同一 IP 在 N 次内只增加 PV；超出部分会按单价溢出给其他客户</div></el-form-item
        ><el-form-item label="日 IP 上限（空表示不限）"
          ><el-input-number v-model="form.daily_ip_cap" :min="0" :controls="false" /></el-form-item
        ><el-form-item label="排序（同价时生效，越小越靠前）"
          ><el-input-number v-model="form.sort_order" :min="1" /></el-form-item
        ><el-form-item label="备注"><el-input v-model="form.remark" type="textarea" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.name" @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
