<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
const navigator = window.navigator
const items = ref<any[]>([]),
  channels = ref<any[]>([]),
  rules = ref<any[]>([]),
  domains = ref<any[]>([]),
  drawer = ref(false),
  saving = ref(false)
const form = reactive({
  link_type: 'smart',
  channel_id: '',
  rule_set_id: '',
  domain_endpoint_id: '',
  allowed_params: ['sub1', 'sub2']
})
async function load() {
  const all = (await api.get('/links')).data.data || []
  items.value = all.filter((x: any) => !x.offer_id)
  ;[channels.value, rules.value, domains.value] = await Promise.all(
    ['/channels', '/rule-sets', '/domain-endpoints'].map((x) => api.get(x).then((r) => r.data.data || []))
  )
}
async function save() {
  saving.value = true
  try {
    await api.post('/links', form)
    drawer.value = false
    ElMessage.success('智能链接已创建')
    await load()
  } finally {
    saving.value = false
  }
}
async function changeStatus(row: any) {
  const next = row.status === 'active' ? 'disabled' : 'active'
  await ElMessageBox.confirm(
    `确认${next === 'active' ? '启用' : '停用'}智能链接 ${row.short_code}？`,
    '智能链接状态',
    { type: 'warning' }
  )
  await api.post(`/links/${row.id}/status`, { status: next })
  await load()
}
async function copyLink(url: string) {
  await navigator.clipboard.writeText(url)
  ElMessage.success('已复制')
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="智能链接" description="通过统一入口按规则自动选择最优目标"
      ><el-button @click="load">刷新</el-button
      ><el-button type="primary" @click="drawer = true">创建智能链接</el-button></PageHeader
    ><el-card class="page-card"
      ><el-table :data="items"
        ><el-table-column prop="short_code" label="短码" width="150" /><el-table-column
          label="访问地址"
          min-width="300"
          ><template #default="s"><CopyText :text="s.row.url" /></template></el-table-column
        ><el-table-column prop="rule_set_name" label="分发规则" min-width="160" /><el-table-column
          prop="channel_name"
          label="渠道"
          min-width="150" /><el-table-column prop="config_version" label="版本" width="90" /><el-table-column
          label="状态"
          width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="操作" width="160" fixed="right"
          ><template #default="s"
            ><el-button link type="primary" @click="copyLink(s.row.url)">复制</el-button
            ><el-button
              link
              :type="s.row.status === 'active' ? 'warning' : 'primary'"
              @click="changeStatus(s.row)"
              >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无智能链接" /></template></el-table></el-card
    ><el-drawer v-model="drawer" title="创建智能链接" size="min(560px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="流量渠道" required
          ><el-select v-model="form.channel_id"
            ><el-option
              v-for="x in channels"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="已发布分发规则" required
          ><el-select v-model="form.rule_set_id"
            ><el-option
              v-for="x in rules.filter((r: any) => r.status === 'active')"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="域名端点" required
          ><el-select v-model="form.domain_endpoint_id"
            ><el-option
              v-for="x in domains"
              :key="x.id"
              :label="`${x.hostname}:${x.port}`"
              :value="x.id" /></el-select></el-form-item></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="saving"
          :disabled="!form.channel_id || !form.rule_set_id || !form.domain_endpoint_id"
          @click="save"
          >创建</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
