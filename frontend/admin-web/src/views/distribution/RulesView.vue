<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
type Condition = { field: string; operator: string; values: string[] }
type Target = {
  id: string
  url: string
  weight: number
  priority: number
  enabled: boolean
  healthy: boolean
}
const items = ref<any[]>([]),
  loading = ref(false),
  saving = ref(false),
  drawer = ref(false),
  advanced = ref(false)
const form = reactive({
  name: '',
  streamName: '默认流',
  selector: 'weighted',
  fallback_url: '',
  conditions: [] as Condition[],
  destinations: [] as Target[],
  raw: ''
})
function reset() {
  Object.assign(form, {
    name: '',
    streamName: '默认流',
    selector: 'weighted',
    fallback_url: '',
    conditions: [],
    destinations: [],
    raw: ''
  })
  advanced.value = false
  drawer.value = true
}
function addCondition() {
  form.conditions.push({ field: 'country', operator: 'eq', values: [] })
}
function addTarget() {
  form.destinations.push({
    id: crypto.randomUUID(),
    url: 'https://',
    weight: 100,
    priority: 0,
    enabled: true,
    healthy: true
  })
}
function config() {
  return {
    streams: [
      {
        name: form.streamName,
        selector: form.selector,
        conditions: form.conditions,
        destinations: form.destinations
      }
    ],
    fallback_url: form.fallback_url
  }
}
function toggleAdvanced(value: string | number | boolean) {
  if (value) form.raw = JSON.stringify(config(), null, 2)
}
async function load() {
  loading.value = true
  try {
    items.value = (await api.get('/rule-sets')).data.data || []
  } finally {
    loading.value = false
  }
}
async function save() {
  saving.value = true
  try {
    const rule = advanced.value ? JSON.parse(form.raw) : config()
    await api.post('/rule-sets', { name: form.name, config: rule })
    ElMessage.success('规则已保存')
    drawer.value = false
    await load()
  } finally {
    saving.value = false
  }
}
async function publish(item: any) {
  await ElMessageBox.confirm(
    `将发布 ${item.name} v${item.latest_version}，关联链接将在配置同步后生效。`,
    '发布规则',
    { type: 'warning', confirmButtonText: '确认发布' }
  )
  await api.post(`/rule-sets/${item.id}/publish`, { version: item.latest_version })
  ElMessage.success('发布成功')
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="分发规则" description="以可视化条件和目标配置流量分配规则"
      ><el-button @click="load">刷新</el-button
      ><el-button type="primary" @click="reset">新建规则</el-button></PageHeader
    ><el-card class="page-card"
      ><el-table v-loading="loading" :data="items" table-layout="auto"
        ><el-table-column prop="name" label="名称" min-width="180" /><el-table-column label="状态" width="110"
          ><template #default="scope"><StatusTag :value="scope.row.status" /></template></el-table-column
        ><el-table-column prop="latest_version" label="最新版本" width="110" /><el-table-column
          prop="published_version"
          label="发布版本"
          width="110" /><el-table-column label="操作" width="150" fixed="right"
          ><template #default="scope"
            ><el-button link type="primary" @click="publish(scope.row)">发布最新版本</el-button></template
          ></el-table-column
        ><template #empty><el-empty description="暂无规则集" /></template></el-table></el-card
    ><el-drawer v-model="drawer" title="新建规则" size="min(760px, 100%)" destroy-on-close
      ><el-form label-position="top"
        ><el-form-item label="规则名称" required
          ><el-input v-model="form.name" maxlength="160" /></el-form-item
        ><template v-if="!advanced"
          ><el-divider content-position="left">流量流</el-divider
          ><el-row :gutter="12"
            ><el-col :sm="14"
              ><el-form-item label="流名称"><el-input v-model="form.streamName" /></el-form-item></el-col
            ><el-col :sm="10"
              ><el-form-item label="选择方式"
                ><el-select v-model="form.selector"
                  ><el-option label="按权重" value="weighted" /><el-option
                    label="轮询"
                    value="round_robin" /><el-option
                    label="优先级瀑布"
                    value="waterfall" /></el-select></el-form-item></el-col
          ></el-row>
          <div class="section-title">
            <strong>匹配条件</strong><el-button link type="primary" @click="addCondition">添加条件</el-button>
          </div>
          <div v-for="(condition, index) in form.conditions" :key="index" class="editor-row">
            <el-select v-model="condition.field"
              ><el-option label="国家/地区" value="country" /><el-option
                label="设备"
                value="device" /><el-option label="系统" value="os" /><el-option
                label="浏览器"
                value="browser" /><el-option label="来源" value="referer" /><el-option
                label="网络"
                value="network" /></el-select
            ><el-select v-model="condition.operator"
              ><el-option label="等于" value="eq" /><el-option label="不等于" value="neq" /><el-option
                label="包含"
                value="in" /><el-option label="不包含" value="not_in" /></el-select
            ><el-select
              v-model="condition.values"
              multiple
              allow-create
              filterable
              placeholder="输入值后回车"
            /><el-button text type="danger" @click="form.conditions.splice(index, 1)">删除</el-button>
          </div>
          <div class="section-title">
            <strong>候选目标</strong><el-button link type="primary" @click="addTarget">添加目标</el-button>
          </div>
          <div v-for="(target, index) in form.destinations" :key="target.id" class="target-card">
            <el-input v-model="target.url" placeholder="https://..." /><el-input-number
              v-model="target.weight"
              :min="0"
              :max="100000"
            /><el-input-number v-model="target.priority" :min="0" :max="100000" /><el-switch
              v-model="target.enabled"
              active-text="启用"
            /><el-button text type="danger" @click="form.destinations.splice(index, 1)">删除</el-button>
          </div>
          <el-form-item label="兜底安全地址"
            ><el-input v-model="form.fallback_url" placeholder="https://..." /></el-form-item></template
        ><el-form-item v-else label="高级配置源码"
          ><el-input v-model="form.raw" type="textarea" :rows="22" class="mono" /></el-form-item
        ><el-switch v-model="advanced" active-text="高级源码模式" @change="toggleAdvanced" /></el-form
      ><template #footer
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" :disabled="!form.name" @click="save"
          >校验并保存</el-button
        ></template
      ></el-drawer
    >
  </div>
</template>
<style scoped>
.section-title {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: 8px 0 12px;
}
.editor-row {
  display: grid;
  grid-template-columns: 130px 130px 1fr auto;
  gap: 8px;
  margin-bottom: 10px;
}
.target-card {
  display: grid;
  grid-template-columns: 1fr 130px 130px auto auto;
  gap: 8px;
  padding: 12px;
  margin-bottom: 10px;
  border: 1px solid var(--flowx-border);
  border-radius: 9px;
}
@media (max-width: 767px) {
  .editor-row,
  .target-card {
    grid-template-columns: 1fr;
  }
  .target-card {
    padding: 10px;
  }
}
</style>
