<template>
  <div class="min-h-screen flex items-center justify-center bg-gray-100 dark:bg-neutral-950 p-4">
    <div class="bg-white dark:bg-neutral-900 p-6 md:p-8 rounded-lg shadow-md w-full max-w-sm">
      <div class="flex items-center justify-center gap-2 mb-6">
        <img src="/favicon.svg" alt="RSS Tracker" class="w-7 h-7">
        <h2 class="text-2xl font-bold text-blue-600 dark:text-blue-400">RSS Tracker</h2>
      </div>

      <form @submit.prevent="handleLogin">
        <div class="mb-4">
          <label class="block text-gray-700 dark:text-neutral-200 text-sm font-bold mb-2">用户名</label>
          <input v-model="form.username" type="text" required placeholder="admin"
                 class="w-full px-3 py-2 rounded-md border border-gray-300 dark:border-neutral-700
                        bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                        focus:outline-none focus:ring-2 focus:ring-blue-500">
        </div>
        <div class="mb-6">
          <label class="block text-gray-700 dark:text-neutral-200 text-sm font-bold mb-2">密码</label>
          <input v-model="form.password" type="password" required placeholder="password"
                 class="w-full px-3 py-2 rounded-md border border-gray-300 dark:border-neutral-700
                        bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                        focus:outline-none focus:ring-2 focus:ring-blue-500">
        </div>

        <div v-if="errorMsg" class="mb-4 text-red-500 text-sm text-center">{{ errorMsg }}</div>

        <button type="submit" :disabled="loading"
                class="w-full bg-blue-600 text-white py-2 rounded-md hover:bg-blue-700 transition duration-200
                       flex justify-center items-center disabled:opacity-60">
          <span v-if="loading" class="animate-spin mr-2"><i class="ph ph-spinner"></i></span>
          登录
        </button>
      </form>

      <button class="mt-4 w-full text-xs text-gray-400 hover:text-gray-600 dark:hover:text-neutral-300 flex items-center justify-center gap-1"
              @click="cycleTheme">
        <i :class="['ph', themeIcon]"></i>{{ themeLabel }}
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, reactive } from 'vue'
import { useRouter } from 'vue-router'
import api, { errMsg } from '../api'
import { useTheme } from '../composables/useTheme'
import { useToast } from '../composables/useToast'

const router = useRouter()
const toast = useToast()
const { themeLabel, themeIcon, cycleTheme } = useTheme()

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
      router.push('/')
    } else {
      errorMsg.value = res.data.message || '登录失败'
    }
  } catch (err) {
    errorMsg.value = errMsg(err, '服务器连接失败')
    if (err.response?.status === 429) toast.warn(errorMsg.value)
  } finally {
    loading.value = false
  }
}
</script>
