<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import type { DetailRecord, DomainEndpoint } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
import ListPagination from '../../components/ListPagination.vue'
defineOptions({ name: 'DomainsView' })
const items = ref<DomainEndpoint[]>([]),
  drawer = ref(false),
  editingId = ref(''),
  loading = ref(false),
  saving = ref(false),
  detail = ref<DetailRecord | null>(null),
  total = ref(0),
  page = ref(1),
  pageSize = ref(20)
const form = reactive({ hostname: '', port: 443, tls_enabled: true })
async function load() {
  loading.value = true
  try {
    const data = (
      await api.get('/domain-endpoints', { params: { page: page.value, page_size: pageSize.value } })
    ).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
  } finally {
    loading.value = false
  }
}
async function save() {
  saving.value = true
  try {
    if (editingId.value) await api.patch(`/domain-endpoints/${editingId.value}`, form)
    else await api.post('/domain-endpoints', form)
    drawer.value = false
    ElMessage.success('域名端点已创建')
    await load()
  } finally {
    saving.value = false
  }
}
function open(row?: DomainEndpoint) {
  editingId.value = row?.id || ''
  Object.assign(form, row || { hostname: '', port: 443, tls_enabled: true })
  drawer.value = true
}
async function check(row: DomainEndpoint) {
  const r = await api.post(`/domain-endpoints/${row.id}/health-check`)
  detail.value = { ...row, ...r.data.data }
  ElMessage.success('检测完成')
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="域名端点" description="管理入口域名、端口、加密连接与外部可用性"
      ><el-button :loading="loading" @click="load">刷新</el-button
      ><el-button type="primary" @click="open()">新增端点</el-button></PageHeader
    ><el-card class="page-card"
      ><el-table v-loading="loading" :data="items"
        ><el-table-column prop="hostname" label="域名" min-width="190" /><el-table-column
          prop="port"
          label="端口"
          width="90" /><el-table-column label="加密连接" width="100"
          ><template #default="s"
            ><el-tag :type="s.row.tls_enabled ? 'success' : 'info'">{{
              s.row.tls_enabled ? '启用' : '关闭'
            }}</el-tag></template
          ></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column prop="dns_status" label="域名解析" width="100" /><el-table-column
          prop="tcp_status"
          label="端口连接"
          width="100" /><el-table-column prop="tls_status" label="证书检测" width="110" /><el-table-column
          label="证书到期"
          width="180"
          ><template #default="s">{{ formatTime(s.row.certificate_expires_at) }}</template></el-table-column
        ><el-table-column label="操作" width="160" fixed="right"
          ><template #default="s"
            ><el-button link type="primary" @click="open(s.row as DomainEndpoint)">编辑</el-button
            ><el-button link type="primary" @click="check(s.row as DomainEndpoint)"
              >立即检查</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无域名端点" /></template></el-table
      ><ListPagination
        v-model:page="page"
        v-model:page-size="pageSize"
        :total="total"
        @change="load" /></el-card
    ><el-drawer v-model="drawer" :title="editingId ? '编辑域名端点' : '新增域名端点'" size="min(520px,100%)"
      ><el-alert
        title="默认推荐加密连接的 443 端口；非标准端口需确认代理、防火墙和浏览器兼容性。"
        type="info"
        :closable="false"
      /><el-form label-position="top" style="margin-top: 18px"
        ><el-form-item label="域名" required
          ><el-input v-model="form.hostname" placeholder="track.example.com" /></el-form-item
        ><el-form-item label="端口"
          ><el-input-number v-model="form.port" :min="1" :max="65535" /></el-form-item
        ><el-form-item label="启用加密连接"><el-switch v-model="form.tls_enabled" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.hostname" @click="save"
          >保存并检测</el-button
        ></template
      ></el-drawer
    ><el-drawer
      :model-value="!!detail"
      @update:model-value="detail = null"
      title="端点检测结果"
      size="min(520px,100%)"
      ><el-descriptions v-if="detail" :column="1" border
        ><el-descriptions-item v-for="(v, k) in detail" :key="k" :label="String(k)">{{
          v
        }}</el-descriptions-item></el-descriptions
      ></el-drawer
    >
  </div>
</template>
