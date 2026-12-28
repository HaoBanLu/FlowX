<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../../api/client'
import { confirmAction } from '../../utils/confirm'
import type { RiskEvent } from '../../api/types'
import PageHeader from '../../components/PageHeader.vue'
import CopyText from '../../components/CopyText.vue'
import { formatTime } from '../../utils/format'
defineOptions({ name: 'EventsView' })

const items = ref<RiskEvent[]>([])
const loading = ref(false)
const total = ref(0)
const detail = ref<RiskEvent>()
const drawer = ref(false)
const saving = ref(false)
const filter = reactive({ page: 1, page_size: 20, min_risk: 70, channel_id: '', offer_id: '', reason: '' })
const review = reactive({ disposition: 'observe', note: '' })

const reasonLabels: Record<string, string> = {
  missing_ua: '缺少浏览器标识',
  automation: '自动化工具信号',
  missing_referer: '缺少来源页',
  subject_frequency: '匿名用户访问过频',
  ip_frequency: 'IP 访问过频',
  blacklisted: '命中黑名单'
}
const dispositionLabels: Record<string, string> = { observe: '观察', allow: '放行', block: '拦截' }

async function load() {
  loading.value = true
  try {
    const response = await api.get('/risk/events', { params: filter })
    items.value = response.data.data?.items || []
    total.value = response.data.data?.total || 0
  } finally {
    loading.value = false
  }
}
async function open(row: RiskEvent) {
  detail.value = row
  review.disposition = row.review?.disposition || 'observe'
  review.note = row.review?.note || ''
  drawer.value = true
}
async function saveReview() {
  saving.value = true
  try {
    await api.post(`/risk/events/${detail.value!.click_id}/review`, review)
    ElMessage.success('风险处置已保存')
    drawer.value = false
    await load()
  } finally {
    saving.value = false
  }
}
async function addBlacklist() {
  await confirmAction('该匿名用户后续访问将命中黑名单，确认继续？', '加入黑名单', { type: 'warning' })
  await api.post('/risk-lists', {
    list_type: 'black',
    subject_type: 'subject',
    value: detail.value!.subject_id,
    scope_type: 'global',
    reason: `风险事件 ${detail.value!.click_id}`
  })
  review.disposition = 'block'
  review.note = review.note || '已加入匿名用户黑名单'
  await saveReview()
}
function search() {
  filter.page = 1
  load()
}
onMounted(load)
</script>

<template>
  <div>
    <PageHeader title="风险事件" description="复核高风险点击证据并记录人工处置">
      <el-button @click="load">刷新</el-button>
    </PageHeader>
    <el-card class="page-card">
      <el-form inline class="search-form">
        <el-form-item label="最低风险分">
          <el-input-number v-model="filter.min_risk" :min="0" :max="100" />
        </el-form-item>
        <el-form-item label="渠道编号"><el-input v-model="filter.channel_id" clearable /></el-form-item>
        <el-form-item label="推广活动编号"><el-input v-model="filter.offer_id" clearable /></el-form-item>
        <el-form-item label="风险原因">
          <el-select v-model="filter.reason" clearable style="width: 180px">
            <el-option v-for="(label, value) in reasonLabels" :key="value" :label="label" :value="value" />
          </el-select>
        </el-form-item>
        <el-form-item><el-button type="primary" @click="search">查询</el-button></el-form-item>
      </el-form>
      <el-table v-loading="loading" :data="items" @row-click="open">
        <el-table-column prop="occurred_at" label="时间" width="180">
          <template #default="s">{{ formatTime(s.row.occurred_at) }}</template>
        </el-table-column>
        <el-table-column label="点击编号" min-width="210"
          ><template #default="s"><CopyText :text="s.row.click_id" /></template
        ></el-table-column>
        <el-table-column prop="risk_score" label="风险分" width="90">
          <template #default="s"
            ><el-tag type="danger">{{ s.row.risk_score }}</el-tag></template
          >
        </el-table-column>
        <el-table-column label="命中原因" min-width="240">
          <template #default="s"
            ><el-tag
              v-for="reason in s.row.risk_reasons"
              :key="reason"
              size="small"
              style="margin-right: 5px"
              >{{ reasonLabels[reason] || reason }}</el-tag
            ></template
          >
        </el-table-column>
        <el-table-column prop="device" label="设备" width="110" />
        <el-table-column prop="browser" label="浏览器" width="130" />
        <el-table-column label="处置" width="100"
          ><template #default="s">{{
            dispositionLabels[s.row.review?.disposition] || '待复核'
          }}</template></el-table-column
        >
        <el-table-column label="操作" width="90" fixed="right"
          ><template #default="s"
            ><el-button link type="primary" @click.stop="open(s.row as RiskEvent)">复核</el-button></template
          ></el-table-column
        >
        <template #empty><el-empty description="当前条件下没有风险事件" /></template>
      </el-table>
      <div class="pagination-row">
        <el-pagination
          v-model:current-page="filter.page"
          v-model:page-size="filter.page_size"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @change="load"
        />
      </div>
    </el-card>
    <el-drawer v-model="drawer" title="风险事件复核" size="min(620px,100%)">
      <el-descriptions v-if="detail" :column="1" border>
        <el-descriptions-item label="点击编号"><CopyText :text="detail.click_id" /></el-descriptions-item>
        <el-descriptions-item label="匿名用户"><CopyText :text="detail.subject_id" /></el-descriptions-item>
        <el-descriptions-item label="渠道"><CopyText :text="detail.channel_id" /></el-descriptions-item>
        <el-descriptions-item label="推广活动"><CopyText :text="detail.offer_id" /></el-descriptions-item>
        <el-descriptions-item label="风险原因">{{
          detail.risk_reasons?.map((x: string) => reasonLabels[x] || x).join('、')
        }}</el-descriptions-item>
      </el-descriptions>
      <el-form label-position="top" style="margin-top: 20px">
        <el-form-item label="处置结论"
          ><el-radio-group v-model="review.disposition"
            ><el-radio value="observe">继续观察</el-radio><el-radio value="allow">确认放行</el-radio
            ><el-radio value="block">确认拦截</el-radio></el-radio-group
          ></el-form-item
        >
        <el-form-item label="复核说明"
          ><el-input v-model="review.note" type="textarea" :rows="4" maxlength="1000" show-word-limit
        /></el-form-item>
      </el-form>
      <template #footer
        ><el-button type="danger" plain @click="addBlacklist">加入黑名单</el-button
        ><el-button @click="drawer = false">取消</el-button
        ><el-button type="primary" :loading="saving" @click="saveReview">保存处置</el-button></template
      >
    </el-drawer>
  </div>
</template>

<style scoped>
.pagination-row {
  display: flex;
  justify-content: flex-end;
  margin-top: 18px;
}
</style>
