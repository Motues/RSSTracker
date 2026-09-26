<template>
  <BaseModal :open="open" title="编辑订阅" @close="emit('close')">
    <div class="space-y-4">
      <div>
        <label class="block text-sm text-gray-600 dark:text-gray-300 mb-1">显示名称</label>
        <input v-model="customTitle" type="text" placeholder="留空则使用订阅源自带标题"
               class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-gray-600
                      bg-white dark:bg-gray-900 text-gray-800 dark:text-gray-100
                      focus:outline-none focus:ring-2 focus:ring-blue-500">
        <p class="mt-1 text-xs text-gray-400 truncate">订阅源标题：{{ feed?.title || '(未知)' }}</p>
      </div>

      <div>
        <label class="block text-sm text-gray-600 dark:text-gray-300 mb-1">订阅链接</label>
        <input v-model="url" type="text"
               class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-gray-600
                      bg-white dark:bg-gray-900 text-gray-800 dark:text-gray-100 font-mono
                      focus:outline-none focus:ring-2 focus:ring-blue-500">
        <p class="mt-1 text-xs text-gray-400">修改后会重新抓取；粘贴网站首页也会自动识别订阅地址。</p>
      </div>

      <div>
        <label class="block text-sm text-gray-600 dark:text-gray-300 mb-1">所属分组</label>
        <select v-model="folderValue"
                class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-gray-600
                       bg-white dark:bg-gray-900 text-gray-800 dark:text-gray-100 focus:outline-none focus:ring-2 focus:ring-blue-500">
          <option value="none">未分组</option>
          <option v-for="folder in folders" :key="folder.id" :value="String(folder.id)">{{ folder.name }}</option>
        </select>
      </div>

      <div v-if="feed?.suggested_url" class="p-3 rounded-md bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-700">
        <p class="text-xs text-amber-700 dark:text-amber-300 mb-2">
          检测到可能可用的新链接：<span class="font-mono break-all">{{ feed.suggested_url }}</span>
        </p>
        <button class="text-xs px-2 py-1 rounded bg-amber-500 text-white hover:bg-amber-600"
                @click="emit('apply-suggest', feed.id)">
          一键替换为该链接
        </button>
      </div>
    </div>

    <template #footer>
      <button class="px-4 py-2 text-sm rounded text-gray-600 dark:text-gray-300 hover:bg-gray-100 dark:hover:bg-gray-700"
              @click="emit('close')">
        取消
      </button>
      <button class="px-4 py-2 text-sm rounded bg-blue-600 text-white hover:bg-blue-700 disabled:opacity-50
                     flex items-center gap-1"
              :disabled="loading" @click="save">
        <i v-if="loading" class="ph ph-spinner animate-spin"></i>
        保存
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  feed: { type: Object, default: null },
  folders: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'save', 'apply-suggest'])

const customTitle = ref('')
const url = ref('')
const folderValue = ref('none')

watch(
  () => props.open,
  value => {
    if (!value) return
    customTitle.value = props.feed?.custom_title || ''
    url.value = props.feed?.url || ''
    folderValue.value = props.feed?.folder_id ? String(props.feed.folder_id) : 'none'
  }
)

const save = () => {
  if (props.loading) return
  emit('save', {
    id: props.feed.id,
    custom_title: customTitle.value.trim(),
    url: url.value.trim(),
    folder_id: folderValue.value,
    original_folder_id: props.feed.folder_id ? String(props.feed.folder_id) : 'none',
    original_url: props.feed.url,
  })
}
</script>
