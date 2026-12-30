<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import { formatTime } from '../../utils/format'
defineOptions({ name: 'TelegramView' })
const form = reactive({ telegram_bot_token: '', telegram_proxy_url: '', telegram_configured: false })
const items = ref<
  { id: string; chat_id: string; body: string; status: string; error_text: string; created_at: string }[]
>([])
const failedOnly = ref(false)
const visibleOutbox = computed(() =>
  failedOnly.value ? items.value.filter((x) => x.status === 'failed') : items.value
)
const failedCount = computed(() => items.value.filter((x) => x.status === 'failed').length)
async function load() {
  Object.assign(form, (await api.get('/relay-settings')).data.data || {}, { telegram_bot_token: '' })
  items.value = (await api.get('/telegram-outbox')).data.data || []
}
async function save() {
  const current = (await api.get('/relay-settings')).data.data || {}
  await api.patch('/relay-settings', {
    ...current,
    telegram_bot_token: form.telegram_bot_token,
    telegram_proxy_url: form.telegram_proxy_url
  })
  ElMessage.success('Telegram 设置已保存')
  await load()
}
async function retry(id: string) {
  await api.post(`/telegram-outbox/${id}/retry`)
  ElMessage.success('已重新排队')
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader
      title="Telegram 设置"
      description="配置机器人令牌、出站代理，并查看发送失败原因"
      ><el-button
        :type="failedOnly ? 'danger' : 'default'"
        :disabled="!failedCount"
        @click="failedOnly = !failedOnly"
        >仅失败{{ failedCount ? ` (${failedCount})` : '' }}</el-button
      ><el-button @click="load">刷新</el-button
      ><el-button type="primary" @click="save">保存</el-button></PageHeader
    >
    <el-card class="page-card"
      ><el-form label-position="top" style="max-width: 560px"
        ><el-form-item :label="form.telegram_configured ? '机器人令牌（已配置，留空表示不改）' : '机器人令牌'"
          ><el-input v-model="form.telegram_bot_token" type="password" show-password /></el-form-item
        ><el-form-item label="出站代理"
          ><el-input
            v-model="form.telegram_proxy_url"
            placeholder="http://127.0.0.1:7890" /></el-form-item></el-form
    ></el-card>
    <el-card class="page-card" style="margin-top: 16px"
      ><template #header>最近发送记录</template>
      <el-table :data="visibleOutbox"
        ><el-table-column prop="chat_id" label="Chat ID" width="140" /><el-table-column
          prop="body"
          label="内容"
          min-width="220"
          show-overflow-tooltip
        /><el-table-column label="状态" width="100"
          ><template #default="s"
            ><StatusTag
              :value="s.row.status === 'sent' ? 'succeeded' : s.row.status" /></template></el-table-column
        ><el-table-column prop="error_text" label="失败原因" min-width="160" /><el-table-column
          label="时间"
          width="180"
          ><template #default="s">{{ formatTime(s.row.created_at) }}</template></el-table-column
        ><el-table-column label="操作" width="90"
          ><template #default="s"
            ><el-button v-if="s.row.status === 'failed'" link @click="retry(s.row.id)"
              >补发</el-button
            ></template
          ></el-table-column
        ></el-table
      ></el-card
    >
  </div>
</template>
