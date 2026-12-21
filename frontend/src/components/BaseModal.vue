<template>
  <div v-if="open" class="fixed inset-0 z-[70] bg-black/50 flex items-center justify-center p-4" @click.self="emit('close')">
    <div :class="['w-full rounded-lg shadow-xl bg-white dark:bg-neutral-900 flex flex-col max-h-[90vh]', widthClass]">
      <div class="flex items-center justify-between px-5 py-3 border-b border-gray-200 dark:border-neutral-800 shrink-0">
        <h3 class="font-bold text-gray-800 dark:text-neutral-100">{{ title }}</h3>
        <button class="text-gray-400 hover:text-gray-600 dark:hover:text-neutral-200" title="关闭" @click="emit('close')">
          <i class="ph ph-x text-lg"></i>
        </button>
      </div>

      <div class="p-5 overflow-y-auto">
        <slot />
      </div>

      <div v-if="$slots.footer" class="px-5 py-3 border-t border-gray-200 dark:border-neutral-800 flex justify-end gap-2 shrink-0">
        <slot name="footer" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onUnmounted, watch } from 'vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  size: { type: String, default: 'md' }, // sm | md | lg | xl
})

const emit = defineEmits(['close'])

const widthClass = computed(() => ({
  sm: 'max-w-sm',
  md: 'max-w-md',
  lg: 'max-w-2xl',
  xl: 'max-w-4xl',
}[props.size] || 'max-w-md'))

const onKeydown = event => {
  if (event.key === 'Escape') emit('close')
}

watch(
  () => props.open,
  value => {
    if (value) {
      window.addEventListener('keydown', onKeydown)
    } else {
      window.removeEventListener('keydown', onKeydown)
    }
  },
  { immediate: true }
)

onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>
