import { onMounted, onUnmounted } from 'vue'

// Gmail 风格快捷键：j/k 移动、Enter/o 打开、m 已读、s 收藏、g/G 首尾、? 帮助
export function useKeyboard(handlers = {}) {
  const isEditable = target => {
    if (!target) return false
    const tag = target.tagName
    return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
  }

  const onKeydown = event => {
    if (event.defaultPrevented) return
    if (event.metaKey || event.ctrlKey || event.altKey) return
    if (handlers.enabled && !handlers.enabled()) return
    if (isEditable(event.target)) {
      if (event.key === 'Escape' && handlers.onEscape) handlers.onEscape()
      return
    }

    switch (event.key) {
      case 'j':
        event.preventDefault()
        handlers.onNext?.()
        break
      case 'k':
        event.preventDefault()
        handlers.onPrev?.()
        break
      case 'Enter':
      case 'o':
        event.preventDefault()
        handlers.onOpen?.()
        break
      case 'm':
        event.preventDefault()
        handlers.onToggleRead?.()
        break
      case 's':
        event.preventDefault()
        handlers.onStar?.()
        break
      case 'g':
        event.preventDefault()
        handlers.onFirst?.()
        break
      case 'G':
        event.preventDefault()
        handlers.onLast?.()
        break
      case 'r':
        event.preventDefault()
        handlers.onRefresh?.()
        break
      case '/':
        event.preventDefault()
        handlers.onSearch?.()
        break
      case '?':
        event.preventDefault()
        handlers.onHelp?.()
        break
      case 'Escape':
        handlers.onEscape?.()
        break
      default:
        break
    }
  }

  onMounted(() => window.addEventListener('keydown', onKeydown))
  onUnmounted(() => window.removeEventListener('keydown', onKeydown))
}
