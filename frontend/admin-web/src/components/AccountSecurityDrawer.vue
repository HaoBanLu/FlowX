<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api/client'
import type { AuthSession } from '../api/types'
import { useAuthStore } from '../stores/auth'
import { formatTime } from '../utils/format'
const open = defineModel<boolean>({ required: true })
const auth = useAuthStore()
const saving = ref(false)
const form = reactive({ display_name: '', current_password: '', new_password: '' })
const sessions = ref<AuthSession[]>([])
watch(open, async (visible) => {
  if (!visible) return
  Object.assign(form, { display_name: auth.user?.name || '', current_password: '', new_password: '' })
  sessions.value = (await api.get('/auth/sessions')).data.data || []
})
async function save() {
  saving.value = true
  try {
    await api.patch('/auth/profile', form)
    if (auth.user) auth.user.name = form.display_name
    open.value = false
    ElMessage.success('账户信息已更新')
  } finally {
    saving.value = false
  }
}
async function revokeOthers() {
  await api.delete('/auth/sessions/others')
  sessions.value = sessions.value.filter((item) => item.current)
  ElMessage.success('其他登录会话已退出')
}
</script>
<template>
  <el-drawer v-model="open" title="账户安全" size="min(480px, 100%)">
    <el-form label-position="top">
      <el-form-item label="显示名称" required><el-input v-model="form.display_name" /></el-form-item>
      <el-divider content-position="left">修改密码（可选）</el-divider>
      <el-form-item label="当前密码"
        ><el-input
          v-model="form.current_password"
          type="password"
          show-password
          autocomplete="current-password"
      /></el-form-item>
      <el-form-item label="新密码"
        ><el-input
          v-model="form.new_password"
          type="password"
          show-password
          autocomplete="new-password"
          placeholder="至少 12 位"
      /></el-form-item>
    </el-form>
    <el-divider content-position="left">登录会话</el-divider>
    <div v-for="item in sessions" :key="item.id" class="session-row">
      <div>
        <strong>{{ item.current ? '当前会话' : '其他会话' }}</strong>
        <div class="muted">{{ item.user_agent || '未知浏览器' }}</div>
        <div class="muted">登录于 {{ formatTime(item.created_at) }}</div>
      </div>
      <el-tag :type="item.current ? 'success' : 'info'">{{ item.current ? '当前' : '有效' }}</el-tag>
    </div>
    <el-button v-if="sessions.some((item) => !item.current)" type="danger" plain @click="revokeOthers"
      >退出其他会话</el-button
    >
    <template #footer
      ><el-button @click="open = false">取消</el-button
      ><el-button
        type="primary"
        :loading="saving"
        :disabled="!form.display_name || (!!form.new_password && !form.current_password)"
        @click="save"
        >保存</el-button
      ></template
    >
  </el-drawer>
</template>
<style scoped>
.session-row {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 0;
  border-bottom: 1px solid var(--flowx-border);
}
</style>
