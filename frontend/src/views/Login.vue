<template>
  <div class="relative min-h-screen flex items-center justify-center bg-gray-100 dark:bg-neutral-950 p-4">
    <!-- 右上角：深浅切换与语言切换 -->
    <div class="absolute top-3 right-3 flex items-center gap-1">
      <button type="button"
              class="inline-flex h-8 w-8 items-center justify-center rounded-md text-gray-500 transition-colors hover:bg-black/5 hover:text-gray-700 dark:text-neutral-300 dark:hover:bg-white/10 dark:hover:text-neutral-100"
              :title="$t('theme.title', { theme: themeLabel })"
              :aria-label="$t('theme.title', { theme: themeLabel })"
              @click="cycleTheme">
        <i :class="['ph text-xl', themeIcon]"></i>
      </button>
      <LocaleSwitcher />
    </div>

    <div class="bg-white dark:bg-neutral-900 p-6 md:p-8 rounded-lg shadow-md w-full max-w-sm">
      <div class="flex items-center justify-center gap-2 mb-6">
        <img src="/favicon.svg?v=3" alt="RSS Tracker" class="w-7 h-7">
        <h2 class="text-2xl font-bold text-brand-600 dark:text-brand-400">RSS Tracker</h2>
      </div>

      <form @submit.prevent="handleLogin">
        <div class="mb-4">
          <label class="block text-gray-700 dark:text-neutral-200 text-sm font-bold mb-2">{{ $t('login.username') }}</label>
          <input v-model="form.username" type="text" required placeholder="admin"
                 class="w-full px-3 py-2 rounded-md border border-gray-300 dark:border-neutral-700
                        bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                        focus:outline-none focus:ring-2 focus:ring-brand-500">
        </div>
        <div class="mb-6">
          <label class="block text-gray-700 dark:text-neutral-200 text-sm font-bold mb-2">{{ $t('login.password') }}</label>
          <input v-model="form.password" type="password" required placeholder="password"
                 class="w-full px-3 py-2 rounded-md border border-gray-300 dark:border-neutral-700
                        bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                        focus:outline-none focus:ring-2 focus:ring-brand-500">
        </div>

        <div v-if="errorMsg" class="mb-4 text-red-500 text-sm text-center">{{ errorMsg }}</div>

        <button type="submit" :disabled="loading"
                class="w-full bg-brand-500 text-white py-2 rounded-md hover:bg-brand-600 transition duration-200
                       flex justify-center items-center disabled:opacity-60">
          <span v-if="loading" class="animate-spin mr-2"><i class="ph ph-spinner"></i></span>
          {{ $t('login.submit') }}
        </button>
      </form>

    </div>
  </div>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import api, { apiMessage, errMsg } from '../api'
import { useTheme } from '../composables/useTheme'
import { useToast } from '../composables/useToast'
import { useI18n } from '../i18n'
import LocaleSwitcher from '../components/LocaleSwitcher.vue'

const router = useRouter()
const toast = useToast()
const { themeLabel, themeIcon, cycleTheme } = useTheme()
const { t } = useI18n()

const form = reactive({ username: '', password: '' })
const errorMsg = ref('')
const loading = ref(false)

const handleLogin = async () => {
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await api.post('/api/login', form)
    if (res.data.code === 200) {
      localStorage.setItem('rss_token', res.data.token)
      if (res.data.using_default_credentials) {
        localStorage.setItem('rss_default_credentials', '1')
      } else {
        localStorage.removeItem('rss_default_credentials')
      }
      router.push('/')
    } else {
      errorMsg.value = apiMessage(res.data, 'login.failed')
    }
  } catch (err) {
    errorMsg.value = errMsg(err, t('login.serverUnavailable'))
    if (err.response?.status === 429) toast.warn(errorMsg.value)
  } finally {
    loading.value = false
  }
}
</script>
