<template>
  <BaseModal :open="open" :title="$t('opmlPreview.title')" :subtitle="$t('opmlPreview.subtitle')" size="xl" @close="emit('close')">
    <template #icon>
      <i class="ph ph-upload-simple text-lg"></i>
    </template>

    <div v-if="loading" class="flex flex-col items-center justify-center gap-3 py-12 text-gray-400">
      <i class="ph ph-spinner animate-spin text-2xl"></i>
      <span class="text-sm">{{ $t('opmlPreview.loading') }}</span>
    </div>

    <div v-else-if="data" class="space-y-4">
      <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        <div class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/40">
          <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ $t('opmlPreview.summary.new') }}</p>
          <p class="mt-1 text-xl font-bold tabular-nums text-emerald-600 dark:text-emerald-300">{{ data.summary?.new ?? 0 }}</p>
        </div>
        <div class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/40">
          <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ $t('opmlPreview.summary.duplicate') }}</p>
          <p class="mt-1 text-xl font-bold tabular-nums text-amber-600 dark:text-amber-300">{{ data.summary?.duplicate ?? 0 }}</p>
        </div>
        <div class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/40">
          <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ $t('opmlPreview.summary.invalid') }}</p>
          <p class="mt-1 text-xl font-bold tabular-nums text-red-600 dark:text-red-300">{{ data.summary?.invalid ?? 0 }}</p>
        </div>
        <div class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/40">
          <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ $t('opmlPreview.summary.newFolders') }}</p>
          <p class="mt-1 text-xl font-bold tabular-nums text-gray-800 dark:text-neutral-100">{{ data.summary?.new_folders ?? 0 }}</p>
        </div>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2">
        <p class="text-xs text-gray-500 dark:text-neutral-400">{{ $t('opmlPreview.selectedCount', { count: selected.size }) }}</p>
        <div class="flex items-center gap-2 text-xs">
          <button type="button" class="font-medium text-brand-600 hover:underline dark:text-brand-300" @click="selectAllNew">{{ $t('opmlPreview.selectAll') }}</button>
          <span class="text-gray-300 dark:text-neutral-600">·</span>
          <button type="button" class="font-medium text-gray-500 hover:underline dark:text-neutral-400" @click="selected = new Set()">{{ $t('opmlPreview.deselectAll') }}</button>
        </div>
      </div>

      <div class="max-h-64 space-y-1.5 overflow-y-auto rounded-xl border border-gray-200/80 p-2 dark:border-neutral-800">
        <label v-for="entry in data.entries" :key="entry.index"
               class="flex cursor-pointer items-start gap-2.5 rounded-lg px-2 py-2 transition-colors"
               :class="entry.status === 'new' ? 'hover:bg-gray-50 dark:hover:bg-neutral-800/50' : 'opacity-70'">
          <input v-model="selectedModel[entry.index]" type="checkbox" :disabled="entry.status !== 'new'"
                 class="mt-0.5 h-4 w-4 shrink-0 accent-brand-600 disabled:cursor-not-allowed">
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="truncate text-sm font-medium text-gray-800 dark:text-neutral-100">{{ entry.title || entry.url }}</span>
              <span :class="statusClass(entry)">{{ statusLabel(entry) }}</span>
              <span v-if="entry.folder" class="inline-flex items-center gap-1 rounded-md bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-500 dark:bg-neutral-800 dark:text-neutral-400">
                <i class="ph ph-folder-simple"></i>{{ entry.folder }}
              </span>
            </div>
            <p class="mt-0.5 truncate font-mono text-[11px] text-gray-400 dark:text-neutral-500" :title="entry.url">{{ entry.url }}</p>
            <p v-if="entry.error" class="mt-0.5 break-words text-[11px] text-red-500 dark:text-red-300">{{ entry.error }}</p>
            <p v-if="entry.duplicate_in_file" class="mt-0.5 text-[11px] text-amber-600 dark:text-amber-300">{{ $t('opmlPreview.duplicateInFile') }}</p>
          </div>
        </label>
      </div>

      <div class="grid grid-cols-1 gap-3 rounded-xl border border-gray-200/80 bg-gray-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/30 sm:grid-cols-2">
        <label class="flex cursor-pointer items-start gap-2.5">
          <input v-model="autoDiscover" type="checkbox" class="mt-0.5 h-4 w-4 accent-brand-600">
          <span class="min-w-0">
            <span class="block text-xs font-medium text-gray-700 dark:text-neutral-200">{{ $t('opmlPreview.autoDiscover') }}</span>
            <span class="mt-0.5 block text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('opmlPreview.autoDiscoverHint') }}</span>
          </span>
        </label>
        <div>
          <span class="field-label mb-1.5 block text-[11px] font-medium text-gray-500 dark:text-neutral-400">{{ $t('opmlPreview.fetchMode') }}</span>
          <div class="flex flex-wrap gap-1.5">
            <button v-for="mode in fetchModes" :key="mode.value" type="button" :class="chipClass(fetchMode === mode.value)" @click="fetchMode = mode.value">
              {{ mode.label }}
            </button>
          </div>
          <p class="mt-1.5 text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ fetchModeHint }}</p>
        </div>
      </div>
    </div>

    <template #footer>
      <button type="button" class="rounded px-4 py-2 text-sm text-gray-600 hover:bg-gray-100 dark:text-neutral-300 dark:hover:bg-neutral-800" @click="emit('close')">
        {{ $t('common.cancel') }}
      </button>
      <button type="button" :disabled="importing || loading || !data || selected.size === 0"
              class="flex items-center gap-1 rounded bg-brand-500 px-4 py-2 text-sm text-white hover:bg-brand-600 disabled:opacity-50"
              @click="confirm">
        <i v-if="importing" class="ph ph-spinner animate-spin"></i>
        {{ importing ? $t('opmlPreview.importing') : $t('opmlPreview.import', { count: selected.size }) }}
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import { t } from '../i18n'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  data: { type: Object, default: null },
  importing: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'confirm'])

const selected = ref(new Set())
const selectedModel = reactive({})
const autoDiscover = ref(false)
const fetchMode = ref('background')

const fetchModes = computed(() => [
  { value: 'background', label: t('opmlPreview.fetchModeBackground') },
  { value: 'none', label: t('opmlPreview.fetchModeNone') },
  { value: 'sync', label: t('opmlPreview.fetchModeSync') },
])

const fetchModeHint = computed(() => {
  if (fetchMode.value === 'none') return t('opmlPreview.fetchModeNoneHint')
  if (fetchMode.value === 'sync') return t('opmlPreview.fetchModeSyncHint')
  return t('opmlPreview.fetchModeBackgroundHint')
})

const resetSelection = () => {
  const next = new Set()
  for (const entry of props.data?.entries || []) {
    const checked = entry.status === 'new'
    selectedModel[entry.index] = checked
    if (checked) next.add(entry.index)
  }
  selected.value = next
}

watch([() => props.open, () => props.data], ([open]) => {
  if (!open) return
  autoDiscover.value = false
  fetchMode.value = 'background'
  resetSelection()
}, { immediate: true })

watch(selectedModel, model => {
  const next = new Set()
  for (const entry of props.data?.entries || []) {
    if (entry.status === 'new' && model[entry.index]) next.add(entry.index)
  }
  selected.value = next
})

const selectAllNew = () => {
  for (const entry of props.data?.entries || []) {
    if (entry.status === 'new') selectedModel[entry.index] = true
  }
}

const statusLabel = entry => {
  if (entry.status === 'new') return t('opmlPreview.statusNew')
  if (entry.status === 'duplicate') return t('opmlPreview.statusDuplicate')
  return t('opmlPreview.statusInvalid')
}

const statusClass = entry => [
  'shrink-0 rounded-full px-1.5 py-0.5 text-[10px] font-medium',
  entry.status === 'new'
    ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300'
    : entry.status === 'duplicate'
      ? 'bg-amber-50 text-amber-700 dark:bg-amber-500/10 dark:text-amber-300'
      : 'bg-red-50 text-red-600 dark:bg-red-500/10 dark:text-red-300',
]

const chipClass = active =>
  `h-7 rounded-md border px-2 text-[11px] transition-colors ${active ? 'border-brand-400 bg-brand-50 font-medium text-brand-700 dark:border-brand-400/60 dark:bg-brand-500/15 dark:text-brand-200' : 'border-gray-200 bg-white text-gray-600 hover:border-gray-300 dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-300'}`

const confirm = () => {
  if (props.importing || selected.value.size === 0) return
  emit('confirm', {
    selected: Array.from(selected.value).sort((a, b) => a - b),
    autoDiscover: autoDiscover.value,
    fetchMode: fetchMode.value,
  })
}
</script>