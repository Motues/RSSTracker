import { reactive } from 'vue'
import { t } from '../i18n'

// 全局单例：Toast 队列 + 确认弹窗
export const toastState = reactive({
  toasts: [],
  confirm: null,
})

let seed = 0

function push(message, type, duration, action = null) {
  const id = ++seed
  toastState.toasts.push({ id, message: String(message), type, action })
  if (duration > 0) {
    setTimeout(() => dismiss(id), duration)
  }
  return id
}

export function dismiss(id) {
  const index = toastState.toasts.findIndex(t => t.id === id)
  if (index >= 0) toastState.toasts.splice(index, 1)
}

export function dismissAll() {
  toastState.toasts.splice(0, toastState.toasts.length)
}

// 用 Promise 风格的确认框替代原生 confirm
export function confirmDialog(options = {}) {
  return new Promise(resolve => {
    toastState.confirm = {
      title: options.title || t('common.confirmTitle'),
      message: options.message || '',
      confirmText: options.confirmText || t('common.confirm'),
      cancelText: options.cancelText || t('common.cancel'),
      danger: !!options.danger,
      resolve,
    }
  })
}

export function resolveConfirm(value) {
  const current = toastState.confirm
  toastState.confirm = null
  if (current) current.resolve(value)
}

export function useToast() {
  return {
    success: (message, duration = 3000) => push(message, 'success', duration),
    error: (message, duration = 5000) => push(message, 'error', duration),
    info: (message, duration = 3000) => push(message, 'info', duration),
    warn: (message, duration = 4000) => push(message, 'warn', duration),
    action: (message, options = {}) => push(
      message,
      options.type || 'info',
      options.duration ?? 6000,
      options.label ? { label: options.label, onClick: options.onClick } : null,
    ),
    dismiss,
    dismissAll,
    confirm: confirmDialog,
    state: toastState,
  }
}
