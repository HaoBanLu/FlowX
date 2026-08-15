<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api/client'
import PageHeader from '../../components/PageHeader.vue'
import StatusTag from '../../components/StatusTag.vue'
import CopyText from '../../components/CopyText.vue'
import { formatMoney, formatTime } from '../../utils/format'
import { displayLabel } from '../../utils/display'
const items = ref<any[]>([]),
  loading = ref(false),
  filter = reactive({ keyword: '', status: '' })
const visible = computed(() =>
  items.value.filter(
    (x) =>
      (!filter.keyword || JSON.stringify(x).toLowerCase().includes(filter.keyword.toLowerCase())) &&
      (!filter.status || x.status === filter.status)
  )
)
async function load() {
  loading.value = true
  try {
    items.value = (await api.get('/conversions')).data.data || []
  } finally {
    loading.value = false
  }
}
async function changeStatus(row: any, value: string) {
  await ElMessageBox.confirm(
    `确认将订单 ${row.order_id || row.id} ${value === 'approved' ? '批准' : '拒绝'}？`,
    '处理转化',
    { type: value === 'rejected' ? 'warning' : 'info' }
  )
  await api.post(`/conversions/${row.id}/status`, { status: value, reason: '后台人工处理' })
  ElMessage.success('转化状态已更新')
  await load()
}
onMounted(load)
</script>
<template>
  <div>
    <PageHeader title="转化明细" description="审核广告主回传并追踪订单计费状态"
      ><el-button :loading="loading" @click="load">刷新</el-button></PageHeader
    ><el-card class="page-card"
      ><el-form inline
        ><el-form-item label="订单/事件"
          ><el-input v-model="filter.keyword" clearable placeholder="订单号、点击编号或事件" /></el-form-item
        ><el-form-item label="状态"
          ><el-select v-model="filter.status" clearable
            ><el-option label="待处理" value="pending" /><el-option
              label="已批准"
              value="approved" /><el-option label="已拒绝" value="rejected" /><el-option
              label="已退款"
              value="refunded" /></el-select></el-form-item></el-form
      ><el-table v-loading="loading" :data="visible"
        ><el-table-column label="接收时间" width="180"
          ><template #default="s">{{ formatTime(s.row.received_at) }}</template></el-table-column
        ><el-table-column label="订单号" min-width="170"
          ><template #default="s"><CopyText :text="s.row.order_id || '--'" /></template></el-table-column
        ><el-table-column label="事件" width="120"
          ><template #default="s">{{ displayLabel(s.row.event_type) }}</template></el-table-column
        ><el-table-column label="金额" width="120"
          ><template #default="s">{{ formatMoney(s.row.amount) }}</template></el-table-column
        ><el-table-column label="渠道成本" width="120"
          ><template #default="s">{{ formatMoney(s.row.payout) }}</template></el-table-column
        ><el-table-column label="状态" width="110"
          ><template #default="s"><StatusTag :value="s.row.status" /></template></el-table-column
        ><el-table-column label="操作" width="140" fixed="right"
          ><template #default="s"
            ><template v-if="!['approved', 'rejected', 'refunded'].includes(s.row.status)"
              ><el-button link type="primary" @click="changeStatus(s.row, 'approved')">批准</el-button
              ><el-button link type="danger" @click="changeStatus(s.row, 'rejected')"
                >拒绝</el-button
              ></template
            ><span v-else class="muted">已终态</span></template
          ></el-table-column
        ><template #empty><el-empty description="暂无转化记录" /></template></el-table
    ></el-card>
  </div>
</template>
