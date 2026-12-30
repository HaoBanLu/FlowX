<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import type { Channel, RetainTarget } from '../../api/types'
import { asList } from '../../utils/list'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
defineOptions({ name: 'RetainView' })
const items = ref<RetainTarget[]>([]),
  channels = ref<Channel[]>([]),
  drawer = ref(false),
  saving = ref(false),
  editing = ref(''),
  settings = reactive({
    path_prefix: 'fx',
    default_open_mode: 'iframe',
    rotate_hour: 0,
    rotate_minute: 10,
    rotate_count: 1,
    fallback_retain: true
  }),
  form = reactive({ name: '', target_url: '', weight: 100 })
async function load() {
  items.value = asList<RetainTarget>((await api.get('/retain-targets')).data.data)
  channels.value = asList<Channel>((await api.get('/channels')).data.data)
  Object.assign(settings, (await api.get('/relay-settings')).data.data || {})
}
function open(v?: RetainTarget) {
  editing.value = v?.id || ''
  Object.assign(form, { name: v?.name || '', target_url: v?.target_url || '', weight: v?.weight || 100 })
  drawer.value = true
}
async function save() {
  saving.value = true
  try {
    if (editing.value) await api.patch(`/retain-targets/${editing.value}`, form)
    else await api.post('/retain-targets', form)
    drawer.value = false
    ElMessage.success('留存地址已保存')
    await load()
  } finally {
    saving.value = false
  }
}
async function toggle(v: RetainTarget) {
  await api.post(`/retain-targets/${v.id}/status`, { status: v.status === 'active' ? 'disabled' : 'active' })
  await load()
}
async function saveSettings() {
  const current = (await api.get('/relay-settings')).data.data || {}
  await api.patch('/relay-settings', { ...current, ...settings })
  ElMessage.success('全局策略已保存')
}
async function rotate(v: Channel) {
  const data = (await api.post(`/channels/${v.id}/rotate`)).data.data
  ElMessage.success(`渠道 ${v.name} 已生成 ${data.created} 条新入口`)
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="留存与换链" description="配置自有产品留存地址、全局出链策略，并按渠道立即换链"
      ><el-button @click="load">刷新</el-button
      ><el-button type="primary" @click="open()">新增留存地址</el-button></PageHeader
    >
    <el-alert
      type="info"
      :closable="false"
      show-icon
      style="margin-bottom: 12px"
      title="换链会把旧投放链接改为留存 302；新入口继续在推广链接页查看。定时换链与「每次条数」在此配置，渠道也可单独立即换链。"
    />
    <el-card class="page-card"
      ><template #header>全局策略</template>
      <el-form inline
        ><el-form-item label="路径前缀"
          ><el-input v-model="settings.path_prefix" style="width: 100px" /></el-form-item
        ><el-form-item label="默认打开方式"
          ><el-select v-model="settings.default_open_mode" style="width: 160px"
            ><el-option label="全屏嵌入" value="iframe" /><el-option
              label="直接跳转"
              value="redirect" /><el-option
              label="先统计再跳转"
              value="stats_then_redirect" /></el-select></el-form-item
        ><el-form-item label="换链时刻"
          ><el-input-number v-model="settings.rotate_hour" :min="0" :max="23" /><span style="margin: 0 6px"
            >:</span
          ><el-input-number v-model="settings.rotate_minute" :min="0" :max="59" /></el-form-item
        ><el-form-item label="每次条数"
          ><el-input-number v-model="settings.rotate_count" :min="1" :max="10" /></el-form-item
        ><el-form-item label="无客户可接时走留存"
          ><el-switch v-model="settings.fallback_retain" /></el-form-item
        ><el-button type="primary" @click="saveSettings">保存策略</el-button></el-form
      ></el-card
    >
    <el-card class="page-card" style="margin-top: 16px"
      ><el-table :data="items"
        ><el-table-column prop="name" label="名称" /><el-table-column
          prop="target_url"
          label="留存地址"
          min-width="240" /><el-table-column prop="weight" label="权重" width="80" /><el-table-column
          label="状态"
          width="100"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="操作" width="140"
          ><template #default="s"
            ><el-button link @click="open(s.row as RetainTarget)">编辑</el-button
            ><el-button link @click="toggle(s.row as RetainTarget)">{{
              s.row.status === 'active' ? '停用' : '启用'
            }}</el-button></template
          ></el-table-column
        ><template #empty><el-empty description="暂无留存地址" /></template></el-table
    ></el-card>
    <el-card class="page-card" style="margin-top: 16px"
      ><template #header>渠道换链</template>
      <el-table :data="channels"
        ><el-table-column prop="name" label="渠道" /><el-table-column label="自动换链"
          ><template #default="s">{{ s.row.rotate_enabled ? '开启' : '关闭' }}</template></el-table-column
        ><el-table-column label="操作" width="120"
          ><template #default="s"
            ><el-button link @click="rotate(s.row as Channel)">立即换链</el-button></template
          ></el-table-column
        ></el-table
      ></el-card
    >
    <el-drawer v-model="drawer" :title="editing ? '编辑留存地址' : '新增留存地址'" size="min(480px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="地址" required><el-input v-model="form.target_url" /></el-form-item
        ><el-form-item label="权重"><el-input-number v-model="form.weight" :min="1" /></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.name || !form.target_url" @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
