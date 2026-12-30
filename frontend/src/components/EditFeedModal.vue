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

      <div class="rounded-xl border border-gray-200 bg-gray-50/70 p-3 dark:border-neutral-800 dark:bg-neutral-950/40 space-y-3">
        <label class="flex items-start gap-2.5 cursor-pointer">
          <input v-model="fetchPaused" type="checkbox" class="mt-0.5 h-4 w-4 accent-brand-600">
          <span class="min-w-0">
            <span class="block text-sm text-gray-700 dark:text-neutral-200">{{ $t('editFeed.fetchPaused') }}</span>
            <span class="mt-0.5 block text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ feed?.auto_disabled ? $t('editFeed.autoDisabledHint') : $t('editFeed.fetchPausedHint') }}</span>
          </span>
        </label>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1" for="edit-feed-interval">{{ $t('editFeed.fetchInterval') }}</label>
            <input id="edit-feed-interval" v-model.trim="fetchInterval" type="text" :placeholder="$t('editFeed.fetchIntervalPlaceholder')"
                   class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700 bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100 focus:outline-none focus:ring-2 focus:ring-brand-500">
            <p class="mt-1 text-[11px] text-gray-400 dark:text-neutral-500">{{ $t('editFeed.fetchIntervalHint') }}</p>
          </div>
          <div>
            <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1">{{ $t('editFeed.fetchPriority') }}</label>
            <BaseDropdown v-model="priorityValue" :options="priorityOptions" size="sm" block :title="$t('editFeed.fetchPriority')" />
          </div>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1">{{ $t('editFeed.retention') }}</label>
            <BaseDropdown v-model="retentionValue" :options="retentionOptions" size="sm" block :title="$t('editFeed.retention')" />
            <p class="mt-1 text-[11px] text-gray-400 dark:text-neutral-500">{{ $t('editFeed.retentionHint') }}</p>
          </div>
          <div>
            <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-1" for="edit-feed-auto-disable">{{ $t('editFeed.autoDisable') }}</label>
            <input id="edit-feed-auto-disable" v-model.number="autoDisable" type="number" min="0" max="100"
                   class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700 bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100 focus:outline-none focus:ring-2 focus:ring-brand-500">
            <p class="mt-1 text-[11px] text-gray-400 dark:text-neutral-500">{{ $t('editFeed.autoDisableHint') }}</p>
          </div>
        </div>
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
const fetchPaused = ref(false)
const fetchInterval = ref('')
const priorityValue = ref('0')
const retentionValue = ref('inherit')
const autoDisable = ref(0)

const folderOptions = computed(() => [
  { value: 'none', label: t('common.ungrouped') },
  ...props.folders.map(folder => ({ value: String(folder.id), label: folder.name })),
])

const priorityOptions = computed(() => [
  { value: '1', label: t('editFeed.priorityHigh') },
  { value: '0', label: t('editFeed.priorityNormal') },
  { value: '-1', label: t('editFeed.priorityLow') },
])

const retentionOptions = computed(() => [
  { value: 'inherit', label: t('editFeed.retentionInherit') },
  { value: '0', label: t('editFeed.retentionNever') },
  { value: '7', label: t('editFeed.retentionDays', { count: 7 }) },
  { value: '30', label: t('editFeed.retentionDays', { count: 30 }) },
  { value: '90', label: t('editFeed.retentionDays', { count: 90 }) },
  { value: '180', label: t('editFeed.retentionDays', { count: 180 }) },
  { value: '365', label: t('editFeed.retentionDays', { count: 365 }) },
])

watch(
  () => props.open,
  value => {
    if (!value) return
    customTitle.value = props.feed?.custom_title || ''
    url.value = props.feed?.url || ''
    folderValue.value = props.feed?.folder_id ? String(props.feed.folder_id) : 'none'
    fetchPaused.value = !!props.feed?.fetch_paused
    fetchInterval.value = props.feed?.fetch_interval || ''
    priorityValue.value = String(props.feed?.fetch_priority ?? 0)
    retentionValue.value = props.feed?.retention_days === null || props.feed?.retention_days === undefined
      ? 'inherit'
      : String(props.feed.retention_days)
    autoDisable.value = props.feed?.auto_disable_after_failures ?? 0
  }
)

const save = () => {
  if (props.loading) return
  const folderId = folderValue.value === 'none' ? null : Number(folderValue.value)
  const retentionDays = retentionValue.value === 'inherit' ? null : Number(retentionValue.value)
  const autoDisableValue = Number.isFinite(autoDisable.value) ? Math.max(0, Math.min(100, Math.trunc(autoDisable.value))) : 0
  emit('save', {
    id: props.feed.id,
    custom_title: customTitle.value.trim(),
    original_custom_title: props.feed?.custom_title || '',
    url: url.value.trim(),
    folder_id: folderId,
    original_folder_id: props.feed?.folder_id ?? null,
    original_url: props.feed.url,
    fetch_paused: fetchPaused.value,
    original_fetch_paused: !!props.feed?.fetch_paused,
    fetch_interval: fetchInterval.value.trim(),
    original_fetch_interval: props.feed?.fetch_interval || '',
    fetch_priority: Number(priorityValue.value),
    original_fetch_priority: props.feed?.fetch_priority ?? 0,
    retention_days: retentionDays,
    original_retention_days: props.feed?.retention_days ?? null,
    auto_disable_after_failures: autoDisableValue,
    original_auto_disable_after_failures: props.feed?.auto_disable_after_failures ?? 0,
  })
}
</script>
