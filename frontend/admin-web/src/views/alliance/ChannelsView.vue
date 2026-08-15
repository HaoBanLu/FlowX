<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatMoney, formatTime } from '../../utils/format'
const items = ref<any[]>([]),
  loading = ref(false),
  drawer = ref(false),
  saving = ref(false),
  editing = ref<string | null>(null),
  query = reactive({ name: '', status: '' }),
  form = reactive({ name: '', default_cost: '0.000000' })
const visible = computed(() =>
  items.value.filter(
    (x) => (!query.name || x.name?.includes(query.name)) && (!query.status || x.status === query.status)
  )
)
async function load() {
  loading.value = true
  try {
    items.value = (await api.get('/channels')).data.data || []
  } finally {
    loading.value = false
  }
}
function open(v?: any) {
  editing.value = v?.id || null
  Object.assign(form, { name: v?.name || '', default_cost: v?.default_cost || '0.000000' })
  drawer.value = true
}
async function save() {
  saving.value = true
  try {
    if (editing.value) await api.patch(`/channels/${editing.value}`, form)
    else await api.post('/channels', form)
    drawer.value = false
    ElMessage.success('渠道已保存')
    await load()
  } finally {
    saving.value = false
  }
}
async function toggle(v: any) {
  await ElMessageBox.confirm(`确认切换渠道 ${v.name} 的状态？`, '状态变更', { type: 'warning' })
  await api.post(`/channels/${v.id}/status`, { status: v.status === 'active' ? 'disabled' : 'active' })
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="流量渠道" description="管理流量合作方、默认成本和账户状态"
      ><el-button :loading="loading" @click="load">刷新</el-button
      ><el-button type="primary" @click="open()">新增渠道</el-button></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="名称"><el-input v-model="query.name" clearable /></el-form-item
        ><el-form-item label="状态"
          ><el-select v-model="query.status" clearable
            ><el-option label="启用" value="active" /><el-option
              label="停用"
              value="disabled" /></el-select></el-form-item></el-form
      ><el-table v-loading="loading" :data="visible"
        ><el-table-column prop="name" label="名称" min-width="180" /><el-table-column
          label="默认成本"
          width="140"
          ><template #default="s">{{ formatMoney(s.row.default_cost) }}</template></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="创建时间" width="180"
          ><template #default="s">{{ formatTime(s.row.created_at) }}</template></el-table-column
        ><el-table-column label="操作" width="140" fixed="right"
          ><template #default="s"
            ><el-button link @click="open(s.row)">编辑</el-button
            ><el-button
              link
              :type="s.row.status === 'active' ? 'danger' : 'primary'"
              @click="toggle(s.row)"
              >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
            ></template
          ></el-table-column
        ></el-table
      ></el-card
    ><el-drawer v-model="drawer" :title="editing ? '编辑渠道' : '新增渠道'" size="min(520px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="默认单次成本"><el-input v-model="form.default_cost" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.name" @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
