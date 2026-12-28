<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { RiskListEntry } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import CopyText from '../../components/CopyText.vue'
import ListPagination from '../../components/ListPagination.vue'
defineOptions({ name: 'ListsView' })
const items = ref<RiskListEntry[]>([]),
  drawer = ref(false),
  saving = ref(false),
  editingId = ref(''),
  total = ref(0),
  filter = reactive({ list_type: '', subject_type: '', page: 1, page_size: 20 }),
  form = reactive({
    list_type: 'black',
    subject_type: 'ip',
    value: '',
    scope_type: 'global',
    reason: '',
    expires_at: null as string | null
  })
async function load() {
  const data = (await api.get('/risk-lists', { params: filter })).data.data
  items.value = data?.items || []
  total.value = data?.total || 0
}
async function save() {
  saving.value = true
  try {
    if (editingId.value) await api.patch(`/risk-lists/${editingId.value}`, form)
    else await api.post('/risk-lists', form)
    drawer.value = false
    ElMessage.success('名单规则已保存')
    await load()
  } finally {
    saving.value = false
  }
}
function openCreate() {
  editingId.value = ''
  Object.assign(form, {
    list_type: 'black',
    subject_type: 'ip',
    value: '',
    scope_type: 'global',
    reason: '',
    expires_at: null
  })
  drawer.value = true
}
function openEdit(row: RiskListEntry) {
  editingId.value = row.id
  Object.assign(form, {
    list_type: row.list_type,
    subject_type: row.subject_type,
    value: row.value_hash,
    scope_type: row.scope_type,
    reason: row.reason,
    expires_at: row.expires_at || null
  })
  drawer.value = true
}
async function remove(row: RiskListEntry) {
  await confirmAction('删除后将立即停止命中该规则，确认继续？', '删除名单', { type: 'warning' })
  await api.delete(`/risk-lists/${row.id}`)
  await load()
}
onMounted(load)
watch(
  () => [filter.list_type, filter.subject_type],
  () => {
    filter.page = 1
    load()
  }
)
</script>
<template>
  <div>
    <PageHeader title="黑白名单" description="按主体和业务范围控制流量风险处置"
      ><el-button @click="load">刷新</el-button
      ><el-button type="primary" @click="openCreate">新增名单</el-button></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="名单"
          ><el-select v-model="filter.list_type" clearable
            ><el-option label="黑名单" value="black" /><el-option
              label="白名单"
              value="white" /></el-select></el-form-item
        ><el-form-item label="主体"
          ><el-select v-model="filter.subject_type" clearable
            ><el-option label="IP" value="ip" /><el-option label="匿名用户" value="subject" /><el-option
              label="渠道"
              value="channel" /><el-option
              label="推广活动"
              value="offer" /></el-select></el-form-item></el-form
      ><el-table :data="items"
        ><el-table-column label="名单" width="100"
          ><template #default="s"
            ><el-tag :type="s.row.list_type === 'black' ? 'danger' : 'success'">{{
              s.row.list_type === 'black' ? '黑名单' : '白名单'
            }}</el-tag></template
          ></el-table-column
        ><el-table-column prop="subject_type" label="主体类型" width="120" /><el-table-column
          label="主体摘要"
          min-width="220"
          ><template #default="s"><CopyText :text="s.row.value_hash || '--'" /></template></el-table-column
        ><el-table-column prop="scope_type" label="范围" width="120" /><el-table-column
          prop="reason"
          label="原因"
          min-width="220"
          show-overflow-tooltip /><el-table-column label="操作" width="90" fixed="right"
          ><template #default="s"
            ><el-button link @click="openEdit(s.row as RiskListEntry)">编辑</el-button
            ><el-button link type="danger" @click="remove(s.row as RiskListEntry)">删除</el-button></template
          ></el-table-column
        ><template #empty><el-empty description="暂无名单规则" /></template></el-table
      ><ListPagination
        v-model:page="filter.page"
        v-model:page-size="filter.page_size"
        :total="total"
        @change="load" /></el-card
    ><el-drawer v-model="drawer" :title="editingId ? '编辑名单规则' : '新增名单规则'" size="min(540px,100%)"
      ><el-alert
        title="黑名单可能直接拒绝或降权流量，请确认主体值和生效范围。"
        type="warning"
        :closable="false"
      /><el-form label-position="top" style="margin-top: 18px"
        ><el-form-item label="名单类型"
          ><el-radio-group v-model="form.list_type" :disabled="!!editingId"
            ><el-radio value="black">黑名单</el-radio
            ><el-radio value="white">白名单</el-radio></el-radio-group
          ></el-form-item
        ><el-form-item label="主体类型"
          ><el-select v-model="form.subject_type" :disabled="!!editingId"
            ><el-option label="IP" value="ip" /><el-option label="匿名用户" value="subject" /><el-option
              label="渠道"
              value="channel" /><el-option label="推广活动" value="offer" /></el-select></el-form-item
        ><el-form-item label="主体值" required
          ><el-input v-model="form.value" :disabled="!!editingId" /></el-form-item
        ><el-form-item label="原因" required
          ><el-input v-model="form.reason" type="textarea" :rows="3" /></el-form-item
        ><el-form-item label="有效期"
          ><el-date-picker
            v-model="form.expires_at"
            type="datetime"
            value-format="YYYY-MM-DDTHH:mm:ssZ"
            clearable /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.value || !form.reason" @click="save"
          >保存规则</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
