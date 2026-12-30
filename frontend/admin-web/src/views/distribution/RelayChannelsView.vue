<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { Channel, Customer, EntryDomain, PromoLink, UserAccount } from '../../api/types'
import { asList } from '../../utils/list'
import { useAuthStore } from '../../stores/auth'
import { loadPromoPrefs, savePromoPrefs } from '../../utils/promoPrefs'
import { copyText } from '../../utils/clipboard'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import ListPagination from '../../components/ListPagination.vue'
import { formatMoney, formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
defineOptions({ name: 'RelayChannelsView' })
const router = useRouter()
const auth = useAuthStore()
type ScriptItem = { name: string; markup: string; placement: string; obfuscate: boolean; sort_order: number }
type TelegramGroup = { id: string; chat_id: string; title: string; enabled: boolean }
const items = ref<Channel[]>([]),
  domains = ref<EntryDomain[]>([]),
  customers = ref<Customer[]>([]),
  channelUsers = ref<UserAccount[]>([]),
  loginUserId = ref(''),
  loading = ref(false),
  drawer = ref(false),
  saving = ref(false),
  editing = ref<string | null>(null),
  total = ref(0),
  query = reactive({ name: '', status: '', page: 1, page_size: 20 }),
  customerIds = ref<string[]>([]),
  scripts = ref<ScriptItem[]>([]),
  groups = ref<TelegramGroup[]>([]),
  groupForm = reactive({ chat_id: '', title: '' }),
  form = reactive({
    name: '',
    default_cost: '0.000000',
    open_mode: 'iframe',
    referrer_mode: 'pass',
    referrer_domain: '',
    page_obfuscate: false,
    stats_keep_plain: true,
    rotate_enabled: false,
    rotate_interval_hours: 24,
    rotate_count: 1,
    retain_enabled: true
  })
async function load() {
  loading.value = true
  try {
    const data = (await api.get('/channels', { params: query })).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
    customers.value = asList<Customer>((await api.get('/customers')).data.data)
    domains.value = asList<EntryDomain>((await api.get('/entry-domains')).data.data)
    if (auth.user?.role_code === 'admin') {
      channelUsers.value = asList<UserAccount>(
        (await api.get('/users', { params: { role_code: 'channel', page_size: 200 } })).data.data
      )
    }
  } finally {
    loading.value = false
  }
}
async function open(v?: Channel) {
  editing.value = v?.id || null
  Object.assign(form, {
    name: v?.name || '',
    default_cost: v?.default_cost || '0.000000',
    open_mode: v?.open_mode || 'iframe',
    referrer_mode: v?.referrer_mode || 'pass',
    referrer_domain: v?.referrer_domain || '',
    page_obfuscate: v?.page_obfuscate || false,
    stats_keep_plain: v?.stats_keep_plain ?? true,
    rotate_enabled: v?.rotate_enabled || false,
    rotate_interval_hours: v?.rotate_interval_hours || 24,
    rotate_count: v?.rotate_count || 1,
    retain_enabled: v?.retain_enabled ?? true
  })
  customerIds.value = []
  scripts.value = []
  groups.value = []
  loginUserId.value = v?.login_user_id || ''
  if (v) {
    customerIds.value = asList<string>((await api.get(`/channels/${v.id}/customers`)).data.data)
    scripts.value = asList<ScriptItem>((await api.get(`/channels/${v.id}/stats-scripts`)).data.data)
    groups.value = asList<TelegramGroup>((await api.get(`/channels/${v.id}/telegram-groups`)).data.data)
  }
  drawer.value = true
}
async function save() {
  saving.value = true
  try {
    let id = editing.value
    if (id) await api.patch(`/channels/${id}`, form)
    else id = (await api.post('/channels', form)).data.data.id
    await api.put(`/channels/${id}/customers`, { customer_ids: customerIds.value })
    await api.post(`/channels/${id}/stats-scripts`, { items: scripts.value })
    if (auth.user?.role_code === 'admin' && id && loginUserId.value) {
      await api.post(`/channels/${id}/login-user`, { user_id: loginUserId.value })
    }
    drawer.value = false
    ElMessage.success('渠道已保存')
    await load()
  } finally {
    saving.value = false
  }
}
async function toggle(v: Channel) {
  const impact = (await api.get(`/channels/${v.id}/impact`)).data.data
  await confirmAction(`确认切换渠道 ${v.name} 的状态？关联推广链接 ${impact.links} 条。`, '状态变更', {
    type: 'warning'
  })
  await api.post(`/channels/${v.id}/status`, { status: v.status === 'active' ? 'disabled' : 'active' })
  await load()
}
function addScript() {
  scripts.value.push({
    name: 'CNZZ',
    markup: '',
    placement: 'head',
    obfuscate: false,
    sort_order: (scripts.value.length + 1) * 10
  })
}
async function addGroup() {
  if (!editing.value || !groupForm.chat_id) return
  await api.post(`/channels/${editing.value}/telegram-groups`, groupForm)
  groups.value = (await api.get(`/channels/${editing.value}/telegram-groups`)).data.data || []
  groupForm.chat_id = ''
  groupForm.title = ''
}
async function toggleGroup(g: TelegramGroup) {
  await api.post(`/telegram-groups/${g.id}/status`, { enabled: !g.enabled })
  if (editing.value)
    groups.value = (await api.get(`/channels/${editing.value}/telegram-groups`)).data.data || []
}
async function rotate(v: Channel) {
  await confirmAction(`确认立即为渠道 ${v.name} 换链？旧投放链接将转为留存。`, '立即换链', {
    type: 'warning'
  })
  const data = (await api.post(`/channels/${v.id}/rotate`)).data.data
  ElMessage.success(`已生成 ${data.created} 条新入口`)
}
function viewPromoLinks(v: Channel) {
  router.push({ path: '/distribution/links', query: { channel_id: v.id } })
}
async function quickLinks(v: Channel) {
  const prefs = loadPromoPrefs()
  const domain_id = prefs.domain_id || domains.value.find((d) => d.status === 'active')?.id || domains.value[0]?.id
  if (!domain_id) {
    ElMessage.warning('请先在入口域名页添加可用域名')
    return
  }
  const port = prefs.port || 8088
  loading.value = true
  try {
    const data = (
      await api.post('/promo-links/quick-batch', {
        channel_id: v.id,
        domain_id,
        port,
        path_mode: 'prefix',
        count: 5
      })
    ).data.data
    savePromoPrefs({ channel_id: v.id, domain_id, port, path_mode: 'prefix' })
    const urls = (data?.items || []).map((x: PromoLink) => x.url).filter(Boolean)
    if (urls.length) await copyText(urls.join('\n'), `渠道 ${v.name} 已生成 5 条并复制地址`)
    else ElMessage.success(`渠道 ${v.name} 已生成 5 条推广链接`)
  } finally {
    loading.value = false
  }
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
    <PageHeader title="渠道" description="配置打开方式、来路、统计脚本、换链和客户允许名单"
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
      ><el-table v-loading="loading" :data="items"
        ><el-table-column prop="name" label="名称" min-width="150" /><el-table-column
          label="打开方式"
          width="140"
          ><template #default="s">{{ displayLabel(s.row.open_mode) }}</template></el-table-column
        ><el-table-column label="默认成本" width="120"
          ><template #default="s">{{ formatMoney(s.row.default_cost) }}</template></el-table-column
        ><el-table-column label="自动换链" width="100"
          ><template #default="s">{{ s.row.rotate_enabled ? '开启' : '关闭' }}</template></el-table-column
        ><el-table-column label="状态" width="100"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="创建时间" width="180"
          ><template #default="s">{{ formatTime(s.row.created_at) }}</template></el-table-column
        ><el-table-column label="操作" width="340" fixed="right"
          ><template #default="s"
            ><el-button link @click="open(s.row as Channel)">编辑</el-button
            ><el-button link @click="viewPromoLinks(s.row as Channel)">推广链接</el-button
            ><el-button link @click="quickLinks(s.row as Channel)">出链5条</el-button
            ><el-button link @click="rotate(s.row as Channel)">换链</el-button
            ><el-button
              link
              :type="s.row.status === 'active' ? 'danger' : 'primary'"
              @click="toggle(s.row as Channel)"
              >{{ s.row.status === 'active' ? '停用' : '启用' }}</el-button
            ></template
          ></el-table-column
        ><template #empty><el-empty description="暂无渠道" /></template></el-table
      ><ListPagination
        v-model:page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        @change="load"
    /></el-card>
    <el-drawer v-model="drawer" :title="editing ? '编辑渠道' : '新增渠道'" size="min(640px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="默认成本"><el-input v-model="form.default_cost" /></el-form-item
        ><el-form-item label="打开方式"
          ><el-select v-model="form.open_mode"
            ><el-option label="全屏嵌入" value="iframe" /><el-option
              label="直接跳转"
              value="redirect" /><el-option
              label="先统计再跳转"
              value="stats_then_redirect" /></el-select></el-form-item
        ><el-form-item label="来路策略"
          ><el-select v-model="form.referrer_mode"
            ><el-option label="传递真实来路" value="pass" /><el-option
              label="指定来路"
              value="fixed" /><el-option label="不传递" value="hide" /></el-select></el-form-item
        ><el-form-item v-if="form.referrer_mode === 'fixed'" label="指定来路域名"
          ><el-input v-model="form.referrer_domain" /></el-form-item
        ><el-form-item label="页面混淆"><el-switch v-model="form.page_obfuscate" /></el-form-item
        ><el-form-item label="统计脚本保持原文"><el-switch v-model="form.stats_keep_plain" /></el-form-item
        ><el-form-item label="自动换链"><el-switch v-model="form.rotate_enabled" /></el-form-item
        ><el-form-item label="换链间隔（小时）"
          ><el-input-number v-model="form.rotate_interval_hours" :min="1" :max="72" /></el-form-item
        ><el-form-item label="每次出链条数"
          ><el-input-number v-model="form.rotate_count" :min="1" :max="10" /></el-form-item
        ><el-form-item label="参与留存"><el-switch v-model="form.retain_enabled" /></el-form-item
        ><el-form-item v-if="auth.user?.role_code === 'admin'" label="渠道登录账户"
          ><el-select v-model="loginUserId" clearable filterable
            ><el-option
              v-for="x in channelUsers"
              :key="x.id"
              :label="x.display_name + ' / ' + x.username"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="客户允许名单（空表示全部启用客户）"
          ><el-select v-model="customerIds" multiple filterable
            ><el-option
              v-for="x in customers"
              :key="x.id"
              :label="x.name"
              :value="x.id" /></el-select></el-form-item
        ><el-form-item label="统计脚本"
          ><el-button size="small" @click="addScript">添加脚本</el-button>
          <div v-for="(item, idx) in scripts" :key="idx" style="margin-top: 10px">
            <el-input v-model="item.name" placeholder="名称" style="margin-bottom: 6px" />
            <el-input v-model="item.markup" type="textarea" :rows="3" placeholder="脚本代码，例如 CNZZ" />
            <div style="margin-top: 6px; display: flex; gap: 8px">
              <el-select v-model="item.placement" style="width: 140px"
                ><el-option label="头部" value="head" /><el-option
                  label="正文末"
                  value="body_end" /></el-select
              ><el-switch v-model="item.obfuscate" active-text="混淆" /><el-button
                link
                type="danger"
                @click="scripts.splice(idx, 1)"
                >删除</el-button
              >
            </div>
          </div></el-form-item
        ><el-form-item v-if="editing" label="Telegram 群"
          ><el-table :data="groups" size="small"
            ><el-table-column prop="title" label="名称" /><el-table-column
              prop="chat_id"
              label="Chat ID"
            /><el-table-column label="状态" width="80"
              ><template #default="s">{{ s.row.enabled ? '启用' : '停用' }}</template></el-table-column
            ><el-table-column width="80"
              ><template #default="s"
                ><el-button link @click="toggleGroup(s.row as TelegramGroup)">{{
                  s.row.enabled ? '停用' : '启用'
                }}</el-button></template
              ></el-table-column
            ></el-table
          >
          <div style="display: flex; gap: 8px; margin-top: 8px">
            <el-input v-model="groupForm.title" placeholder="群名称" /><el-input
              v-model="groupForm.chat_id"
              placeholder="Chat ID"
            /><el-button @click="addGroup">添加</el-button>
          </div></el-form-item
        ></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.name" @click="save"
          >保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
