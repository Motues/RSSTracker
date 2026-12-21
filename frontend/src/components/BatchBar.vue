<template>
  <div class="border-t border-gray-200 dark:border-neutral-800 bg-white dark:bg-neutral-900 p-2 space-y-2">
    <div class="flex items-center justify-between text-xs text-gray-600 dark:text-neutral-300">
      <span>已选 {{ selectedCount }} 个订阅</span>
      <div class="flex items-center gap-2">
        <button class="hover:text-blue-600" @click="emit('select-all')">{{ allSelected ? '取消全选' : '全选' }}</button>
        <button class="hover:text-blue-600" @click="emit('clear')">退出多选</button>
      </div>
    </div>

    <div class="grid grid-cols-2 gap-2">
      <button :disabled="!selectedCount" :class="actionClass('green')" @click="emit('action', { action: 'mark_read' })">
        <i class="ph ph-check-square-offset mr-1"></i>全部已读
      </button>
      <button :disabled="!selectedCount" :class="actionClass('blue')" @click="emit('action', { action: 'refresh' })">
        <i class="ph ph-arrows-clockwise mr-1"></i>立即刷新
      </button>
    </div>

    <div class="flex items-center gap-2">
      <BaseDropdown class="flex-1 min-w-0"
                    :model-value="''"
                    :options="moveOptions"
                    placeholder="移动到分组…"
                    :disabled="!selectedCount"
                    size="xs"
                    title="移动到分组"
                    @update:modelValue="onMove" />
      <button :disabled="!selectedCount" :class="actionClass('red')" @click="emit('action', { action: 'delete' })">
        <i class="ph ph-trash mr-1"></i>删除
      </button>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import BaseDropdown from './BaseDropdown.vue'

const props = defineProps({
  selectedCount: { type: Number, default: 0 },
  allSelected: { type: Boolean, default: false },
  folders: { type: Array, default: () => [] },
})

const emit = defineEmits(['select-all', 'clear', 'action'])

const moveOptions = computed(() => [
  { value: 'none', label: '未分组' },
  ...props.folders.map(folder => ({ value: String(folder.id), label: folder.name })),
])

const actionClass = color => {
  const palette = {
    green: 'border-green-300 text-green-700 hover:bg-green-50 dark:border-green-700 dark:text-green-300 dark:hover:bg-green-900/30',
    blue: 'border-blue-300 text-blue-700 hover:bg-blue-50 dark:border-blue-700 dark:text-blue-300 dark:hover:bg-blue-900/30',
    red: 'border-red-300 text-red-600 hover:bg-red-50 dark:border-red-700 dark:text-red-300 dark:hover:bg-red-900/30',
  }
  return `flex items-center justify-center text-xs px-2 py-1.5 rounded border transition disabled:opacity-40 ${palette[color]}`
}

const onMove = value => {
  if (!value) return
  emit('action', { action: 'move', move_to: value })
}
</script>
