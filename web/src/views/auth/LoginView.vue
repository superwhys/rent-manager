<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import AuthShell from '@/components/auth/AuthShell.vue'
import EmailCodeField from '@/components/auth/EmailCodeField.vue'
import AppIcon from '@/components/common/AppIcon.vue'
import { useAuthPage } from '@/composables/useAuthPage'
import { useEmailCode } from '@/composables/useEmailCode'
import { emailError, loginPasswordError, verificationCodeError } from '@/utils/authValidation'
import { errorMessage } from '@/utils/format'

const { auth, route, router, redirect, restoring, restoreError, restore, signal } =
  useAuthPage()
const method = ref<'password' | 'code'>('password')
const methods = [
  { value: 'password', label: '密码登录' },
  { value: 'code', label: '验证码登录' },
] as const
const email = ref('')
const password = ref('')
const code = ref('')
const busy = ref(false)
const reveal = ref(false)
const error = ref('')
const touched = reactive({ email: false, password: false, code: false })
const emailValidation = computed(() => (touched.email ? emailError(email.value) : ''))
const passwordValidation = computed(() =>
  touched.password ? loginPasswordError(password.value) : '',
)
const codeValidation = computed(() => (touched.code ? verificationCodeError(code.value) : ''))
const emailCode = useEmailCode(email)
const { sending, remaining, message, error: sendError } = emailCode
const disabled = computed(() => busy.value || restoring.value)

watch([email, method], () => {
  code.value = ''
  touched.code = false
  error.value = ''
})
watch(method, () => {
  reveal.value = false
  password.value = ''
  touched.password = false
})

async function sendCode() {
  if (disabled.value) return
  touched.email = true
  await emailCode.send()
}

async function submit() {
  if (disabled.value || sending.value) return
  touched.email = true
  touched.password = method.value === 'password'
  touched.code = method.value === 'code'
  if (emailValidation.value || passwordValidation.value || codeValidation.value) return
  busy.value = true
  error.value = ''
  try {
    if (method.value === 'password') {
      await auth.loginWithPassword(
        { email: email.value.trim(), password: password.value },
        signal,
      )
    } else {
      await auth.loginWithCode({ email: email.value.trim(), code: code.value }, signal)
    }
    if (signal.aborted) return
    password.value = ''
    code.value = ''
    await router.replace(redirect.value)
  } catch (cause) {
    if (!signal.aborted) error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AuthShell
    title="欢迎回来"
    :restoring="restoring"
    :restore-error="restoreError"
    :expired="Boolean(route.query.expired)"
    @restore="restore"
  >
    <div class="segmented login-methods" role="group" aria-label="登录方式">
      <button
        v-for="option in methods"
        :key="option.value"
        type="button"
        :aria-pressed="method === option.value"
        :disabled="disabled || sending"
        @click="method = option.value"
      >
        {{ option.label }}
      </button>
    </div>
    <form class="auth-form" novalidate @submit.prevent="submit">
      <div class="field">
        <label for="login-email">邮箱地址</label>
        <input
          id="login-email"
          v-model="email"
          type="email"
          autocomplete="username"
          autocapitalize="none"
          spellcheck="false"
          placeholder="name@example.com"
          :disabled="disabled"
          :aria-invalid="Boolean(emailValidation)"
          :aria-describedby="emailValidation ? 'login-email-error' : undefined"
          @blur="touched.email = true"
        />
        <small v-if="emailValidation" id="login-email-error" class="auth-error" role="alert">
          {{ emailValidation }}
        </small>
      </div>
      <div v-if="method === 'password'" class="field">
        <div class="between password-label">
          <label for="login-password">密码</label>
          <RouterLink :to="{ path: '/reset-password', query: { redirect } }"
            >忘记密码？</RouterLink
          >
        </div>
        <div class="password-input">
          <input
            id="login-password"
            v-model="password"
            :type="reveal ? 'text' : 'password'"
            autocomplete="current-password"
            placeholder="输入账号密码"
            :disabled="disabled"
            :aria-invalid="Boolean(passwordValidation)"
            :aria-describedby="passwordValidation ? 'login-password-error' : undefined"
            @blur="touched.password = true"
          />
          <button
            type="button"
            :aria-label="reveal ? '隐藏密码' : '显示密码'"
            :aria-pressed="reveal"
            @click="reveal = !reveal"
          >
            <AppIcon :name="reveal ? 'hide' : 'eye'" :size="19" />
          </button>
        </div>
        <small
          v-if="passwordValidation"
          id="login-password-error"
          class="auth-error"
          role="alert"
        >
          {{ passwordValidation }}
        </small>
      </div>
      <EmailCodeField
        v-else
        v-model="code"
        :disabled="disabled"
        :sending="sending"
        :remaining="remaining"
        :message="message"
        :send-error="sendError"
        :validation-error="codeValidation"
        @send="sendCode"
        @blur="touched.code = true"
      />
      <p v-if="error" class="auth-error" role="alert">{{ error }}</p>
      <el-button
        native-type="submit"
        type="primary"
        :loading="busy"
        :disabled="disabled || sending"
        class="auth-submit"
      >
        登录
      </el-button>
    </form>
    <p class="auth-switch">
      还没有账号？
      <RouterLink
        :to="{ path: '/register', query: { redirect } }"
        :aria-disabled="disabled"
        :tabindex="disabled ? -1 : undefined"
        @click="disabled && $event.preventDefault()"
        >创建账号</RouterLink
      >
    </p>
  </AuthShell>
</template>

<style scoped>
.login-methods {
  display: flex;
  margin-bottom: 1.55rem;
}
.login-methods button {
  flex: 1;
  min-height: 2.35rem;
}
.password-label {
  font-size: 0.875rem;
  font-weight: 520;
}
.password-label a {
  font-size: 0.8125rem;
}
.password-input {
  position: relative;
}
.password-input #login-password {
  padding-right: 3.1rem;
}
.password-input button {
  position: absolute;
  right: 0.1rem;
  top: 0;
  width: 2.9rem;
  height: 100%;
  display: grid;
  place-items: center;
  color: var(--text-secondary);
}
</style>
