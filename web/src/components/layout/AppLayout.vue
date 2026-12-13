<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import AppIcon from '@/components/common/AppIcon.vue'
import UnitAccess from './UnitAccess.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import { useSession } from '@/stores/session'
import { resetUnits, useUnits } from '@/stores/units'
import { errorMessage } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const { session, accountName, logout } = useSession()
const { units, selectedUnitId, loadUnits, loadAccess, error, accessError } = useUnits()
const scroll = useTemplateRef('scroll')
const moreOpen = shallowRef(false)
const signingOut = shallowRef(false)
const groups = [
  [
    { to: '/dashboard', icon: 'grid', label: '经营概览', short: '概览' },
    { to: '/properties', icon: 'building', label: '房源管理', short: '房源' },
    { to: '/rooms', icon: 'door', label: '房间管理', short: '房间' },
    { to: '/tenants', icon: 'users', label: '租客管理', short: '租客' },
  ],
  [
    { to: '/utilities', icon: 'meter', label: '月度抄表', short: '抄表' },
    { to: '/bills', icon: 'receipt', label: '租金账单', short: '账单' },
    { to: '/reports', icon: 'chart', label: '经营报表', short: '报表' },
  ],
  [
    { to: '/room-types', icon: 'home', label: '房型', short: '房型' },
    { to: '/meter-items', icon: 'droplet', label: '收费项', short: '收费项' },
    { to: '/users', icon: 'shield', label: '角色与授权', short: '授权' },
    { to: '/settings', icon: 'settings', label: '账号设置', short: '设置' },
  ],
]
const mobilePaths = ['/dashboard', '/rooms', '/utilities', '/bills']
const mobileTabs = groups.flat().filter((item) => mobilePaths.includes(item.to))
const moreTabs = groups.flat().filter((item) => !mobilePaths.includes(item.to))
const displayName = computed(
  () =>
    session.value?.account.Username ||
    session.value?.account.Email.split('@')[0] ||
    accountName.value,
)
const dark = shallowRef(document.documentElement.classList.contains('dark'))

function toggleTheme() {
  dark.value = !dark.value
  document.documentElement.classList.toggle('dark', dark.value)
  localStorage.setItem('rent-manager.theme', dark.value ? 'dark' : 'light')
}

function refreshWorkspace() {
  void loadUnits()
  void loadAccess()
}
watch(
  () => session.value?.account.ID,
  (id) => {
    resetUnits(id)
    if (id) refreshWorkspace()
  },
  { immediate: true, flush: 'sync' },
)

watch(
  [() => route.query.unit_id, units],
  ([id, available]) => {
    if (id && available.some((row) => row.id === Number(id))) selectedUnitId.value = Number(id)
  },
  { immediate: true, flush: 'sync' },
)
watch(
  () => route.path,
  () => {
    moreOpen.value = false
    scroll.value?.setScrollTop(0)
  },
)

function onVisibility() {
  if (document.visibilityState === 'visible') refreshWorkspace()
}
onMounted(() => document.addEventListener('visibilitychange', onVisibility))
onBeforeUnmount(() => document.removeEventListener('visibilitychange', onVisibility))

async function signOut() {
  if (signingOut.value) return
  signingOut.value = true
  try {
    await logout()
    resetUnits()
    await router.replace('/login')
  } catch (cause) {
    ElMessage.error(errorMessage(cause))
  } finally {
    signingOut.value = false
  }
}
</script>

<template>
  <div class="workspace">
    <a class="skip-link" href="#main-content">跳到主要内容</a>
    <aside class="sidebar">
      <RouterLink to="/dashboard" class="brand">
        <img src="/favicon.svg" width="42" height="42" alt="" />
        <span>租序</span>
      </RouterLink>
      <el-scrollbar class="nav-scroll">
        <nav aria-label="主导航">
          <div v-for="(items, i) in groups" :key="i" class="nav-group">
            <RouterLink
              v-for="item in items"
              :key="item.to"
              :to="item.to"
              class="nav-link pressable"
              :aria-label="item.label"
              :title="item.label"
            >
              <AppIcon :name="item.icon" :size="21" />
              <span>{{ item.label }}</span
              ><small>{{ item.short }}</small>
            </RouterLink>
          </div>
        </nav>
      </el-scrollbar>
      <div class="account">
        <RouterLink to="/settings" class="identity" aria-label="查看个人账号">
          <span class="avatar">{{ Array.from(displayName)[0]?.toUpperCase() }}</span>
          <span class="truncate" :title="displayName">{{ displayName }}</span>
        </RouterLink>
        <div class="account-actions">
          <button
            class="icon-button"
            :aria-label="dark ? '切换浅色模式' : '切换深色模式'"
            :title="dark ? '浅色模式' : '深色模式'"
            @click="toggleTheme"
          >
            <AppIcon :name="dark ? 'sun' : 'moon'" :size="18" />
          </button>
          <button
            class="icon-button"
            aria-label="退出登录"
            title="退出登录"
            :disabled="signingOut"
            @click="signOut"
          >
            <AppIcon name="logout" :size="18" />
          </button>
        </div>
      </div>
    </aside>
    <el-scrollbar ref="scroll" height="100dvh" :tabindex="0" aria-label="工作台内容">
      <main id="main-content" tabindex="-1" class="page-content">
        <el-alert
          v-if="error || accessError"
          type="error"
          :closable="false"
          class="workspace-error"
        >
          {{ error || accessError }}
          <el-button text type="primary" @click="refreshWorkspace">重新加载</el-button>
        </el-alert>
        <UnitAccess><slot /></UnitAccess>
      </main>
    </el-scrollbar>
    <nav class="tabbar" aria-label="常用功能">
      <RouterLink v-for="item in mobileTabs" :key="item.to" :to="item.to" class="tab pressable">
        <AppIcon :name="item.icon" :size="22" />{{ item.short }}
      </RouterLink>
      <button
        :class="['tab', { active: !mobilePaths.includes(route.path) }]"
        aria-haspopup="dialog"
        @click="moreOpen = true"
      >
        <AppIcon name="more" :size="22" />更多
      </button>
    </nav>
    <AppDialog v-model="moreOpen" title="更多功能" width="420px" class="more-sheet">
      <nav class="more-grid">
        <RouterLink
          v-for="item in moreTabs"
          :key="item.to"
          :to="item.to"
          class="pressable"
          @click="moreOpen = false"
        >
          <AppIcon :name="item.icon" :size="23" />{{ item.label }}
        </RouterLink>
        <button @click="toggleTheme">
          <AppIcon :name="dark ? 'sun' : 'moon'" :size="22" />{{
            dark ? '浅色模式' : '深色模式'
          }}
        </button>
      </nav>
      <div class="between identity-bar">
        <strong class="truncate">{{ displayName }}</strong>
        <button class="btn btn-danger" :disabled="signingOut" @click="signOut">
          <AppIcon name="logout" :size="18" />退出登录
        </button>
      </div>
    </AppDialog>
  </div>
</template>

<style scoped>
.workspace {
  display: grid;
  grid-template-columns: 14.75rem minmax(0, 1fr);
  height: 100dvh;
  background:
    radial-gradient(ellipse at 5% 0%, var(--accent-soft), transparent 35rem), var(--canvas);
}
.skip-link {
  position: fixed;
  z-index: 10;
  left: 1rem;
  top: -5rem;
  padding: 0.75rem;
  background: var(--surface);
}
.skip-link:focus {
  top: 1rem;
}
.sidebar {
  min-height: 0;
  display: flex;
  flex-direction: column;
  padding: 0 0.94rem;
  border-right: 1px solid var(--hairline);
  background: var(--glass);
  backdrop-filter: blur(32px) saturate(154%);
}
.brand {
  display: flex;
  align-items: center;
  gap: 0.78rem;
  padding: 1.9rem 1rem;
  font-size: 1.45rem;
  font-weight: 680;
  letter-spacing: -0.03em;
}
.brand img {
  border-radius: 28%;
  box-shadow: 0 4px 12px #007aff24;
}
.nav-scroll {
  flex: 1;
  min-height: 0;
}
.nav-scroll :deep(.el-scrollbar__bar) {
  display: none;
}
.nav-scroll :deep(.el-scrollbar__view) {
  height: 100%;
}
.nav-scroll nav {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  height: 100%;
  padding: 0.2rem;
}
.nav-group {
  display: contents;
}
.nav-group + .nav-group::before {
  content: '';
  flex: 0 0 1px;
  margin: 0.55rem 0.8rem;
  background: var(--hairline);
}
.nav-link {
  display: flex;
  flex: 1 1 0;
  align-items: center;
  gap: 0.9rem;
  min-height: 2rem;
  max-height: 2.9rem;
  padding: 0 1rem;
  border-radius: 0.85rem;
  font-size: 0.95rem;
  font-weight: 510;
  color: var(--text-primary);
}
.nav-link svg {
  color: var(--text-secondary);
}
.nav-link:hover {
  background: var(--surface-muted);
}
.nav-link.router-link-active {
  background: var(--el-color-primary);
  color: white;
  box-shadow: 0 3px 10px #0872ed26;
  font-weight: 580;
}
.nav-link.router-link-active svg {
  color: white;
}
.nav-link small,
.tabbar {
  display: none;
}
.account {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 1rem 0.4rem;
  border-top: 1px solid var(--hairline);
}
.identity {
  display: flex;
  gap: 0.65rem;
  align-items: center;
  font-weight: 540;
  font-size: 0.88rem;
  min-width: 0;
  flex: 1;
}
.avatar {
  display: grid;
  place-items: center;
  background: linear-gradient(145deg, #81baff, #316ad1);
  color: white;
  width: 2.3rem;
  height: 2.3rem;
  border-radius: 50%;
  flex: none;
}
.account-actions {
  display: flex;
  gap: 0.5rem;
}
.account .icon-button {
  width: 2rem;
  height: 2.5rem;
}
.page-content {
  max-width: 86rem;
  margin: auto;
  padding: clamp(1.8rem, 3.25vw, 3rem) clamp(1.5rem, 3.3vw, 3.4rem) 3rem;
}
.workspace-error {
  margin-bottom: 1rem;
}
@media (max-width: 1080px) {
  .workspace {
    grid-template-columns: 5.65rem minmax(0, 1fr);
  }
  .sidebar {
    padding-inline: 0.55rem;
  }
  .brand {
    padding: 1.05rem 0;
    justify-content: center;
  }
  .nav-link {
    flex-direction: column;
    justify-content: center;
    gap: 0.1rem;
    min-height: 2.6rem;
    max-height: 3.5rem;
    padding: 0 0.1rem;
  }
  .nav-link span,
  .brand span,
  .identity {
    display: none;
  }
  .nav-link small {
    display: block;
    font-size: 0.72rem;
  }
  .account {
    justify-content: center;
    padding: 0.55rem 0;
  }
}
@media (max-height: 790px) {
  .brand {
    padding-block: 1rem;
  }
  .nav-group + .nav-group::before {
    margin-block: 0.34rem;
  }
  .account {
    padding-block: 0.55rem;
  }
}
@media (max-height: 680px) {
  .brand,
  .account {
    padding-block: 0.4rem;
  }
  .nav-scroll nav {
    gap: 0.14rem;
  }
  .nav-group + .nav-group::before {
    margin-block: 0.22rem;
  }
}
@media (max-width: 1080px) and (max-height: 640px) {
  .nav-link small {
    display: none;
  }
  .nav-link {
    min-height: 2rem;
  }
}
@media (max-width: 720px) {
  .workspace {
    grid-template-columns: minmax(0, 1fr);
  }
  .sidebar {
    display: none;
  }
  .tabbar {
    position: fixed;
    z-index: 100;
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 0.5rem;
    bottom: max(0.8rem, env(safe-area-inset-bottom));
    left: 50%;
    transform: translateX(-50%);
    width: min(calc(100% - 1.5rem), 29rem);
    padding: 0.38rem;
    border: 1px solid var(--hairline);
    border-radius: 2.25rem;
    background: var(--glass);
    backdrop-filter: saturate(180%) blur(28px);
    box-shadow:
      0 5px 32px #162e521c,
      inset 0 1px 1px #ffffff50;
  }
  .tab {
    display: grid;
    justify-items: center;
    align-content: center;
    gap: 0.1rem;
    min-height: 3.2rem;
    border-radius: 2rem;
    font-size: 0.7rem;
    font-weight: 540;
    color: var(--text-secondary);
  }
  .tab.router-link-active,
  .tab.active {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .page-content {
    padding: max(1.45rem, env(safe-area-inset-top)) 1rem
      calc(6.4rem + env(safe-area-inset-bottom));
  }
}
.more-grid {
  display: grid;
  gap: 0.65rem;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.more-grid > * {
  display: grid;
  place-items: center;
  padding: 1rem 0.1rem;
  gap: 0.4rem;
  font-size: 0.87rem;
  background: var(--surface-secondary);
  border-radius: 1rem;
}
.more-grid svg {
  color: var(--accent);
}
.identity-bar {
  margin-top: 1rem;
}
</style>
