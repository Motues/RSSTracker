<template>
  <div class="sticky top-0 z-20 mb-3 rounded-xl border border-brand-200/70 bg-white/95 p-2.5 shadow-sm backdrop-blur dark:border-brand-500/30 dark:bg-neutral-900/95">
    <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-gray-600 dark:text-neutral-300">
      <span>{{ $t('articleBatch.selectedCount', { count: selectedCount }) }}</span>
      <div class="flex items-center gap-2">
        <button type="button" class="hover:text-brand-600 dark:hover:text-brand-300" @click="emit('select-all')">
          {{ allSelected ? $t('articleBatch.deselectAll') : $t('articleBatch.selectAll') }}
        </button>
        <button type="button" class="hover:text-brand-600 dark:hover:text-brand-300" @click="emit('clear')">{{ $t('articleBatch.exit') }}</button>
      </div>
    </div>
    <div class="mt-2 flex flex-wrap gap-2">
      <button v-for="action in actions" :key="action.key" type="button" :disabled="!selectedCount"
              :class="actionClass" @click="emit('action', action.key)">
        <i :class="['ph', action.icon, 'mr-1']"></i>{{ action.label }}
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { t } from '../i18n'

defineProps({
  selectedCount: { type: Number, default: 0 },
  allSelected: { type: Boolean, default: false },
})

const emit = defineEmits(['select-all', 'clear', 'action'])

const actions = computed(() => [
  { key: 'mark_read', label: t('articleBatch.markRead'), icon: 'ph-check-square-offset' },
  { key: 'mark_unread', label: t('articleBatch.markUnread'), icon: 'ph-envelope' },
  { key: 'star', label: t('articleBatch.star'), icon: 'ph-star' },
  { key: 'unstar', label: t('articleBatch.unstar'), icon: 'ph-star-half' },
])

const actionClass = 'inline-flex h-8 items-center rounded-lg border border-gray-200 bg-white px-2.5 text-xs font-medium text-gray-600 transition-colors hover:border-brand-300 hover:bg-brand-50 hover:text-brand-700 disabled:cursor-not-allowed disabled:opacity-40 dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-300 dark:hover:border-brand-500/40 dark:hover:bg-brand-500/10 dark:hover:text-brand-200'
</script>