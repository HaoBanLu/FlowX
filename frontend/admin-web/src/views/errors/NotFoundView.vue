<script setup lang="ts">
import { useRouter } from 'vue-router'
const router = useRouter()
</script>
<template>
  <div class="error-page">
    <div class="code">404</div>
    <h2>页面不存在</h2>
    <p>地址可能已变更，或页面已经被移除。</p>
    <el-button type="primary" @click="router.push('/dashboard')">返回工作台</el-button>
  </div>
</template>
<style scoped>
.error-page {
  text-align: center;
  padding: 12vh 20px;
}
.code {
  font-size: 100px;
  font-weight: 800;
  color: #6869ef;
  line-height: 1;
}
.error-page p {
  color: var(--flowx-muted);
  margin: 12px 0 28px;
}
</style>
