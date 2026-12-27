<template>
  <Transition name="modal">
    <div v-if="open" class="fixed inset-0 z-[70] flex items-center justify-center bg-gray-950/50 p-3 backdrop-blur-[2px] sm:p-4"
         @click.self="emit('close')">
      <div :class="['modal-panel flex max-h-[90vh] w-full flex-col overflow-hidden rounded-2xl border border-white/60 bg-white shadow-2xl shadow-black/20 dark:border-neutral-800 dark:bg-neutral-900', widthClass]"
           role="dialog" aria-modal="true" :aria-label="title">
        <div class="flex shrink-0 items-center justify-between gap-3 border-b border-gray-200/80 px-5 py-4 dark:border-neutral-800 sm:px-6">
          <div class="flex min-w-0 items-center gap-3">
            <div v-if="$slots.icon" class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-brand-600 ring-1 ring-inset ring-brand-100 dark:bg-brand-500/10 dark:text-brand-300 dark:ring-brand-500/20">
              <slot name="icon" />
            </div>
            <div class="min-w-0">
              <h3 class="truncate text-base font-semibold text-gray-900 dark:text-neutral-50">{{ title }}</h3>
              <p v-if="subtitle" class="mt-0.5 truncate text-xs text-gray-400 dark:text-neutral-500">{{ subtitle }}</p>
            </div>
          </div>
          <button type="button" class="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/50 dark:hover:bg-neutral-800 dark:hover:text-neutral-200"
                  :title="$t('common.close')" :aria-label="$t('common.close')" @click="emit('close')">
            <i class="ph ph-x text-lg"></i>
          </button>
        </div>

        <div class="min-h-0 flex-1 overflow-y-auto p-5 sm:p-6">
          <slot />
        </div>

        <div v-if="$slots.footer" class="flex shrink-0 flex-wrap items-center justify-end gap-2 border-t border-gray-200/80 bg-gray-50/70 px-5 py-3.5 dark:border-neutral-800 dark:bg-neutral-950/40 sm:px-6">
          <slot name="footer" />
        </div>
      </div>
    </div>
  </Transition>
</template>

<script setup>
import { computed, onUnmounted, watch } from 'vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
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

<style scoped>
.modal-enter-active,
.modal-leave-active {
  transition: opacity 0.18s ease;
}

.modal-enter-active .modal-panel,
.modal-leave-active .modal-panel {
  transition: transform 0.18s ease, opacity 0.18s ease;
}

.modal-enter-from,
.modal-leave-to {
  opacity: 0;
}

.modal-enter-from .modal-panel,
.modal-leave-to .modal-panel {
  opacity: 0;
  transform: translateY(8px) scale(0.98);
}
</style>
