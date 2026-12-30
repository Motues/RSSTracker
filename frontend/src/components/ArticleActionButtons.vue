<template>
  <button type="button"
          @click.prevent.stop="emit('star', article)"
          :title="article.is_starred ? $t('article.unstarTooltip') : $t('article.starTooltip')"
          :aria-label="article.is_starred ? $t('article.unstarTooltip') : $t('article.starTooltip')"
          :aria-pressed="!!article.is_starred"
          :class="['p-1 rounded transition hover:bg-gray-100 dark:hover:bg-neutral-800',
                   article.is_starred ? 'text-amber-400' : 'text-gray-400 hover:text-amber-400']">
    <i :class="article.is_starred ? 'ph-fill ph-star' : 'ph ph-star'"></i>
  </button>
  <button type="button"
          @click.prevent.stop="emit('toggle-read', article)"
          :title="article.is_read ? $t('article.markUnreadTooltip') : $t('article.markReadTooltip')"
          :aria-label="article.is_read ? $t('article.markUnreadTooltip') : $t('article.markReadTooltip')"
          :class="['p-1 rounded transition hover:bg-gray-100 dark:hover:bg-neutral-800',
                   article.is_read ? 'text-gray-400 hover:text-brand-500' : 'text-brand-500']">
    <i :class="article.is_read ? 'ph ph-envelope' : 'ph ph-envelope-open'"></i>
  </button>
  <button type="button"
          @click.prevent.stop="emit('mark-above-read', article)"
          :title="$t('article.markAboveReadTooltip')"
          :aria-label="$t('article.markAboveReadTooltip')"
          class="p-1 rounded transition hover:bg-gray-100 dark:hover:bg-neutral-800 text-gray-400 hover:text-brand-500">
    <i class="ph ph-caret-double-up"></i>
  </button>
</template>

<script setup>
defineProps({
  article: { type: Object, required: true },
})

const emit = defineEmits(['star', 'toggle-read', 'mark-above-read'])
</script>
