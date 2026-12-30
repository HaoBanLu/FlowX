<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ value?: string | boolean }>()
const label: Record<string, string> = {
  active: '启用',
  enabled: '启用',
  disabled: '停用',
  paused: '暂停',
  draft: '草稿',
  approved: '已批准',
  rejected: '已拒绝',
  refunded: '已退款',
  queued: '排队中',
  running: '执行中',
  succeeded: '成功',
  completed: '完成',
  failed: '失败',
  healthy: '正常',
  unhealthy: '异常',
  retained: '留存',
  sent: '已发送',
  pending_approval: '待审批',
  ready_to_switch: '验证完成'
}
const type = computed(() =>
  ['active', 'enabled', 'approved', 'succeeded', 'completed', 'healthy', 'ready_to_switch', 'true'].includes(
    String(props.value)
  )
    ? 'success'
    : ['failed', 'rejected', 'unhealthy', 'false'].includes(String(props.value))
      ? 'danger'
      : ['paused', 'queued', 'running', 'pending_approval'].includes(String(props.value))
        ? 'warning'
        : 'info'
)
</script>
<template>
  <el-tag :type="type" effect="light" round>{{ label[String(value)] ?? String(value ?? '--') }}</el-tag>
</template>
