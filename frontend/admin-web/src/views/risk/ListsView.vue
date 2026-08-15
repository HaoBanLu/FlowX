<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import CopyText from '../../components/CopyText.vue'
const items = ref<any[]>([]),
  drawer = ref(false),
  saving = ref(false),
  filter = reactive({ list_type: '', subject_type: '' }),
  form = reactive({ list_type: 'black', subject_type: 'ip', value: '', scope_type: 'global', reason: '' })
const visible = computed(() =>
  items.value.filter(
    (x) =>
      (!filter.list_type || x.list_type === filter.list_type) &&
      (!filter.subject_type || x.subject_type === filter.subject_type)
  )
)
async function load() {
  items.value = (await api.get('/risk-lists')).data.data || []
}
async function save() {
  saving.value = true
  try {
    await api.post('/risk-lists', form)
    drawer.value = false
    ElMessage.success('名单规则已保存')
    await load()
  } finally {
    saving.value = false
  }
}
async function remove(row: any) {
  await ElMessageBox.confirm('删除后将立即停止命中该规则，确认继续？', '删除名单', { type: 'warning' })
  await api.delete(`/risk-lists/${row.id}`)
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="黑白名单" description="按主体和业务范围控制流量风险处置"
      ><el-button @click="load">刷新</el-button
      ><el-button type="primary" @click="drawer = true">新增名单</el-button></PageHeader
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
      ><el-table :data="visible"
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
            ><el-button link type="danger" @click="remove(s.row)">删除</el-button></template
          ></el-table-column
        ><template #empty><el-empty description="暂无名单规则" /></template></el-table></el-card
    ><el-drawer v-model="drawer" title="新增名单规则" size="min(540px,100%)"
      ><el-alert
        title="黑名单可能直接拒绝或降权流量，请确认主体值和生效范围。"
        type="warning"
        :closable="false"
      /><el-form label-position="top" style="margin-top: 18px"
        ><el-form-item label="名单类型"
          ><el-radio-group v-model="form.list_type"
            ><el-radio value="black">黑名单</el-radio
            ><el-radio value="white">白名单</el-radio></el-radio-group
          ></el-form-item
        ><el-form-item label="主体类型"
          ><el-select v-model="form.subject_type"
            ><el-option label="IP" value="ip" /><el-option label="匿名用户" value="subject" /><el-option
              label="渠道"
              value="channel" /><el-option label="推广活动" value="offer" /></el-select></el-form-item
        ><el-form-item label="主体值" required><el-input v-model="form.value" /></el-form-item
        ><el-form-item label="原因" required
          ><el-input v-model="form.reason" type="textarea" :rows="3" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.value || !form.reason" @click="save"
          >保存规则</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
