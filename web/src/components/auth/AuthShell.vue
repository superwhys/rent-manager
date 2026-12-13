<script setup lang="ts">
defineProps<{
  title: string
  description?: string
  restoring: boolean
  restoreError: string
  expired?: boolean
}>()
defineEmits<{ restore: [] }>()
</script>

<template>
  <main class="auth-page">
    <el-scrollbar height="100dvh" :tabindex="0" :aria-label="title">
      <div class="auth-wrap">
        <section class="auth-card" aria-labelledby="auth-title">
          <div class="auth-brand">
            <img src="/favicon.svg" width="40" height="40" alt="" />
            租序 <small>房东工作台</small>
          </div>
          <h1 id="auth-title">{{ title }}</h1>
          <p v-if="description" class="intro">{{ description }}</p>
          <el-alert
            v-if="expired"
            title="登录已失效，请重新登录。"
            type="warning"
            :closable="false"
            class="auth-notice"
          />
          <div v-if="restoreError" class="auth-notice" role="alert">
            <p>{{ restoreError }}</p>
            <button class="text-link" :disabled="restoring" @click="$emit('restore')">
              {{ restoring ? '正在验证…' : '重新验证当前会话' }}
            </button>
          </div>
          <p v-if="restoring" class="auth-notice" role="status">正在验证当前会话…</p>
          <slot />
        </section>
      </div>
    </el-scrollbar>
  </main>
</template>

<style scoped>
.auth-page {
  background: #82bff9 url('@/assets/coast.webp') 40% 50% / cover no-repeat;
}
.auth-wrap {
  min-height: 100dvh;
  display: flex;
  justify-content: flex-end;
  align-items: center;
  padding: max(2rem, env(safe-area-inset-top)) clamp(2rem, 10vw, 14rem)
    max(2rem, env(safe-area-inset-bottom)) 1.25rem;
}
.auth-card {
  width: min(100%, 27.5rem);
  background: color-mix(in srgb, var(--surface) 89%, transparent);
  border: 1px solid rgb(255 255 255 / 56%);
  backdrop-filter: blur(32px) saturate(150%);
  box-shadow:
    0 30px 80px rgb(21 56 104 / 17%),
    0 4px 16px rgb(21 56 104 / 7%);
  border-radius: 2rem;
  padding: 2.4rem 2.6rem 2.1rem;
}
.auth-brand {
  display: flex;
  align-items: center;
  gap: 0.65rem;
  font-weight: 660;
  font-size: 1.3rem;
  margin-bottom: 1.9rem;
}
.auth-brand small {
  padding-left: 0.7rem;
  border-left: 1px solid var(--border);
  font-size: 0.83rem;
  font-weight: 500;
  letter-spacing: 0.055em;
  color: var(--text-secondary);
}
.auth-brand img {
  box-shadow: 0 4px 10px #0670ea26;
  border-radius: 28%;
}
h1 {
  font-size: 1.92rem;
  margin-bottom: 1.5rem;
}
.intro {
  margin: -0.9rem 0 1.5rem;
  font-size: 0.89rem;
  color: var(--text-secondary);
}
.auth-notice {
  margin-bottom: 1rem;
  font-size: 0.88rem;
}
.auth-card :deep(.auth-form) {
  display: grid;
  gap: 1.15rem;
}
.auth-card :deep(input) {
  min-height: 3rem;
  padding: 0.65rem 0.9rem;
  font-size: 1rem;
  box-shadow: 0 1px 3px #0b398505;
}
.auth-card :deep(input[aria-invalid='true']) {
  border-color: var(--danger);
}
.auth-card :deep(.auth-error) {
  color: var(--danger);
  font-size: 0.83rem;
}
.auth-card :deep(.auth-submit) {
  width: 100%;
  margin-top: 0.45rem;
  min-height: 3.1rem;
  font-size: 1rem;
  font-weight: 600;
  border-radius: 1rem;
}
.auth-card :deep(.auth-switch) {
  margin-top: 1.55rem;
  text-align: center;
  font-size: 0.9rem;
  color: var(--text-secondary);
}
.auth-card :deep(a) {
  color: var(--accent);
  font-weight: 540;
}
.auth-card :deep(a:hover) {
  text-decoration: underline;
}
@media (max-width: 1000px) {
  .auth-wrap {
    padding-right: 5vw;
  }
  .auth-card {
    width: min(100%, 25rem);
    padding: 2rem;
  }
}
@media (max-width: 720px) {
  .auth-page {
    background-size: auto 60dvh;
    background-position: 10% top;
    background-color: var(--surface);
  }
  .auth-wrap {
    padding: clamp(8rem, 29dvh, 19rem) 0 0;
    align-items: stretch;
  }
  .auth-card {
    flex: 1;
    width: 100%;
    padding: 1.6rem clamp(1.2rem, 6vw, 3.5rem) max(2rem, env(safe-area-inset-bottom));
    border-radius: 1.8rem 1.8rem 0 0;
    border-bottom: 0;
  }
  .auth-brand {
    margin-bottom: 1.35rem;
  }
  h1 {
    font-size: 1.65rem;
    margin-bottom: 1.15rem;
  }
}
@media (max-height: 580px) {
  .auth-wrap {
    padding-top: 1.5rem;
  }
}
@media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
  .auth-card {
    background: var(--surface);
    backdrop-filter: none;
  }
}
</style>
