<template>
  <BaseModal :open="open" title="添加 RSS 订阅源" @close="emit('close')">
    <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-2">订阅链接或网站地址</label>
    <input v-model="url" type="text" autofocus
           placeholder="https://example.com/rss.xml 或 https://example.com"
           class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700
                  bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                  focus:outline-none focus:ring-2 focus:ring-blue-500"
           @keyup.enter="submit">

    <p class="mt-2 text-xs text-gray-400 dark:text-neutral-500 leading-relaxed">
      支持直接粘贴网站首页：会自动查找页面声明的 RSS/Atom 地址，也会尝试常见的
      <span class="font-mono">/feed.xml</span>、<span class="font-mono">/rss.xml</span> 等路径。
    </p>

    <div v-if="loading" class="mt-3 flex items-center gap-2 text-sm text-blue-600 dark:text-blue-400">
      <i class="ph ph-spinner animate-spin"></i>
      正在探测订阅链接并抓取首篇文章，请稍候…
    </div>

    <template #footer>
      <button class="px-4 py-2 text-sm rounded text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
              @click="emit('close')">
        取消
      </button>
      <button class="px-4 py-2 text-sm rounded bg-blue-600 text-white hover:bg-blue-700 disabled:opacity-50
                     flex items-center gap-1"
              :disabled="loading || !url.trim()"
              @click="submit">
        <i v-if="loading" class="ph ph-spinner animate-spin"></i>
        添加
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'submit'])

const url = ref('')

watch(
  () => props.open,
  value => {
    if (value) url.value = ''
  }
)

const submit = () => {
  const value = url.value.trim()
  if (!value || props.loading) return
  emit('submit', value)
}
</script>
