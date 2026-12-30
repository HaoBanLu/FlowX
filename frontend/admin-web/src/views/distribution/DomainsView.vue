<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import type { EntryDomain, EntryPort } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
import ListPagination from '../../components/ListPagination.vue'
defineOptions({ name: 'DomainsView' })
const items = ref<EntryDomain[]>([]),
  ports = ref<EntryPort[]>([]),
  drawer = ref(false),
  portDrawer = ref(false),
  editingId = ref(''),
  loading = ref(false),
  saving = ref(false),
  total = ref(0),
  page = ref(1),
  pageSize = ref(20)
const form = reactive({ hostname: '', wildcard: true, access_mode: 'direct' })
const portForm = reactive({ port: 8088, tls_enabled: false })
async function load() {
  loading.value = true
  try {
    const data = (
      await api.get('/entry-domains', { params: { page: page.value, page_size: pageSize.value } })
    ).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
    ports.value = (await api.get('/entry-ports')).data.data || []
  } finally {
    loading.value = false
  }
}
async function save() {
  saving.value = true
  try {
    if (editingId.value) await api.patch(`/entry-domains/${editingId.value}`, form)
    else await api.post('/entry-domains', form)
    drawer.value = false
    ElMessage.success('入口域名已保存')
    await load()
  } finally {
    saving.value = false
  }
}
function open(row?: EntryDomain) {
  editingId.value = row?.id || ''
  Object.assign(form, row || { hostname: '', wildcard: true, access_mode: 'direct' })
  if (!row && form.hostname === 'localhost') form.wildcard = false
  drawer.value = true
}
async function check(row: EntryDomain) {
  await api.post(`/entry-domains/${row.id}/health-check`)
  ElMessage.success('检测完成')
  await load()
}
async function toggle(row: EntryDomain) {
  await api.post(`/entry-domains/${row.id}/status`, {
    status: row.status === 'active' ? 'disabled' : 'active'
  })
  await load()
}
async function savePort() {
  await api.post('/entry-ports', portForm)
  ElMessage.success('端口已保存')
  portDrawer.value = false
  await load()
}
async function togglePort(row: EntryPort) {
  await api.post(`/entry-ports/${row.port}/status`, { enabled: !row.enabled })
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="入口域名" description="维护全局入口域名池和可出链端口"
      ><el-button :loading="loading" @click="load">刷新</el-button
      ><el-button @click="portDrawer = true">新增端口</el-button
      ><el-button type="primary" @click="open()">新增域名</el-button></PageHeader
    >
    <el-card class="page-card"
      ><el-table v-loading="loading" :data="items"
        ><el-table-column prop="hostname" label="域名" min-width="180" /><el-table-column
          label="泛解析"
          width="90"
          ><template #default="s">{{ s.row.wildcard ? '是' : '否' }}</template></el-table-column
        ><el-table-column prop="access_mode" label="接入" width="90" /><el-table-column
          label="状态"
          width="100"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column prop="last_check_note" label="最近检测" min-width="140" /><el-table-column
          label="检测时间"
          width="180"
          ><template #default="s">{{ formatTime(s.row.last_checked_at) }}</template></el-table-column
        ><el-table-column label="操作" width="180" fixed="right"
          ><template #default="s"
            ><el-button link @click="open(s.row as EntryDomain)">编辑</el-button
            ><el-button link @click="check(s.row as EntryDomain)">检测</el-button
            ><el-button link @click="toggle(s.row as EntryDomain)">{{
              s.row.status === 'active' ? '停用' : '启用'
            }}</el-button></template
          ></el-table-column
        ><template #empty><el-empty description="暂无入口域名" /></template></el-table
      ><ListPagination v-model:page="page" v-model:page-size="pageSize" :total="total" @change="load"
    /></el-card>
    <el-card class="page-card" style="margin-top: 16px"
      ><template #header>出链端口</template>
      <el-table :data="ports"
        ><el-table-column prop="port" label="端口" /><el-table-column label="TLS"
          ><template #default="s">{{ s.row.tls_enabled ? '是' : '否' }}</template></el-table-column
        ><el-table-column label="状态"
          ><template #default="s"><StatusTag :value="s.row.enabled" /></template></el-table-column
        ><el-table-column label="操作" width="100"
          ><template #default="s"
            ><el-button link @click="togglePort(s.row as EntryPort)">{{
              s.row.enabled ? '停用' : '启用'
            }}</el-button></template
          ></el-table-column
        ></el-table
      ></el-card
    >
    <el-drawer v-model="drawer" :title="editingId ? '编辑入口域名' : '新增入口域名'" size="min(480px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="主机名" required
          ><el-input v-model="form.hostname" placeholder="example.com 或 localhost" /></el-form-item
        ><el-form-item label="泛解析"><el-switch v-model="form.wildcard" /></el-form-item
        ><el-form-item label="接入方式"
          ><el-select v-model="form.access_mode"
            ><el-option label="直连" value="direct" /><el-option
              label="CDN"
              value="cdn" /></el-select></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.hostname" @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
    <el-drawer v-model="portDrawer" title="新增端口" size="min(420px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="端口"
          ><el-input-number v-model="portForm.port" :min="1" :max="65535" /></el-form-item
        ><el-form-item label="TLS"><el-switch v-model="portForm.tls_enabled" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="portDrawer = false">取消</el-button
        ><el-button type="primary" @click="savePort">保存</el-button></template
      ></el-drawer
    >
  </div>
</template>
