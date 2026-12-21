<template>
  <div :draggable="!selecting && !dragDisabled"
       :class="rowClass"
       :data-feed-id="feed.id"
       @click="onClick"
       @dragstart="emit('dragstart', feed.id)"
       @dragend="emit('dragend')"
       @dragover.prevent="onDragOver"
       @drop.prevent="emit('drop-row', feed.id)">
    <input v-if="selecting" type="checkbox" :checked="checked"
           class="shrink-0 accent-blue-600 cursor-pointer"
           @click.stop
           @change="emit('toggle-select', feed.id)">

    <i v-if="feed.is_failed" class="ph ph-warning-circle text-red-500 shrink-0"
       :title="feed.last_error ? ('抓取失败：' + feed.last_error) : '该订阅连续获取失败，请检查链接'"></i>

    <span class="truncate flex-1" :title="feed.url">{{ displayName }}</span>

    <span v-if="feed.unread_count > 0" :class="badgeClass">{{ feed.unread_count }}</span>

    <!-- 桌面端操作区始终占位（invisible），只在 hover 时显示，避免撑高行或让标题宽度跳动；
         移动端没有 hover，编辑/删除按钮常显 -->
    <div v-if="!selecting"
         class="flex items-center shrink-0 md:invisible md:group-hover:visible md:group-focus-within:visible">
      <button class="w-8 h-8 md:w-6 md:h-6 flex items-center justify-center rounded hover:bg-black/10 dark:hover:bg-white/10"
              title="编辑订阅" aria-label="编辑订阅" @click.stop="emit('edit', feed)">
        <i class="ph ph-pencil-simple"></i>
      </button>
      <button class="w-8 h-8 md:w-6 md:h-6 flex items-center justify-center rounded hover:bg-black/10 dark:hover:bg-white/10"
              title="删除订阅" aria-label="删除订阅" @click.stop="emit('remove', feed)">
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
  'group flex items-center gap-2 px-2 h-9 md:h-8 rounded-md cursor-pointer text-sm transition-colors',
  props.active
    ? 'bg-blue-600 text-white'
    : 'hover:bg-gray-200 dark:hover:bg-neutral-800 text-gray-700 dark:text-neutral-200',
  props.dropIndicator === 'top' ? 'drop-indicator-top' : '',
  props.dropIndicator === 'bottom' ? 'drop-indicator-bottom' : '',
  props.dragging ? 'dragging' : '',
].join(' '))

const badgeClass = computed(() => [
  'ml-1 text-xs px-1.5 rounded-full min-w-[1.2rem] text-center shrink-0',
  props.active ? 'bg-white text-blue-600' : 'bg-blue-100 text-blue-600 dark:bg-blue-900 dark:text-blue-200',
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
