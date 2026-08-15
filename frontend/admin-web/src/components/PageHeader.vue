<script setup lang="ts">
defineProps<{ title: string; description?: string }>()
</script>
<template>
  <div class="page-header">
    <div>
      <h2>{{ title }}</h2>
      <p v-if="description">{{ description }}</p>
    </div>
    <div class="actions"><slot /></div>
  </div>
</template>
<style scoped>
.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}
.page-header h2 {
  font-size: 20px;
  margin: 0;
  color: var(--flowx-text);
}
.page-header p {
  font-size: 13px;
  color: var(--flowx-muted);
  margin: 6px 0 0;
}
.actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
}
@media (max-width: 767px) {
  .page-header {
    align-items: flex-start;
  }
  .page-header h2 {
    font-size: 18px;
  }
  .page-header p {
    display: none;
  }
  .actions {
    justify-content: flex-end;
  }
}
</style>
