<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Customer, CustomerLink } from '../../api/types'
import { asList } from '../../utils/list'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import ListPagination from '../../components/ListPagination.vue'
import { readQueryString, replaceRouteQuery } from '../../utils/routeFilters'
defineOptions({ name: 'CustomerLinksView' })
const route = useRoute()
const router = useRouter()
const items = ref<CustomerLink[]>([]),
  customers = ref<Customer[]>([]),
  loading = ref(false),
  drawer = ref(false),
  saving = ref(false),
  editing = ref<string | null>(null),
  total = ref(0),
  query = reactive({ customer_id: '', status: '', page: 1, page_size: 20 }),
  form = reactive({ customer_id: '', name: '', target_url: '', weight: 100, iframe_allowed: true })
async function load() {
  loading.value = true
  try {
    const data = (await api.get('/customer-links', { params: query })).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
    customers.value = asList<Customer>((await api.get('/customers')).data.data)
  } finally {
    loading.value = false
  }
}
function open(v?: CustomerLink) {
  editing.value = v?.id || null
  Object.assign(form, {
    customer_id: v?.customer_id || customers.value[0]?.id || '',
    name: v?.name || '',
    target_url: v?.target_url || '',
    weight: v?.weight || 100,
    iframe_allowed: v?.iframe_allowed ?? true
  })
  drawer.value = true
}
async function save() {
  saving.value = true
  try {
    if (editing.value) await api.patch(`/customer-links/${editing.value}`, form)
    else await api.post('/customer-links', form)
    drawer.value = false
    ElMessage.success('客户链接已保存')
    await load()
  } finally {
    saving.value = false
  }
}
async function toggle(v: CustomerLink) {
  await confirmAction(`确认切换链接 ${v.name} 的状态？`, '状态变更', { type: 'warning' })
  await api.post(`/customer-links/${v.id}/status`, { status: v.status === 'active' ? 'disabled' : 'active' })
  await load()
}
async function check(v: CustomerLink) {
  const data = (await api.post(`/customer-links/${v.id}/health-check`)).data.data
  ElMessage.success(data.health_note || '检测完成')
  await load()
}
function applyRouteFilters() {
  const customerId = readQueryString(route, 'customer_id')
  if (customerId) query.customer_id = customerId
}
onMounted(() => {
  applyRouteFilters()
  load()
})
watch(
  () => readQueryString(route, 'customer_id'),
  () => {
    applyRouteFilters()
    query.page = 1
    load()
  }
)
watch(
  () => [query.customer_id, query.status],
  () => {
    query.page = 1
    load()
  }
)
watch(
  () => query.customer_id,
  (customerId) => {
    if (readQueryString(route, 'customer_id') === customerId) return
    replaceRouteQuery(router, route, { customer_id: customerId })
  }
)
</script>
<template>
  <div>
    <PageHeader title="客户链接" description="维护客户产品地址、权重和是否允许被嵌入"
      ><el-button :loading="loading" @click="load">刷新</el-button
      ><el-button type="primary" @click="open()">新增链接</el-button></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="客户"
          ><el-select v-model="query.customer_id" clearable filterable
            ><el-option
              v-for="x in customers"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="状态"
          ><el-select v-model="query.status" clearable
            ><el-option label="启用" value="active" /><el-option label="停用" value="disabled" /><el-option
              label="异常"
              value="unhealthy" /></el-select></el-form-item></el-form
      ><el-table v-loading="loading" :data="items"
        ><el-table-column prop="customer_name" label="客户" min-width="140" /><el-table-column
          prop="name"
          label="名称"
          min-width="140" /><el-table-column
          prop="target_url"
          label="产品地址"
          min-width="240"
          show-overflow-tooltip /><el-table-column prop="weight" label="权重" width="80" /><el-table-column
          label="可嵌入"
          width="90"
          ><template #default="s">{{ s.row.iframe_allowed ? '是' : '否' }}</template></el-table-column
        ><el-table-column label="状态" width="100"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column prop="health_note" label="检测结果" min-width="140" /><el-table-column
          label="操作"
          width="200"
          fixed="right"
          ><template #default="s"
            ><el-button link @click="open(s.row as CustomerLink)">编辑</el-button
            ><el-button link @click="check(s.row as CustomerLink)">检测</el-button
            ><el-button
              link
              :type="s.row.status === 'active' ? 'danger' : 'primary'"
              @click="toggle(s.row as CustomerLink)"
              >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无客户链接" /></template></el-table
      ><ListPagination
        v-model:page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        @change="load"
    /></el-card>
    <el-drawer v-model="drawer" :title="editing ? '编辑客户链接' : '新增客户链接'" size="min(520px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="客户" required
          ><el-select v-model="form.customer_id" filterable
            ><el-option
              v-for="x in customers"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="产品地址" required
          ><el-input v-model="form.target_url" placeholder="https://" /></el-form-item
        ><el-form-item label="权重"><el-input-number v-model="form.weight" :min="1" /></el-form-item
        ><el-form-item label="允许被 iframe"
          ><el-switch v-model="form.iframe_allowed" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.name || !form.target_url" @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
