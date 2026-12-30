// 焦点管理工具：供弹窗与确认框复用
export const FOCUSABLE_SELECTOR = [
  'a[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
].join(',')

export const getFocusableElements = container => {
  if (!container) return []
  return Array.from(container.querySelectorAll(FOCUSABLE_SELECTOR)).filter(el => {
    if (el.hasAttribute('disabled')) return false
    if (el.getAttribute('aria-hidden') === 'true') return false
    if (el.hidden) return false
    const tabindex = el.getAttribute('tabindex')
    return tabindex === null || Number(tabindex) >= 0
  })
}

export const focusInitialElement = container => {
  if (!container) return null
  const auto = container.querySelector('[autofocus]')
  const target = (auto && !auto.hasAttribute('disabled') ? auto : null) || getFocusableElements(container)[0] || container
  if (target && typeof target.focus === 'function') target.focus()
  return target
}

// 处理 Tab / Shift+Tab 循环；返回是否已处理并阻止默认行为
export const trapTabKey = (event, container) => {
  if (event.key !== 'Tab' || !container) return false
  const focusable = getFocusableElements(container)
  if (!focusable.length) {
    event.preventDefault()
    container.focus?.()
    return true
  }
  const first = focusable[0]
  const last = focusable[focusable.length - 1]
  const active = document.activeElement
  const inside = container.contains(active)
  if (event.shiftKey) {
    if (!inside || active === first) {
      event.preventDefault()
      last.focus()
      return true
    }
  } else if (!inside || active === last) {
    event.preventDefault()
    first.focus()
    return true
  }
  return false
}
