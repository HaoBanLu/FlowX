<script setup lang="ts">
import { onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import type { Destination, Offer } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
defineOptions({ name: 'DestinationsView' })
const offers = ref<Offer[]>([]),
  items = ref<Destination[]>([]),
  offerId = ref(''),
  drawer = ref(false),
  editingId = ref(''),
  saving = ref(false),
  form = reactive({
    name: '',
    target_url: 'https://',
    priority: 100,
    weight: 100,
    geo_rules: {},
    device_rules: {}
  })
async function init() {
  offers.value = (await api.get('/offers')).data.data || []
  if (offers.value[0]) offerId.value = offers.value[0].id
}
async function load() {
  if (offerId.value) items.value = (await api.get(`/offers/${offerId.value}/destinations`)).data.data || []
}
async function save() {
  saving.value = true
  try {
    if (editingId.value) await api.patch(`/destinations/${editingId.value}`, form)
    else await api.post(`/offers/${offerId.value}/destinations`, form)
    drawer.value = false
    ElMessage.success('推广地址已保存')
    await load()
  } finally {
    saving.value = false
  }
}
function open(row?: Destination) {
  editingId.value = row?.id || ''
  Object.assign(
    form,
    row || { name: '', target_url: 'https://', priority: 100, weight: 100, geo_rules: {}, device_rules: {} }
  )
  drawer.value = true
}
async function health(id: string) {
  await api.post(`/destinations/${id}/health-check`)
  ElMessage.success('健康检查已完成')
  await load()
}
watch(offerId, load)
onMounted(init)
</script>
<template>
  <div>
    <PageHeader title="推广地址" description="管理推广活动落地页、优先级、权重和健康状态"
      ><el-select v-model="offerId" placeholder="选择推广活动" style="width: 240px"
        ><el-option v-for="o in offers" :key="o.id" :label="o.name" :value="o.id" /></el-select
      ><el-button type="primary" :disabled="!offerId" @click="open()">新增地址</el-button></PageHeader
    ><el-card class="page-card"
      ><el-table :data="items"
        ><el-table-column prop="name" label="名称" min-width="160" /><el-table-column
          label="目标地址"
          min-width="300"
          ><template #default="s"><CopyText :text="s.row.target_url" /></template></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column prop="priority" label="优先级" width="100" /><el-table-column
          prop="weight"
          label="权重"
          width="90" /><el-table-column prop="last_checked_at" label="最后检测" width="180" /><el-table-column
          label="操作"
          width="170"
          fixed="right"
          ><template #default="s"
            ><el-button link type="primary" @click="open(s.row as Destination)">编辑</el-button
            ><el-button link type="primary" @click="health(s.row.id)">健康检查</el-button></template
          ></el-table-column
        ><template #empty><el-empty description="当前推广活动暂无推广地址" /></template></el-table></el-card
    ><el-drawer v-model="drawer" :title="editingId ? '编辑推广地址' : '新增推广地址'" size="min(560px,100%)"
      ><el-form label-position="top"
        ><el-form-item label="名称" required><el-input v-model="form.name" /></el-form-item
        ><el-form-item label="安全访问地址" required><el-input v-model="form.target_url" /></el-form-item
        ><el-row :gutter="14"
          ><el-col :span="12"
            ><el-form-item label="优先级"
              ><el-input-number v-model="form.priority" :min="0" /></el-form-item></el-col
          ><el-col :span="12"
            ><el-form-item label="权重"
              ><el-input-number v-model="form.weight" :min="1" /></el-form-item></el-col></el-row></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button
          type="primary"
          :loading="saving"
          :disabled="!form.name || !form.target_url.startsWith('https://')"
          @click="save"
          >保存并检测</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
