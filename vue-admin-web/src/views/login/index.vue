<script setup lang="ts">
import PaletteSwitch from '@/components/PaletteSwitch.vue'
import LanguageSwitch from '@/components/LanguageSwitch.vue'
import { t, brandDescription } from '@/i18n'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'
import { Lock, User, CircleCheck } from '@element-plus/icons-vue'
import { useBrand } from '@/composables/useBrand'
import { installDynamicRoutes } from '@/router'
import { useAuthStore } from '@/stores/modules/auth'
import { appConfig } from '@/config/app'
import * as adminApi from '@/api/admin'
import type { CaptchaChallenge } from '@/api/admin'

interface LoginForm {
  username: string
  password: string
  captchaAnswer: string
  remember: boolean
}

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const formRef = ref<FormInstance>()
const loading = ref(false)
const brandImageAvailable = ref(true)
const { logoUrl } = useBrand()
watch(logoUrl, () => {
  brandImageAvailable.value = true
})
const captchaLoading = ref(false)
const challenge = ref<CaptchaChallenge | null>(null)
const form = reactive<LoginForm>({
  username: '',
  password: '',
  captchaAnswer: '',
  remember: true,
})

const rules = computed<FormRules<LoginForm>>(() => ({
  username: [{ required: true, message: t('请输入用户名'), trigger: 'blur' }],
  password: [
    { required: true, message: t('请输入密码'), trigger: 'blur' },
    { min: 8, message: t('密码不能少于 8 位'), trigger: 'blur' },
  ],
  captchaAnswer: [
    { required: true, message: t('请输入计算结果'), trigger: 'blur' },
    { pattern: /^\d{1,3}$/, message: t('请输入 0–81 的数字结果'), trigger: 'blur' },
  ],
}))

async function loadCaptcha(showError = true) {
  captchaLoading.value = true
  challenge.value = null
  form.captchaAnswer = ''
  try {
    challenge.value = await adminApi.captcha()
    return challenge.value
  } catch (error) {
    if (showError) ElMessage.error(error instanceof Error ? error.message : t('验证码加载失败'))
    return null
  } finally {
    captchaLoading.value = false
  }
}

onMounted(() => void loadCaptcha())

async function submit() {
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return
  if (!challenge.value) {
    ElMessage.error(t('请先加载验证码'))
    void loadCaptcha()
    return
  }

  loading.value = true
  try {
    await authStore.login(
      form.username,
      form.password,
      form.remember,
      challenge.value.captchaId,
      form.captchaAnswer,
    )
    installDynamicRoutes()
    ElMessage.success(t('欢迎回来，{0}', authStore.user?.nickname))
    const redirect = authStore.user?.mustChangePassword
      ? '/account/password?required=1'
      : typeof route.query.redirect === 'string'
        ? route.query.redirect
        : '/dashboard'
    await router.replace(redirect)
  } catch (error) {
    const message = error instanceof Error ? error.message : t('用户名、密码或验证码不正确')
    await loadCaptcha(false)
    ElMessage.error(message)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <section class="login-story">
      <div class="login-story-inner">
        <div class="login-brand">
          <img
            v-if="brandImageAvailable"
            class="brand-image"
            :src="logoUrl"
            :alt="appConfig.name"
            @error="brandImageAvailable = false"
          />
          <span v-else class="brand-mark">{{ appConfig.mark }}</span>
          <span class="brand-copy">
            <strong>{{ appConfig.shortName }}</strong>
            <small>{{ t('Vue 管理控制台') }}</small>
          </span>
        </div>
        <div class="login-pitch">
          <span class="login-kicker">{{ t('真实 API · 权限 · 审计') }}</span>
          <h1>{{ t('把管理工作，') }}<br />{{ t('做得更清楚一点。') }}</h1>
          <p>{{ brandDescription(appConfig.description) }}</p>
        </div>
        <div class="login-proof">
          <span
            ><el-icon><CircleCheck /></el-icon>{{ t('动态权限') }}</span
          >
          <span
            ><el-icon><CircleCheck /></el-icon>{{ t('安全续签') }}</span
          >
          <span
            ><el-icon><CircleCheck /></el-icon>{{ t('操作审计') }}</span
          >
        </div>
      </div>
    </section>
    <section class="login-panel">
      <div class="login-card">
        <div class="login-language"><PaletteSwitch /><LanguageSwitch /></div>
        <div class="login-heading">
          <span class="login-heading-label">{{ t('管理后台') }}</span>
          <h2>{{ t('系统登录') }}</h2>
          <p>{{ t('请输入由管理员分配的账号和密码') }}</p>
        </div>
        <div class="login-notice">
          <el-icon><CircleCheck /></el-icon>{{ t('当前版本仅连接真实后端服务') }}
        </div>

        <el-form
          label-position="top"
          ref="formRef"
          :model="form"
          :rules="rules"
          size="large"
          @keyup.enter="submit"
        >
          <el-form-item prop="username" :label="t('用户名')">
            <el-input
              v-model="form.username"
              :placeholder="t('请输入用户名')"
              :prefix-icon="User"
            />
          </el-form-item>
          <el-form-item prop="password" :label="t('密码')">
            <el-input
              v-model="form.password"
              type="password"
              show-password
              :placeholder="t('请输入密码')"
              :prefix-icon="Lock"
            />
          </el-form-item>
          <el-form-item prop="captchaAnswer" :label="t('验证码')">
            <div class="captcha-control">
              <el-input
                v-model="form.captchaAnswer"
                inputmode="numeric"
                maxlength="3"
                autocomplete="off"
                :placeholder="t('请输入计算结果')"
              />
              <button
                type="button"
                class="captcha-image-button"
                :disabled="captchaLoading"
                :title="t('点击刷新验证码')"
                @click="loadCaptcha()"
              >
                <img v-if="challenge" :src="challenge.image" :alt="t('算术验证码，点击刷新')" />
                <span v-else>{{ captchaLoading ? t('加载中…') : t('重新加载') }}</span>
              </button>
            </div>
          </el-form-item>
          <div class="login-options">
            <el-checkbox v-model="form.remember">{{ t('记住登录状态') }}</el-checkbox>
            <span>{{ t('账号由系统管理员创建') }}</span>
          </div>

          <el-button
            class="login-button"
            type="primary"
            :loading="loading"
            :disabled="!challenge || captchaLoading"
            @click="submit"
          >
            {{ t('登录系统') }}
          </el-button>
        </el-form>
      </div>
      <footer>{{ appConfig.copyright }}</footer>
    </section>
  </div>
</template>

<style scoped lang="scss">
.login-page {
  display: grid;
  grid-template-columns: 48% minmax(0, 52%);
  min-height: 100vh;
  background: var(--surface-bg);
}
.login-story {
  display: flex;
  align-items: center;
  min-width: 0;
  padding: clamp(30px, 5vw, 78px);
  color: #fff;
  background:
    radial-gradient(
      circle at 18% 20%,
      color-mix(in srgb, var(--primary-color) 20%, transparent),
      transparent 36%
    ),
    radial-gradient(
      circle at 80% 75%,
      color-mix(in srgb, var(--palette-gradient-start) 13%, transparent),
      transparent 30%
    ),
    linear-gradient(135deg, var(--sidebar-submenu-bg), var(--sidebar-bg) 48%, var(--sidebar-hover));
}
.login-story-inner {
  max-width: 520px;
  width: 100%;
  margin: 0 auto;
}
.login-brand {
  display: flex;
  align-items: center;
  gap: 13px;
}
.brand-image,
.brand-mark {
  flex: 0 0 auto;
  width: 46px;
  height: 46px;
  border-radius: 11px;
}
.brand-image {
  object-fit: contain;
}
.brand-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  font-weight: 800;
  background: linear-gradient(135deg, var(--palette-gradient-start), var(--palette-gradient-end));
}
.brand-copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.brand-copy strong {
  font-size: 16px;
  letter-spacing: 1px;
}
.brand-copy small {
  color: rgb(255 255 255 / 70%);
  font-size: 12px;
}
.login-pitch {
  margin: 76px 0 54px;
}
.login-kicker {
  color: var(--sidebar-active-color);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 1.5px;
}
.login-pitch h1 {
  font-size: clamp(36px, 3.35vw, 44px);
  line-height: 1.2;
  font-weight: 650;
  margin: 14px 0 20px;
  letter-spacing: -1px;
}
.login-pitch p {
  color: rgb(255 255 255 / 78%);
  font-size: 15px;
  line-height: 1.65;
  max-width: 410px;
}
.login-proof {
  display: flex;
  flex-wrap: wrap;
  gap: 12px 16px;
  color: rgb(255 255 255 / 85%);
  font-size: 12px;
}
.login-proof span {
  display: flex;
  align-items: center;
  gap: 5px;
}
.login-proof .el-icon {
  color: var(--sidebar-active-color);
}
.login-panel {
  display: flex;
  position: relative;
  align-items: center;
  justify-content: center;
  padding: 44px 32px 66px;
  min-width: 0;
}
.login-card {
  width: 100%;
  max-width: 420px;
}
.login-language {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
  margin-bottom: 20px;
}
.login-heading {
  margin-bottom: 18px;
}
.login-heading-label {
  color: var(--accent-text);
  font-size: 12px;
  font-weight: 600;
}
.login-heading h2 {
  margin: 6px 0;
  color: var(--text-primary);
  font-size: 28px;
  font-weight: 650;
  letter-spacing: -0.4px;
}
.login-heading p {
  color: var(--text-secondary);
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
}
.login-notice {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 10px 12px;
  border-radius: 6px;
  background: var(--accent-soft);
  color: var(--accent-text);
  font-size: 12px;
  margin-bottom: 20px;
}
.login-options {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin: -2px 0 18px;
  color: var(--text-secondary);
  font-size: 11px;
}
.captcha-control {
  width: 100%;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 142px;
  gap: 10px;
}
.captcha-image-button {
  height: 40px;
  padding: 0;
  overflow: hidden;
  border: 1px solid var(--border-color);
  border-radius: 4px;
  color: var(--accent-text);
  background: var(--accent-soft);
  cursor: pointer;
  &:hover:not(:disabled) {
    border-color: var(--primary-color);
  }
  &:disabled {
    cursor: wait;
  }
  img {
    width: 100%;
    height: 100%;
    display: block;
  }
  span {
    font-size: 12px;
  }
}
.login-button {
  width: 100%;
  height: 42px;
  font-size: 15px;
}
footer {
  position: absolute;
  bottom: 24px;
  left: 0;
  width: 100%;
  color: var(--text-secondary);
  font-size: 12px;
  text-align: center;
}
@media (max-width: 820px) {
  .login-page {
    display: flex;
    flex-direction: column;
    justify-content: center;
  }
  .login-story {
    padding: 26px 24px 12px;
    background: none;
    color: var(--text-primary);
  }
  .login-story-inner {
    max-width: 420px;
  }
  .brand-copy small {
    color: var(--text-secondary);
  }
  .login-pitch,
  .login-proof {
    display: none;
  }
  .login-panel {
    padding: 12px 24px 58px;
  }
}
@media (max-width: 400px) {
  .login-story {
    padding: 24px 16px 8px;
  }
  .login-panel {
    padding: 10px 16px 48px;
  }
  .captcha-control {
    grid-template-columns: minmax(0, 1fr) 116px;
  }
  .login-options {
    gap: 4px;
    flex-wrap: wrap;
  }
}
</style>
