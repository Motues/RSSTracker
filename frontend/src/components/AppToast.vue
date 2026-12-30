<template>
  <div class="fixed top-3 right-3 z-[80] flex flex-col items-end gap-2 pointer-events-none" aria-live="polite">
    <div v-for="t in state.toasts" :key="t.id"
         :class="['toast-in pointer-events-auto flex items-start gap-2 max-w-sm min-w-[200px] px-3 py-2 rounded-lg shadow-lg text-sm', toastClass(t.type)]">
      <i :class="['mt-0.5 shrink-0', iconClass(t.type)]"></i>
      <span class="flex-1 break-words">{{ t.message }}</span>
      <button v-if="t.action" type="button" class="shrink-0 rounded-md bg-white/20 px-2 py-0.5 text-xs font-medium transition-colors hover:bg-white/30"
              @click="runAction(t)">
        {{ t.action.label }}
      </button>
      <button class="opacity-70 hover:opacity-100 shrink-0" :title="$t('common.close')" :aria-label="$t('common.close')" @click="dismiss(t.id)">
        <i class="ph ph-x"></i>
      </button>
    </div>
  </div>

  <div v-if="state.confirm" class="fixed inset-0 z-[90] bg-black/50 flex items-center justify-center p-4"
       @click.self="resolveConfirm(false)">
    <div ref="confirmPanel" tabindex="-1" role="alertdialog" aria-modal="true"
         aria-labelledby="confirm-dialog-title" :aria-describedby="state.confirm.message ? 'confirm-dialog-message' : undefined"
         class="w-full max-w-sm rounded-lg shadow-xl bg-white dark:bg-neutral-900 p-5 focus:outline-none">
      <h3 id="confirm-dialog-title" class="text-base font-bold mb-2 text-gray-800 dark:text-neutral-100">{{ state.confirm.title }}</h3>
      <p v-if="state.confirm.message" id="confirm-dialog-message" class="text-sm text-gray-600 dark:text-neutral-300 whitespace-pre-line mb-5">{{ state.confirm.message }}</p>
      <div class="flex justify-end gap-2">
        <button ref="cancelButton" type="button" class="px-4 py-2 text-sm rounded text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
                @click="resolveConfirm(false)">
          {{ state.confirm.cancelText }}
        </button>
        <button ref="confirmButton" type="button" :class="['px-4 py-2 text-sm rounded text-white', state.confirm.danger ? 'bg-red-600 hover:bg-red-700' : 'bg-brand-500 hover:bg-brand-600']"
                @click="resolveConfirm(true)">
          {{ state.confirm.confirmText }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { toastState as state, dismiss, resolveConfirm } from '../composables/useToast'
import { trapTabKey } from '../utils/focus'

const confirmPanel = ref(null)
const cancelButton = ref(null)
const confirmButton = ref(null)
let previousFocus = null
let confirmActive = false

const runAction = t => {
  const action = t.action
  dismiss(t.id)
  if (action && typeof action.onClick === 'function') {
    Promise.resolve(action.onClick()).catch(() => {})
  }
}

const onConfirmKeydown = event => {
  if (!state.confirm) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    resolveConfirm(false)
    return
  }
  if (event.key === 'Tab' && trapTabKey(event, confirmPanel.value)) {
    event.stopPropagation()
  }
}

const activateConfirm = async () => {
  if (!confirmActive) {
    confirmActive = true
    previousFocus = document.activeElement
    window.addEventListener('keydown', onConfirmKeydown, true)
  }
  await nextTick()
  if (!state.confirm) return
  // 默认聚焦「取消」，避免误触危险操作
  const target = cancelButton.value || confirmButton.value || confirmPanel.value
  if (target && typeof target.focus === 'function') target.focus()
}

const deactivateConfirm = () => {
  if (!confirmActive) return
  confirmActive = false
  window.removeEventListener('keydown', onConfirmKeydown, true)
  const target = previousFocus
  previousFocus = null
  if (target && typeof target.focus === 'function') {
    nextTick(() => {
      if (document.contains(target)) target.focus()
    })
  }
}

watch(() => state.confirm, value => {
  if (value) activateConfirm()
  else deactivateConfirm()
}, { immediate: true })

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onConfirmKeydown, true)
})

const toastClass = type => ({
  success: 'bg-green-600 text-white',
  error: 'bg-red-600 text-white',
  warn: 'bg-amber-500 text-white',
  info: 'bg-gray-800 text-white dark:bg-neutral-800',
}[type] || 'bg-gray-800 text-white dark:bg-neutral-800')

const iconClass = type => ({
  success: 'ph ph-check-circle',
  error: 'ph ph-warning-circle',
  warn: 'ph ph-warning',
  info: 'ph ph-info',
}[type] || 'ph ph-info')
</script>

<style scoped>
.toast-in {
  animation: toast-in 0.18s ease-out;
}

@keyframes toast-in {
  from {
    opacity: 0;
    transform: translateY(-6px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
</style>
