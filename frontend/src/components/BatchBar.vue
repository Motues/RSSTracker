<template>
  <div class="border-t border-gray-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 p-2 space-y-2">
    <div class="flex items-center justify-between text-xs text-gray-600 dark:text-neutral-300">
      <span>{{ $t('batch.selectedCount', { count: selectedCount }) }}</span>
      <div class="flex items-center gap-2">
        <button class="hover:text-brand-600" @click="emit('select-all')">{{ allSelected ? $t('batch.deselectAll') : $t('batch.selectAll') }}</button>
        <button class="hover:text-brand-600" @click="emit('clear')">{{ $t('batch.exit') }}</button>
      </div>
    </div>

    <div class="grid grid-cols-2 gap-2">
      <button :disabled="!selectedCount" :class="actionClass('green')" @click="emit('action', { action: 'mark_read' })">
        <i class="ph ph-check-square-offset mr-1"></i>{{ $t('batch.markRead') }}
      </button>
      <button :disabled="!selectedCount" :class="actionClass('brand')" @click="emit('action', { action: 'refresh' })">
        <i class="ph ph-arrows-clockwise mr-1"></i>{{ $t('batch.refresh') }}
      </button>
    </div>

    <div class="flex items-center gap-2">
      <BaseDropdown class="flex-1 min-w-0"
                    :model-value="''"
                    :options="moveOptions"
                    :placeholder="$t('batch.movePlaceholder')"
                    :disabled="!selectedCount"
                    size="xs"
                    :title="$t('batch.moveTitle')"
                    @update:modelValue="onMove" />
      <button :disabled="!selectedCount" :class="actionClass('red')" @click="emit('action', { action: 'delete' })">
        <i class="ph ph-trash mr-1"></i>{{ $t('common.delete') }}
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import BaseDropdown from './BaseDropdown.vue'
import { t } from '../i18n'

const props = defineProps({
  selectedCount: { type: Number, default: 0 },
  allSelected: { type: Boolean, default: false },
  folders: { type: Array, default: () => [] },
})

const emit = defineEmits(['select-all', 'clear', 'action'])

const moveOptions = computed(() => [
  { value: 'none', label: t('common.ungrouped') },
  ...props.folders.map(folder => ({ value: String(folder.id), label: folder.name })),
])

const actionClass = color => {
  const palette = {
    green: 'border-green-300 text-green-700 hover:bg-green-50 dark:border-green-700 dark:text-green-300 dark:hover:bg-green-900/30',
    brand: 'border-brand-300 text-brand-700 hover:bg-brand-50 dark:border-brand-700 dark:text-brand-300 dark:hover:bg-brand-900/30',
    red: 'border-red-300 text-red-600 hover:bg-red-50 dark:border-red-700 dark:text-red-300 dark:hover:bg-red-900/30',
  }
  return `flex items-center justify-center h-8 text-xs px-2 rounded border transition disabled:opacity-40 ${palette[color]}`
}

const onMove = value => {
  if (!value) return
  emit('action', { action: 'move', move_to: value })
}
</script>
