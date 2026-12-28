<script setup lang="ts">
import { nextTick, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { UserAccount } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import ListPagination from '../../components/ListPagination.vue'
import { formatTime } from '../../utils/format'
defineOptions({ name: 'UsersView' })

const items = ref<UserAccount[]>([])
const drawer = ref(false)
const loading = ref(false)
const saving = ref(false)
const total = ref(0)
const query = reactive({ keyword: '', status: '', role_code: '', page: 1, page_size: 20 })
const editingId = ref('')
const formRef = ref<FormInstance>()
const form = reactive({ username: '', display_name: '', password: '', role_code: 'operator' })
const roles: Record<string, string> = {
  admin: '系统管理员',
  operator: '运营人员',
  finance: '财务人员',
  channel: '渠道用户'
}
const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名' },
    { min: 3, max: 64, message: '用户名长度为 3～64 位' },
    { pattern: /^[a-zA-Z0-9]+$/, message: '用户名只能包含英文字母和数字' }
  ],
  display_name: [{ required: true, message: '请输入显示名称' }],
  password: [
    {
      validator: (_rule, value: string, callback) => {
        if (!editingId.value && !value) callback(new Error('请输入初始密码'))
        else if (value && value.length < 12) callback(new Error('密码至少 12 位'))
        else callback()
      }
    }
  ],
  role_code: [{ required: true, message: '请选择角色' }]
}

async function load() {
  loading.value = true
  try {
    const data = (await api.get('/users', { params: query })).data.data
    items.value = data?.items || []
    total.value = data?.total || 0
  } finally {
    loading.value = false
  }
}
function openCreate() {
  editingId.value = ''
  Object.assign(form, { username: '', display_name: '', password: '', role_code: 'operator' })
  drawer.value = true
  nextTick(() => formRef.value?.clearValidate())
}
function openEdit(item: UserAccount) {
  editingId.value = item.id
  Object.assign(form, {
    username: item.username,
    display_name: item.display_name,
    password: '',
    role_code: item.role_code
  })
  drawer.value = true
  nextTick(() => formRef.value?.clearValidate())
}
async function save() {
  if (!(await formRef.value?.validate().catch(() => false))) return
  saving.value = true
  try {
    if (editingId.value) {
      await api.patch(`/users/${editingId.value}`, form)
      ElMessage.success('账户信息已更新')
    } else {
      await api.post('/users', form)
      ElMessage.success('账户已创建')
    }
    drawer.value = false
    await load()
  } finally {
    saving.value = false
  }
}
async function toggle(item: UserAccount) {
  const action = item.status === 'enabled' ? '禁用' : '启用'
  await confirmAction(`确认${action}账户“${item.username}”吗？`, `${action}账户`, {
    type: 'warning'
  })
  await api.post(`/users/${item.id}/status`, {
    status: item.status === 'enabled' ? 'disabled' : 'enabled'
  })
  ElMessage.success(`账户已${action}`)
  await load()
}
async function remove(item: UserAccount) {
  await confirmAction(
    `确认永久删除账户“${item.username}”吗？已有业务记录关联的账户不能删除，建议优先禁用。`,
    '删除账户',
    { type: 'error', confirmButtonText: '确认删除', cancelButtonText: '取消' }
  )
  await api.delete(`/users/${item.id}`)
  ElMessage.success('账户已删除')
  await load()
}
onMounted(load)
watch(
  () => [query.keyword, query.status, query.role_code],
  () => {
    query.page = 1
    load()
  }
)
</script>

<template>
  <div>
    <PageHeader title="账户管理" description="管理后台登录账户、角色和使用状态">
      <el-button :loading="loading" @click="load">刷新</el-button>
      <el-button type="primary" @click="openCreate">新增账户</el-button>
    </PageHeader>
    <el-card class="page-card">
      <el-form inline>
        <el-form-item label="关键词">
          <el-input v-model="query.keyword" clearable placeholder="用户名、显示名称或角色" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部状态" style="width: 150px">
            <el-option label="启用" value="enabled" />
            <el-option label="禁用" value="disabled" />
            <el-option label="已锁定" value="locked" />
          </el-select>
        </el-form-item>
      </el-form>
      <el-table v-loading="loading" :data="items">
        <el-table-column prop="username" label="用户名" min-width="150" />
        <el-table-column prop="display_name" label="显示名称" min-width="150" />
        <el-table-column label="角色" width="130">
          <template #default="scope">
            <el-tag effect="plain">{{ roles[scope.row.role_code] || '未知角色' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="scope"><StatusTag :value="scope.row.status" /></template>
        </el-table-column>
        <el-table-column label="创建时间" width="180">
          <template #default="scope">{{ formatTime(scope.row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="scope">
            <el-button link type="primary" @click="openEdit(scope.row as UserAccount)">编辑</el-button>
            <el-button
              link
              :type="scope.row.status === 'enabled' ? 'warning' : 'success'"
              @click="toggle(scope.row as UserAccount)"
              >{{ scope.row.status === 'enabled' ? '禁用' : '启用' }}</el-button
            >
            <el-button link type="danger" @click="remove(scope.row as UserAccount)">删除</el-button>
          </template>
        </el-table-column>
        <template #empty><el-empty description="暂无账户" /></template>
      </el-table>
      <ListPagination
        v-model:page="query.page"
        v-model:page-size="query.page_size"
        :total="total"
        @change="load"
      />
    </el-card>
    <el-drawer
      v-model="drawer"
      :title="editingId ? '编辑账户' : '新增账户'"
      size="min(520px, 100%)"
      destroy-on-close
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
        <el-form-item label="用户名" prop="username">
          <el-input v-model="form.username" autocomplete="off" />
        </el-form-item>
        <el-form-item label="显示名称" prop="display_name">
          <el-input v-model="form.display_name" />
        </el-form-item>
        <el-form-item :label="editingId ? '重置密码' : '初始密码'" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            autocomplete="new-password"
            :placeholder="editingId ? '不修改密码请留空' : '请输入至少 12 位密码'"
          />
          <div class="muted">至少 12 位，建议包含大小写字母、数字和符号</div>
        </el-form-item>
        <el-form-item label="角色" prop="role_code">
          <el-select v-model="form.role_code">
            <el-option v-for="(label, value) in roles" :key="value" :value="value" :label="label" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="drawer = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-drawer>
  </div>
</template>
