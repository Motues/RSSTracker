<template>
  <BaseModal :open="open" :title="$t('editFeed.title')" @close="emit('close')">
    <div class="space-y-4">
      <div>
        <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1">{{ $t('editFeed.displayName') }}</label>
        <input v-model="customTitle" type="text" :placeholder="$t('editFeed.displayNamePlaceholder')"
               class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700
                      bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                      focus:outline-none focus:ring-2 focus:ring-brand-500">
        <p class="mt-1 text-xs text-gray-400 truncate">{{ $t('editFeed.sourceTitle', { title: feed?.title || $t('editFeed.unknownTitle') }) }}</p>
      </div>

      <div>
        <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1">{{ $t('editFeed.feedUrl') }}</label>
        <input v-model="url" type="text"
               class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700
                      bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100 font-mono
                      focus:outline-none focus:ring-2 focus:ring-brand-500">
        <p class="mt-1 text-xs text-gray-400">{{ $t('editFeed.feedUrlHint') }}</p>
      </div>

      <div>
        <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1">{{ $t('editFeed.folder') }}</label>
        <BaseDropdown v-model="folderValue" :options="folderOptions" size="sm" block :title="$t('editFeed.folder')" />
      </div>

      <div v-if="feed?.suggested_url" class="p-3 rounded-md bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-700">
        <p class="text-xs text-amber-700 dark:text-amber-300 mb-2">
          {{ $t('editFeed.suggestedPrefix') }}<span class="font-mono break-all">{{ feed.suggested_url }}</span>
        </p>
        <button class="text-xs px-2 py-1 rounded bg-amber-500 text-white hover:bg-amber-600"
                @click="emit('apply-suggest', feed.id)">
          {{ $t('editFeed.applySuggestion') }}
        </button>
      </div>
    </div>

    <template #footer>
      <button class="px-4 py-2 text-sm rounded text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
              @click="emit('close')">
        {{ $t('common.cancel') }}
      </button>
      <button class="px-4 py-2 text-sm rounded bg-brand-500 text-white hover:bg-brand-600 disabled:opacity-50
                     flex items-center gap-1"
              :disabled="loading" @click="save">
        <i v-if="loading" class="ph ph-spinner animate-spin"></i>
        {{ $t('common.save') }}
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import BaseDropdown from './BaseDropdown.vue'
import { t } from '../i18n'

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

const folderOptions = computed(() => [
  { value: 'none', label: t('common.ungrouped') },
  ...props.folders.map(folder => ({ value: String(folder.id), label: folder.name })),
])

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
  const folderId = folderValue.value === 'none' ? null : Number(folderValue.value)
  emit('save', {
    id: props.feed.id,
    custom_title: customTitle.value.trim(),
    original_custom_title: props.feed?.custom_title || '',
    url: url.value.trim(),
    folder_id: folderId,
    original_folder_id: props.feed?.folder_id ?? null,
    original_url: props.feed.url,
  })
}
</script>
