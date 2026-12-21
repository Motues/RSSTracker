<template>
  <button type="button"
          @click.prevent.stop="emit('star', article)"
          :title="article.is_starred ? '取消收藏 (s)' : '收藏 (s)'"
          :class="['p-1 rounded transition hover:bg-gray-100 dark:hover:bg-neutral-800',
                   article.is_starred ? 'text-amber-400' : 'text-gray-400 hover:text-amber-400']">
    <i :class="article.is_starred ? 'ph ph-star-fill' : 'ph ph-star'"></i>
  </button>
  <button type="button"
          @click.prevent.stop="emit('toggle-read', article)"
          :title="article.is_read ? '标记为未读 (m)' : '标记为已读 (m)'"
          :class="['p-1 rounded transition hover:bg-gray-100 dark:hover:bg-neutral-800',
                   article.is_read ? 'text-gray-400 hover:text-blue-500' : 'text-blue-500']">
    <i :class="article.is_read ? 'ph ph-envelope' : 'ph ph-envelope-open'"></i>
  </button>
</template>

<script setup>
defineProps({
  article: { type: Object, required: true },
})

const emit = defineEmits(['star', 'toggle-read'])
</script>
