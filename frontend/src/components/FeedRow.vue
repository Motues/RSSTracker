<template>
  <div :draggable="!selecting && !dragDisabled"
       :class="['feed-row', rowClass]"
       :data-feed-id="feed.id"
       @click="onClick"
       @dragstart="emit('dragstart', feed.id)"
       @dragend="emit('dragend')"
       @dragover.prevent="onDragOver"
       @drop.prevent="emit('drop-row', feed.id)">
    <span v-if="active" class="sidebar-accent"></span>

    <input v-if="selecting" type="checkbox" :checked="checked"
           class="h-4 w-4 shrink-0 cursor-pointer accent-brand-600"
           @click.stop
           @change="emit('toggle-select', feed.id)">

    <i v-if="feed.is_failed" class="ph ph-warning-circle shrink-0 text-sm text-red-500"
       :title="feed.last_error ? $t('feedRow.fetchFailed', { error: feed.last_error }) : $t('feedRow.fetchFailedGeneric')"></i>
    <i v-else-if="feed.fetch_paused" class="ph ph-pause-circle shrink-0 text-sm text-gray-400 dark:text-neutral-500"
       :title="feed.auto_disabled ? $t('feedRow.autoDisabledTooltip') : $t('feedRow.pausedTooltip')"></i>

    <span class="min-w-0 flex-1 truncate" :title="feed.url">{{ displayName }}</span>

    <span v-if="feed.unread_count > 0" :class="badgeClass">{{ feed.unread_count }}</span>

    <!-- 桌面端操作区始终占位（invisible），只在 hover 时显示，避免撑高行或让标题宽度跳动；
         移动端没有 hover，编辑/删除按钮常显 -->
    <div v-if="!selecting"
         class="flex shrink-0 items-center md:invisible md:group-hover:visible md:group-focus-within:visible">
      <button type="button" class="flex h-8 w-8 items-center justify-center rounded-md transition-colors hover:bg-black/10 dark:hover:bg-white/10 md:h-6 md:w-6"
              :title="$t('feedRow.edit')" :aria-label="$t('feedRow.edit')" @click.stop="emit('edit', feed)">
        <i class="ph ph-pencil-simple"></i>
      </button>
      <button type="button" class="flex h-8 w-8 items-center justify-center rounded-md transition-colors hover:bg-black/10 dark:hover:bg-white/10 md:h-6 md:w-6"
              :title="$t('feedRow.delete')" :aria-label="$t('feedRow.delete')" @click.stop="emit('remove', feed)">
        <i class="ph ph-trash"></i>
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  feed: { type: Object, required: true },
  active: { type: Boolean, default: false },
  selecting: { type: Boolean, default: false },
  dragDisabled: { type: Boolean, default: false },
  checked: { type: Boolean, default: false },
  dragging: { type: Boolean, default: false },
  dropIndicator: { type: String, default: '' },
})

const emit = defineEmits(['select', 'toggle-select', 'edit', 'remove', 'dragstart', 'dragend', 'dragover-row', 'drop-row'])

const displayName = computed(() => props.feed.display_title || props.feed.title || props.feed.url)

const rowClass = computed(() => [
  'group relative flex h-9 cursor-pointer items-center gap-2 rounded-lg pl-3 pr-2 text-[13px] transition-colors md:h-8',
  props.active
    ? 'bg-brand-50 font-medium text-brand-700 dark:bg-brand-500/10 dark:text-brand-200'
    : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900 dark:text-neutral-300 dark:hover:bg-neutral-800/70 dark:hover:text-neutral-100',
  props.dropIndicator === 'top' ? 'drop-indicator-top' : '',
  props.dropIndicator === 'bottom' ? 'drop-indicator-bottom' : '',
  props.dragging ? 'dragging' : '',
].join(' '))

const badgeClass = computed(() => [
  'sidebar-badge',
  props.active ? 'sidebar-badge-active' : 'sidebar-badge-idle',
].join(' '))

const onClick = () => {
  if (props.selecting) {
    emit('toggle-select', props.feed.id)
  } else {
    emit('select', props.feed.id)
  }
}

const onDragOver = event => {
  const rect = event.currentTarget.getBoundingClientRect()
  const position = event.clientY - rect.top < rect.height / 2 ? 'top' : 'bottom'
  emit('dragover-row', { id: props.feed.id, position })
}
</script>
