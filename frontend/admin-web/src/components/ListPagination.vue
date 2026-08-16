<script setup lang="ts">
defineProps<{ total: number; page: number; pageSize: number }>()
const emit = defineEmits<{
  'update:page': [value: number]
  'update:pageSize': [value: number]
  change: []
}>()
</script>

<template>
  <div class="list-pagination">
    <el-pagination
      :current-page="page"
      :page-size="pageSize"
      :total="total"
      :page-sizes="[20, 50, 100, 200]"
      layout="total, sizes, prev, pager, next, jumper"
      @update:current-page="emit('update:page', $event)"
      @update:page-size="emit('update:pageSize', $event)"
      @change="emit('change')"
    />
  </div>
</template>

<style scoped>
.list-pagination {
  display: flex;
  justify-content: flex-end;
  padding-top: 18px;
  overflow-x: auto;
}
@media (max-width: 767px) {
  .list-pagination {
    justify-content: flex-start;
  }
}
</style>
