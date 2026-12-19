<script setup lang="ts">
import { t, formatDate, departmentName, roleList, jobList, enumText } from '@/i18n'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'
import {
  Clock,
  Connection,
  Key,
  Lock,
  Message,
  Monitor,
  Phone,
  Postcard,
  User,
} from '@element-plus/icons-vue'
import { resetDynamicRoutes } from '@/router'
import * as adminApi from '@/api/admin'
import { useAuthStore } from '@/stores/modules/auth'
import { useTagsStore } from '@/stores/modules/tags'
import type {
  AccountSessionRecord,
  LoginLogRecord,
  SecuritySummary,
  UserProfileInput,
} from '@/types/account'
import { maskEmail, maskPhone, passwordRuleError, passwordStrength } from '@/utils/account'
import { useDictionary } from '@/composables/useDictionary'

type AccountSection = 'profile' | 'password' | 'security' | 'login-logs'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const tagsStore = useTagsStore()
const profileFormRef = ref<FormInstance>()
const passwordFormRef = ref<FormInstance>()
const savingProfile = ref(false)
const savingPassword = ref(false)
const security = ref<SecuritySummary | null>(null)
const loginLogs = ref<LoginLogRecord[]>([])
const sessions = ref<AccountSessionRecord[]>([])
const genderDictionary = useDictionary('sys_user_gender')
const section = computed<AccountSection>(() => {
  const value = route.path.split('/').at(-1)
  return value === 'password' || value === 'security' || value === 'login-logs' ? value : 'profile'
})
const sectionTitle = computed<Record<AccountSection, string>>(() => ({
  profile: t('个人资料'),
  password: t('修改密码'),
  security: t('账户安全'),
  'login-logs': t('登录日志'),
}))
const currentUser = computed(() => authStore.user)
const department = computed(() => currentUser.value?.department)
const roles = computed(() => currentUser.value?.roles ?? [])
const jobs = computed(() => currentUser.value?.jobs ?? [])

const profileForm = reactive<UserProfileInput>({
  nickname: '',
  gender: '男',
  phone: '',
  email: '',
  avatar: '',
})
const profileRules = computed<FormRules<UserProfileInput>>(() => ({
  nickname: [{ required: true, message: t('请输入昵称'), trigger: 'blur' }],
  phone: [
    { required: true, message: t('请输入手机号'), trigger: 'blur' },
    { pattern: /^1\d{10}$/, message: t('请输入正确的 11 位手机号'), trigger: 'blur' },
  ],
  email: [
    { required: true, message: t('请输入邮箱'), trigger: 'blur' },
    { type: 'email', message: t('请输入正确的邮箱地址'), trigger: 'blur' },
  ],
}))
const passwordForm = reactive({ currentPassword: '', newPassword: '', confirmPassword: '' })
const passwordRules = computed<FormRules>(() => ({
  currentPassword: [{ required: true, message: t('请输入当前密码'), trigger: 'blur' }],
  newPassword: [
    { required: true, message: t('请输入新密码'), trigger: 'blur' },
    {
      validator: (_rule, value, callback) => {
        const error = passwordRuleError(value, passwordForm.currentPassword)
        error ? callback(new Error(error)) : callback()
      },
      trigger: 'blur',
    },
  ],
  confirmPassword: [
    {
      validator: (_rule, value, callback) =>
        value === passwordForm.newPassword ? callback() : callback(new Error(t('两次密码不一致'))),
      trigger: 'blur',
    },
  ],
}))
const strength = computed(() => passwordStrength(passwordForm.newPassword))

function fillProfile() {
  if (!currentUser.value) return
  Object.assign(profileForm, {
    nickname: currentUser.value.nickname,
    gender: currentUser.value.gender,
    phone: currentUser.value.phone,
    email: currentUser.value.email,
    avatar: currentUser.value.avatar,
  })
}
watch(currentUser, fillProfile, { immediate: true })

async function saveProfile() {
  if (!(await profileFormRef.value?.validate().catch(() => false)) || !authStore.user) return
  savingProfile.value = true
  try {
    const profile = { ...profileForm, avatar: profileForm.avatar.trim() || profileForm.nickname[0] }
    await authStore.updateOwnProfile(profile)
    Object.assign(profileForm, profile)
    ElMessage.success(t('个人资料已更新'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('资料保存失败'))
  } finally {
    savingProfile.value = false
  }
}

async function changePassword() {
  if (!(await passwordFormRef.value?.validate().catch(() => false)) || !authStore.user) return
  savingPassword.value = true
  try {
    await authStore.changeOwnPassword(passwordForm.currentPassword, passwordForm.newPassword)
    ElMessage.success(t('密码修改成功，请使用新密码重新登录'))
    tagsStore.reset()
    resetDynamicRoutes()
    await router.replace('/login')
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('密码修改失败'))
  } finally {
    savingPassword.value = false
  }
}

async function loadAccountData() {
  try {
    const [summary, activeSessions, recentLogs] = await Promise.all([
      adminApi.securitySummary(),
      adminApi.ownSessions(),
      adminApi.ownLoginLogs(),
    ])
    security.value = summary
    sessions.value = activeSessions
    loginLogs.value = recentLogs
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('账户安全数据加载失败'))
  }
}

async function revokeOtherSessions() {
  const others = sessions.value.filter((item) => !item.current)
  try {
    await Promise.all(others.map((item) => adminApi.revokeOwnSession(item.id)))
    await loadAccountData()
    ElMessage.success(t('其他会话已退出'))
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : t('退出其他会话失败'))
  }
}

onMounted(() => {
  if (!authStore.user?.mustChangePassword) {
    void loadAccountData()
    void genderDictionary.load().catch(() => undefined)
  }
})
</script>

<template>
  <div class="app-container account-page">
    <div class="page-heading">
      <div>
        <h1 class="page-title">{{ sectionTitle[section] }}</h1>
        <p class="page-description">
          {{ t('账号自服务属于所有登录员工的基础能力，不进入业务菜单授权。') }}
        </p>
      </div>
      <el-tag type="success" effect="plain">{{ t('当前账号：{0}', currentUser?.username) }}</el-tag>
    </div>

    <div class="account-layout">
      <aside class="panel-card profile-summary">
        <div class="profile-avatar">{{ currentUser?.avatar }}</div>
        <strong>{{ currentUser?.nickname }}</strong>
        <span>{{ roleList(roles) }}</span>
        <el-divider />
        <dl>
          <div>
            <dt>
              <el-icon><Postcard /></el-icon>{{ t('部门') }}
            </dt>
            <dd>{{ departmentName(department?.code, department?.name) }}</dd>
          </div>
          <div>
            <dt>
              <el-icon><User /></el-icon>{{ t('岗位') }}
            </dt>
            <dd>{{ jobList(jobs) }}</dd>
          </div>
          <div>
            <dt>
              <el-icon><Phone /></el-icon>{{ t('手机') }}
            </dt>
            <dd>{{ maskPhone(currentUser?.phone ?? '') }}</dd>
          </div>
          <div>
            <dt>
              <el-icon><Message /></el-icon>{{ t('邮箱') }}
            </dt>
            <dd>{{ maskEmail(currentUser?.email ?? '') }}</dd>
          </div>
        </dl>
        <nav class="account-nav">
          <router-link to="/account/profile"><User />{{ t('个人资料') }}</router-link>
          <router-link to="/account/password"><Key />{{ t('修改密码') }}</router-link>
          <router-link to="/account/security"><Lock />{{ t('账户安全') }}</router-link>
          <router-link to="/account/login-logs"><Clock />{{ t('登录日志') }}</router-link>
        </nav>
      </aside>

      <section class="panel-card account-content">
        <template v-if="section === 'profile'">
          <header>
            <strong>{{ t('基本资料') }}</strong
            ><span>{{ t('权限相关信息只能由管理员维护') }}</span>
          </header>
          <el-form
            ref="profileFormRef"
            :model="profileForm"
            :rules="profileRules"
            label-width="82px"
          >
            <el-row :gutter="18">
              <el-col :xs="24" :sm="12"
                ><el-form-item :label="t('用户名')"
                  ><el-input :model-value="currentUser?.username" disabled /></el-form-item
              ></el-col>
              <el-col :xs="24" :sm="12"
                ><el-form-item :label="t('昵称')" prop="nickname"
                  ><el-input
                    v-model="profileForm.nickname"
                    maxlength="20"
                    show-word-limit /></el-form-item
              ></el-col>
              <el-col :xs="24" :sm="12"
                ><el-form-item :label="t('头像文字')"
                  ><el-input
                    v-model="profileForm.avatar"
                    maxlength="2"
                    :placeholder="t('留空时取昵称首字')" /></el-form-item
              ></el-col>
              <el-col :xs="24" :sm="12"
                ><el-form-item :label="t('性别')"
                  ><el-select
                    v-model="profileForm.gender"
                    :loading="genderDictionary.loading.value"
                    style="width: 100%"
                    ><el-option
                      v-for="item in genderDictionary.options.value"
                      :key="item.value"
                      :label="item.label"
                      :value="item.value" /></el-select></el-form-item
              ></el-col>
              <el-col :xs="24" :sm="12"
                ><el-form-item :label="t('手机号')" prop="phone"
                  ><el-input v-model="profileForm.phone" /></el-form-item
              ></el-col>
              <el-col :xs="24" :sm="12"
                ><el-form-item :label="t('邮箱')" prop="email"
                  ><el-input v-model="profileForm.email" /></el-form-item
              ></el-col>
            </el-row>
            <div class="form-actions">
              <el-button @click="fillProfile">{{ t('重置') }}</el-button
              ><el-button type="primary" :loading="savingProfile" @click="saveProfile">{{
                t('保存资料')
              }}</el-button>
            </div>
          </el-form>
        </template>

        <template v-else-if="section === 'password'">
          <header>
            <strong>{{ t('修改登录密码') }}</strong
            ><span>{{ t('成功后所有会话立即退出') }}</span>
          </header>
          <el-alert
            v-if="authStore.user?.mustChangePassword"
            :title="t('这是初始或重置密码，修改完成后才能继续使用系统。')"
            type="error"
            :closable="false"
            show-icon
          />
          <el-alert
            :title="t('建议定期更换密码，不要复用其他网站的密码。密码仅由服务端安全哈希保存。')"
            type="warning"
            :closable="false"
            show-icon
          />
          <el-form
            ref="passwordFormRef"
            class="password-form"
            :model="passwordForm"
            :rules="passwordRules"
            label-width="92px"
          >
            <el-form-item :label="t('当前密码')" prop="currentPassword"
              ><el-input
                v-model="passwordForm.currentPassword"
                type="password"
                show-password
                autocomplete="current-password"
            /></el-form-item>
            <el-form-item :label="t('新密码')" prop="newPassword"
              ><el-input
                v-model="passwordForm.newPassword"
                type="password"
                show-password
                autocomplete="new-password"
            /></el-form-item>
            <div class="strength">
              <span>{{ t('密码强度') }}</span
              ><i v-for="index in 3" :key="index" :class="{ active: index <= strength }" /><b>{{
                [t('未设置'), t('弱'), t('中'), t('强')][strength]
              }}</b>
            </div>
            <el-form-item :label="t('确认密码')" prop="confirmPassword"
              ><el-input
                v-model="passwordForm.confirmPassword"
                type="password"
                show-password
                autocomplete="new-password"
            /></el-form-item>
            <div class="form-actions">
              <el-button type="primary" :loading="savingPassword" @click="changePassword">{{
                t('确认修改')
              }}</el-button>
            </div>
          </el-form>
        </template>

        <template v-else-if="section === 'security'">
          <header>
            <strong>{{ t('安全设置') }}</strong
            ><span>{{ t('查看密码状态与服务端设备会话') }}</span>
          </header>
          <div class="security-list">
            <article>
              <span class="security-icon"><Key /></span>
              <div>
                <strong>{{ t('登录密码') }}</strong>
                <p>
                  {{
                    t(
                      '上次修改：{0}',
                      security?.passwordChangedAt
                        ? formatDate(security.passwordChangedAt)
                        : t('暂无记录'),
                    )
                  }}
                </p>
              </div>
              <el-button link type="primary" @click="router.push('/account/password')">{{
                t('修改')
              }}</el-button>
            </article>
            <article>
              <span class="security-icon"><Lock /></span>
              <div>
                <strong>{{ t('首次改密') }}</strong>
                <p>
                  {{
                    security?.mustChangePassword
                      ? t('当前账号必须尽快修改初始密码')
                      : t('当前密码状态正常')
                  }}
                </p>
              </div>
              <el-button link type="primary" @click="router.push('/account/password')">{{
                t('修改')
              }}</el-button>
            </article>
            <article>
              <span class="security-icon"><Phone /></span>
              <div>
                <strong>{{ t('安全手机') }}</strong>
                <p>{{ t('{0} · 用于安全提醒和身份验证', maskPhone(currentUser?.phone ?? '')) }}</p>
              </div>
              <el-button link type="primary" @click="router.push('/account/profile')">{{
                t('修改')
              }}</el-button>
            </article>
            <article>
              <span class="security-icon"><Connection /></span>
              <div>
                <strong>{{ t('设备会话') }}</strong>
                <p>{{ t('当前共 {0} 个有效会话', sessions.length) }}</p>
              </div>
              <el-button
                link
                type="danger"
                :disabled="sessions.length <= 1"
                @click="revokeOtherSessions"
                >{{ t('退出其他会话') }}</el-button
              >
            </article>
          </div>
          <div v-for="item in sessions" :key="item.id" class="session-card">
            <el-icon><Monitor /></el-icon>
            <div>
              <strong>{{ item.device }}</strong
              ><span
                >{{ item.ip }} · {{ item.location }} · {{ formatDate(item.lastActiveAt) }}</span
              >
            </div>
            <el-tag :type="item.current ? 'success' : 'info'" size="small">{{
              item.current ? t('当前会话') : t('其他会话')
            }}</el-tag>
          </div>
        </template>

        <template v-else>
          <header>
            <strong>{{ t('最近登录') }}</strong
            ><span>{{ t('仅显示当前账号的登录记录') }}</span>
          </header>
          <el-table :data="loginLogs" stripe border>
            <el-table-column prop="loginAt" :label="t('登录时间')" min-width="165"
              ><template #default="{ row }">{{
                formatDate(row.loginAt)
              }}</template></el-table-column
            >
            <el-table-column prop="ip" :label="t('IP 地址')" min-width="125" />
            <el-table-column prop="location" :label="t('登录地点')" min-width="130" />
            <el-table-column prop="device" :label="t('设备')" min-width="150" />
            <el-table-column :label="t('结果')" width="90"
              ><template #default="{ row }"
                ><el-tag :type="row.status === 'success' ? 'success' : 'danger'" size="small">{{
                  row.status === 'success' ? t('成功') : t('失败')
                }}</el-tag></template
              ></el-table-column
            >
            <el-table-column prop="message" :label="t('说明')" min-width="180"
              ><template #default="{ row }">{{
                enumText('loginMessages', row.message)
              }}</template></el-table-column
            >
          </el-table>
        </template>
      </section>
    </div>
  </div>
</template>

<style scoped lang="scss">
.account-layout {
  display: grid;
  grid-template-columns: 260px minmax(0, 1fr);
  gap: 16px;
}
.profile-summary {
  padding: 26px 18px 18px;
  text-align: center;
}
.profile-avatar {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 76px;
  height: 76px;
  margin: 0 auto 14px;
  color: #fff;
  font-size: 26px;
  font-weight: 600;
  background: linear-gradient(135deg, var(--palette-gradient-end), var(--palette-gradient-start));
  border-radius: 18px;
  box-shadow: 0 8px 20px color-mix(in srgb, var(--primary-color) 25%, transparent);
}
.profile-summary > strong {
  display: block;
  color: var(--text-primary);
  font-size: 17px;
}
.profile-summary > span {
  display: block;
  margin-top: 5px;
  color: var(--text-secondary);
  font-size: 12px;
}
dl {
  margin: 0;
  text-align: left;
}
dl div {
  display: flex;
  justify-content: space-between;
  padding: 7px 0;
  gap: 10px;
}
dt {
  display: flex;
  align-items: center;
  color: var(--text-secondary);
  gap: 6px;
}
dd {
  margin: 0;
  color: var(--text-primary);
  text-align: right;
}
.account-nav {
  display: grid;
  margin: 18px -8px -4px;
  gap: 4px;
}
.account-nav a {
  display: flex;
  align-items: center;
  padding: 10px 12px;
  border-radius: 4px;
  gap: 9px;
}
.account-nav a:hover,
.account-nav a.router-link-active {
  color: var(--primary-color);
  background: var(--surface-muted);
}
.account-nav svg,
.security-icon svg {
  width: 16px;
  height: 16px;
}
.account-content {
  min-height: 560px;
  padding-bottom: 24px;
}
.account-content > header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 24px;
  padding: 18px 22px;
  border-bottom: 1px solid var(--border-light);
}
.account-content > header strong {
  color: var(--text-primary);
  font-size: 15px;
}
.account-content > header span {
  color: var(--text-secondary);
  font-size: 12px;
}
.account-content :deep(.el-form) {
  padding: 0 24px;
}
.account-content > .el-alert {
  width: calc(100% - 48px);
  margin: 0 24px 24px;
}
.form-actions {
  display: flex;
  justify-content: flex-end;
  padding-top: 8px;
  gap: 8px;
}
.password-form {
  max-width: 590px;
}
.strength {
  display: flex;
  align-items: center;
  margin: -8px 0 18px 92px;
  color: var(--text-secondary);
  font-size: 11px;
  gap: 5px;
}
.strength i {
  width: 60px;
  height: 5px;
  background: var(--border-light);
  border-radius: 3px;
}
.strength i.active {
  background: var(--primary-color);
}
.strength b {
  min-width: 20px;
  font-weight: 500;
}
.security-list {
  padding: 0 22px;
}
.security-list article {
  display: flex;
  align-items: center;
  min-height: 82px;
  border-bottom: 1px solid var(--border-lighter);
  gap: 14px;
}
.security-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  color: var(--primary-color);
  background: var(--surface-muted);
  border-radius: 9px;
}
.security-list article div {
  flex: 1;
}
.security-list strong,
.session-card strong {
  color: var(--text-primary);
}
.security-list p {
  margin: 5px 0 0;
  color: var(--text-secondary);
  font-size: 12px;
}
.session-card {
  display: flex;
  align-items: center;
  margin: 16px 22px 0;
  padding: 14px;
  background: var(--surface-muted);
  border: 1px solid var(--border-light);
  border-radius: 5px;
  gap: 12px;
}
.session-card > .el-icon {
  color: var(--primary-color);
  font-size: 22px;
}
.session-card div {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
}
.session-card span {
  color: var(--text-secondary);
  font-size: 11px;
}
.account-content > .el-table {
  width: calc(100% - 44px);
  margin: 0 22px;
}
@media (max-width: 900px) {
  .account-layout {
    grid-template-columns: 1fr;
  }
  .profile-summary {
    padding-bottom: 12px;
  }
  .account-nav {
    grid-template-columns: repeat(4, 1fr);
  }
  .account-nav a {
    justify-content: center;
  }
  .profile-summary dl {
    display: none;
  }
}
@media (max-width: 600px) {
  .account-nav {
    grid-template-columns: repeat(2, 1fr);
  }
  .account-content > header {
    align-items: flex-start;
    flex-direction: column;
    gap: 5px;
  }
  .strength {
    margin-left: 0;
  }
}
</style>
