<script setup lang="ts">
import { t, departmentName } from '@/i18n'
import { computed } from 'vue'
import { Connection, Key, Menu, User, UserFilled } from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/modules/auth'
import { appConfig } from '@/config/app'

const authStore = useAuthStore()
const greeting = computed(() => {
  const hour = new Date().getHours()
  if (hour < 11) return t('上午好')
  if (hour < 14) return t('中午好')
  if (hour < 18) return t('下午好')
  return t('晚上好')
})
const capabilities = computed(() => [
  { label: t('角色'), value: authStore.user?.roles.length ?? 0, icon: UserFilled },
  { label: t('动作权限'), value: authStore.permissions.length, icon: Key },
  {
    label: t('部门'),
    value: departmentName(authStore.user?.department.code, authStore.user?.department.name) || '-',
    icon: User,
  },
  { label: t('岗位'), value: authStore.user?.jobs.length ?? 0, icon: Connection },
])
const entries = computed(() =>
  [
    {
      title: t('用户管理'),
      description: t('维护员工、部门、岗位和角色绑定'),
      path: '/system/users',
      permission: 'user:list',
      icon: User,
    },
    {
      title: t('角色授权'),
      description: t('配置角色级别、数据范围和权限树'),
      path: '/system/roles',
      permission: 'roles:list',
      icon: UserFilled,
    },
    {
      title: t('菜单权限'),
      description: t('查看服务端统一的菜单与按钮权限节点'),
      path: '/system/menus',
      permission: 'menu:list',
      icon: Menu,
    },
    {
      title: t('在线会话'),
      description: t('查看活动会话并处理异常登录'),
      path: '/monitor/online',
      permission: 'online:kick',
      icon: Connection,
    },
  ].filter((item) => authStore.can(item.permission)),
)
</script>

<template>
  <div class="app-container dashboard-page">
    <section class="welcome-panel">
      <div>
        <span class="welcome-kicker">{{ t('ADMIN SYSTEM READY') }}</span>
        <h1>{{ greeting }}，{{ authStore.user?.nickname }}</h1>
        <p>{{ t('{0} 已从服务端加载当前账号、动态菜单和动作权限。', appConfig.name) }}</p>
      </div>
      <div class="welcome-actions">
        <el-tag type="success" effect="plain">{{ t('认证与权限已就绪') }}</el-tag>
        <router-link v-if="authStore.can('user:list')" to="/system/users">
          <el-button type="primary">{{ t('管理用户') }}</el-button>
        </router-link>
      </div>
    </section>

    <section class="stat-grid">
      <article v-for="item in capabilities" :key="item.label" class="stat-card panel-card">
        <el-icon :size="24"><component :is="item.icon" /></el-icon>
        <div>
          <span>{{ item.label }}</span
          ><strong>{{ item.value }}</strong>
        </div>
      </article>
    </section>

    <section class="panel-card entry-panel">
      <header>
        <strong>{{ t('当前可用的核心能力') }}</strong
        ><span>{{ t('只显示当前账号有权访问的入口') }}</span>
      </header>
      <div v-if="entries.length" class="entry-grid">
        <router-link v-for="entry in entries" :key="entry.path" :to="entry.path">
          <el-icon><component :is="entry.icon" /></el-icon>
          <div>
            <strong>{{ entry.title }}</strong
            ><span>{{ entry.description }}</span>
          </div>
        </router-link>
      </div>
      <el-empty v-else :description="t('当前账号暂无系统管理权限')" :image-size="72" />
    </section>
  </div>
</template>

<style scoped lang="scss">
.dashboard-page {
  max-width: 1400px;
  margin: 0 auto;
}
.welcome-panel {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 24px;
}
.welcome-panel h1 {
  margin: 7px 0 8px;
  color: var(--text-primary);
  font-size: 26px;
  font-weight: 600;
}
.welcome-panel p {
  margin: 0;
  color: var(--text-secondary);
  font-size: 13px;
  line-height: 1.5;
}
.welcome-kicker {
  font-size: 11px;
  color: var(--accent-text);
  font-weight: 600;
  letter-spacing: 1px;
}
.welcome-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  align-items: center;
  gap: 12px;
  flex-shrink: 0;
}
.stat-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-top: 16px;
  gap: 16px;
}
.stat-card {
  display: flex;
  align-items: center;
  min-height: 100px;
  padding: 20px;
  color: var(--primary-color);
  gap: 14px;
}
.stat-card > .el-icon {
  width: 44px;
  height: 44px;
  flex-shrink: 0;
  color: var(--accent-text);
  background: var(--accent-soft);
  border-radius: 9px;
}
.stat-card div {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.stat-card span {
  color: var(--text-secondary);
  font-size: 12px;
}
.stat-card strong {
  color: var(--text-primary);
  font-size: 20px;
  overflow-wrap: anywhere;
}
.entry-panel {
  margin-top: 16px;
}
.entry-panel > header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 18px 20px;
  border-bottom: 1px solid var(--border-light);
}
.entry-panel header span {
  color: var(--text-secondary);
  font-size: 11px;
}
.entry-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: 18px;
  gap: 12px;
}
.entry-grid a {
  display: flex;
  align-items: center;
  padding: 18px;
  background: var(--surface-bg);
  border: 1px solid var(--border-light);
  border-radius: 6px;
  gap: 12px;
}
.entry-grid a:hover {
  color: var(--primary-color);
  border-color: var(--primary-color);
}
.entry-grid .el-icon {
  width: 40px;
  height: 40px;
  flex-shrink: 0;
  font-size: 22px;
  color: var(--accent-text);
  background: var(--accent-soft);
  border-radius: 8px;
}
.entry-grid div {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.entry-grid span {
  color: var(--text-secondary);
  font-size: 12px;
}
@media (max-width: 900px) {
  .stat-grid,
  .entry-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 560px) {
  .stat-grid,
  .entry-grid {
    grid-template-columns: 1fr;
  }
  .welcome-panel {
    align-items: flex-start;
    flex-direction: column;
  }
  .welcome-actions {
    justify-content: flex-start;
  }
  .entry-panel > header {
    align-items: flex-start;
    flex-direction: column;
    gap: 4px;
  }
}
</style>
