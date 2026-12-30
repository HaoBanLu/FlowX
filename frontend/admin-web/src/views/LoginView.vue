<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Icon } from '@iconify/vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore(),
  router = useRouter(),
  route = useRoute()
const formRef = ref<FormInstance>(),
  loading = ref(false),
  form = reactive({ username: '', password: '', remember: true })
const rememberedUsernameKey = 'flowx_remembered_username'
function readRememberedUsername() {
  const prefix = `${rememberedUsernameKey}=`
  const cookie = document.cookie.split('; ').find((item) => item.startsWith(prefix))
  return (
    localStorage.getItem(rememberedUsernameKey) ||
    (cookie ? decodeURIComponent(cookie.slice(prefix.length)) : '')
  )
}
function saveRememberedUsername(username: string) {
  localStorage.setItem(rememberedUsernameKey, username)
  document.cookie = `${rememberedUsernameKey}=${encodeURIComponent(username)}; Path=/; Max-Age=${30 * 24 * 60 * 60}; SameSite=Lax`
}
function clearRememberedUsername() {
  localStorage.removeItem(rememberedUsernameKey)
  document.cookie = `${rememberedUsernameKey}=; Path=/; Max-Age=0; SameSite=Lax`
}
const year = computed(() => new Date().getFullYear())
const rules: FormRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }]
}
async function submit() {
  if (!(await formRef.value?.validate().catch(() => false))) return
  loading.value = true
  try {
    const username = form.username.trim()
    await auth.login(username, form.password, form.remember)
    if (form.remember) saveRememberedUsername(username)
    else clearRememberedUsername()
    const redirect =
      typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
        ? route.query.redirect
        : '/dashboard'
    await router.replace(redirect)
  } catch {
    ElMessage.error('用户名或密码错误，请重新输入')
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  const username = typeof route.query.account === 'string' ? route.query.account : readRememberedUsername()
  if (username) form.username = username
})
watch(
  () => [form.username, form.remember] as const,
  ([username, remember]) => {
    const value = username.trim()
    if (remember && value) saveRememberedUsername(value)
    else if (!remember) clearRememberedUsername()
  }
)
</script>

<template>
  <main class="login-page">
    <section class="login-brand-panel">
      <div class="brand"><span>F</span><strong>FlowX</strong></div>
      <div class="brand-copy">
        <div class="eyebrow">流量转发平台</div>
        <h1><span>让每一次真实打开</span><span>按收益转给客户</span></h1>
        <p>维护客户产品链接和渠道入口，按日 IP 次数高价优先转发，并留下可核对的访问统计。</p>
        <div class="feature-list">
          <div>
            <Icon icon="ep:data-analysis" /><span
              ><b>实时洞察</b><small>入口 PV、计费 IP 和收入一目了然</small></span
            >
          </div>
          <div>
            <Icon icon="ep:connection" /><span><b>按日分配</b><small>同一 IP 先打满高价客户次数</small></span>
          </div>
          <div>
            <Icon icon="ep:lock" /><span><b>安全可审计</b><small>权限隔离与关键操作留痕</small></span>
          </div>
        </div>
      </div>
      <div class="orb orb-one" />
      <div class="orb orb-two" />
    </section>
    <section class="login-form-panel">
      <div class="mobile-brand"><span>F</span><strong>FlowX</strong></div>
      <div class="login-box">
        <div class="welcome">
          <h2>欢迎回来</h2>
          <p>登录 FlowX 管理后台继续工作</p>
        </div>
        <el-form
          ref="formRef"
          :model="form"
          :rules="rules"
          size="large"
          autocomplete="on"
          @submit.prevent="submit"
        >
          <el-form-item prop="username"
            ><el-input
              v-model="form.username"
              name="username"
              placeholder="请输入用户名"
              autocomplete="username"
              ><template #prefix><Icon icon="ep:user" /></template></el-input
          ></el-form-item>
          <el-form-item prop="password"
            ><el-input
              v-model="form.password"
              name="password"
              type="password"
              show-password
              placeholder="请输入密码"
              autocomplete="current-password"
              ><template #prefix><Icon icon="ep:lock" /></template></el-input
          ></el-form-item>
          <div class="login-options">
            <el-checkbox v-model="form.remember">保持登录</el-checkbox><span>账户问题请联系管理员</span>
          </div>
          <el-button native-type="submit" type="primary" :loading="loading" class="submit"
            >登录管理后台</el-button
          >
        </el-form>
        <div class="security-tip"><Icon icon="ep:circle-check" /> 连接受安全策略保护，操作将写入审计日志</div>
      </div>
      <footer>© {{ year }} FlowX · 流量转发系统</footer>
    </section>
  </main>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  display: grid;
  grid-template-columns: minmax(460px, 44%) 1fr;
  background: #fff;
}
.login-brand-panel {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  padding: 42px 54px;
  color: #fff;
  background: linear-gradient(145deg, #20206f 0%, #5557e9 54%, #4779f2 100%);
}
.brand,
.mobile-brand {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 23px;
}
.brand span,
.mobile-brand span {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  border-radius: 12px;
  background: #fff;
  color: #5d5fef;
  font-weight: 800;
  box-shadow: 0 8px 24px rgb(16 24 40/20%);
}
.brand-copy {
  position: relative;
  z-index: 2;
  margin: auto 0;
  max-width: 560px;
}
.eyebrow {
  font-size: 12px;
  letter-spacing: 2px;
  opacity: 0.75;
}
.brand-copy h1 {
  margin: 18px 0 20px;
  font-size: 44px;
  line-height: 1.25;
  letter-spacing: -1px;
}
.brand-copy h1 span {
  display: block;
}
.brand-copy > p {
  max-width: 500px;
  line-height: 1.8;
  color: rgb(255 255 255/76%);
}
.feature-list {
  display: grid;
  gap: 20px;
  margin-top: 46px;
}
.feature-list > div {
  display: flex;
  align-items: center;
  gap: 14px;
}
.feature-list .iconify {
  padding: 10px;
  box-sizing: content-box;
  border-radius: 12px;
  font-size: 22px;
  background: rgb(255 255 255/13%);
}
.feature-list span {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.feature-list small {
  color: rgb(255 255 255/66%);
}
.orb {
  position: absolute;
  border-radius: 50%;
  background: rgb(255 255 255/7%);
}
.orb-one {
  width: 360px;
  height: 360px;
  right: -170px;
  top: -100px;
}
.orb-two {
  width: 260px;
  height: 260px;
  left: -100px;
  bottom: -120px;
}
.login-form-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 48px;
  background: linear-gradient(180deg, #fff, #fafbff);
}
.login-box {
  width: min(430px, 100%);
}
.welcome {
  margin-bottom: 34px;
}
.welcome h2 {
  margin: 0 0 10px;
  font-size: 30px;
  color: #1d2433;
}
.welcome p {
  margin: 0;
  color: #8a93a5;
}
.login-box :deep(.el-input__wrapper) {
  height: 50px;
  border-radius: 10px;
  box-shadow: 0 0 0 1px #e1e5ed inset;
}
.login-box :deep(.el-input__wrapper.is-focus) {
  box-shadow:
    0 0 0 1px #6264ef inset,
    0 5px 16px rgb(93 95 239/10%);
}
.login-options {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin: -2px 0 20px;
  color: #9aa2b1;
  font-size: 12px;
}
.submit {
  width: 100%;
  height: 50px;
  border: 0;
  border-radius: 10px;
  font-size: 15px;
  background: linear-gradient(100deg, #5c5ee9, #7274f2);
  box-shadow: 0 8px 20px rgb(93 95 239/25%);
}
.security-tip {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  margin-top: 24px;
  color: #9aa2b1;
  font-size: 12px;
}
.security-tip .iconify {
  color: #34b27b;
}
.mobile-brand {
  display: none;
  margin-bottom: 40px;
  color: #1d2433;
}
footer {
  position: absolute;
  bottom: 25px;
  color: #a2a9b6;
  font-size: 12px;
}
@media (max-width: 900px) {
  .login-page {
    display: block;
    background: linear-gradient(160deg, #f4f5ff, #fff 55%);
  }
  .login-brand-panel {
    display: none;
  }
  .login-form-panel {
    min-height: 100vh;
    padding: 32px 24px;
  }
  .mobile-brand {
    display: flex;
  }
  .login-box {
    max-width: 420px;
    padding: 28px 24px;
    border: 1px solid #ebeef5;
    border-radius: 18px;
    background: #fff;
    box-shadow: 0 18px 45px rgb(31 40 80/8%);
  }
  footer {
    position: static;
    margin-top: 30px;
  }
}
@media (max-width: 480px) {
  .login-form-panel {
    padding: 22px 16px;
  }
  .login-box {
    padding: 25px 18px;
  }
  .welcome h2 {
    font-size: 26px;
  }
  .login-options span {
    display: none;
  }
}
</style>
