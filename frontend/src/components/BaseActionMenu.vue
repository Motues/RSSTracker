<template>
  <div ref="rootRef" class="inline-flex">
    <button
      ref="triggerRef"
      type="button"
      :title="effectiveLabel"
      :aria-label="effectiveLabel"
      aria-haspopup="menu"
      :aria-expanded="open"
      class="inline-flex h-7 w-7 items-center justify-center rounded-lg text-gray-500 transition-colors hover:bg-gray-200/80 hover:text-gray-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 dark:text-neutral-400 dark:hover:bg-neutral-800 dark:hover:text-neutral-100"
      @click="toggle"
      @keydown="onTriggerKeydown"
    >
      <i :class="['ph', icon]"></i>
    </button>

    <Teleport to="body">
      <Transition name="action-menu">
        <div
          v-if="open"
          ref="menuRef"
          role="menu"
          :aria-label="effectiveLabel"
          :style="menuStyle"
          class="fixed z-[85] rounded-xl border border-gray-200 bg-white p-1 shadow-xl shadow-black/10 ring-1 ring-black/5 dark:border-neutral-800 dark:bg-neutral-900 dark:ring-white/10"
          @mousedown.prevent
        >
          <button
            v-for="(item, index) in items"
            :key="item.key"
            type="button"
            role="menuitem"
            :disabled="item.disabled"
            :class="itemClass(item, index)"
            @click="choose(item)"
            @mouseenter="!item.disabled && (activeIndex = index)"
          >
            <i v-if="item.icon" :class="['ph', item.icon, 'shrink-0 text-sm']"></i>
            <span class="min-w-0 flex-1 truncate text-left">{{ item.label }}</span>
          </button>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, reactive, ref } from 'vue'
import { t } from '../i18n'

const props = defineProps({
  label: { type: String, default: '' },
  icon: { type: String, default: 'ph-dots-three' },
  items: { type: Array, default: () => [] },
  align: { type: String, default: 'right' },
  menuWidth: { type: Number, default: 176 },
})

const emit = defineEmits(['select'])

const effectiveLabel = computed(() => props.label || t('common.moreActions'))

const rootRef = ref(null)
const triggerRef = ref(null)
const menuRef = ref(null)
const open = ref(false)
const activeIndex = ref(-1)
const placement = reactive({ top: 0, left: 0, width: 176 })

const menuStyle = computed(() => ({
  top: `${placement.top}px`,
  left: `${placement.left}px`,
  width: `${placement.width}px`,
}))

const updatePosition = () => {
  const trigger = triggerRef.value
  if (!trigger || !open.value) return
  const rect = trigger.getBoundingClientRect()
  const width = Math.min(props.menuWidth, window.innerWidth - 16)
  const menuHeight = menuRef.value?.offsetHeight || 0
  const gap = 6
  let top = rect.bottom + gap
  if (menuHeight && top + menuHeight > window.innerHeight - 8 && rect.top - gap - menuHeight > 8) {
    top = rect.top - gap - menuHeight
  }
  let left = props.align === 'right' ? rect.right - width : rect.left
  left = Math.min(Math.max(8, left), Math.max(8, window.innerWidth - width - 8))
  placement.top = Math.round(top)
  placement.left = Math.round(left)
  placement.width = Math.round(width)
}

const removeListeners = () => {
  document.removeEventListener('pointerdown', onPointerDown, true)
  window.removeEventListener('keydown', onWindowKeydown, true)
  window.removeEventListener('scroll', updatePosition, true)
  window.removeEventListener('resize', updatePosition)
}

const closeMenu = (refocus = false) => {
  if (!open.value) return
  open.value = false
  activeIndex.value = -1
  removeListeners()
  if (refocus) nextTick(() => triggerRef.value?.focus())
}

const onPointerDown = event => {
  const target = event.target
  if (rootRef.value?.contains(target) || menuRef.value?.contains(target)) return
  closeMenu()
}

const onWindowKeydown = event => {
  if (!open.value || event.key !== 'Escape') return
  event.preventDefault()
  event.stopPropagation()
  closeMenu(true)
}

const openMenu = async (index = -1) => {
  if (open.value) return
  open.value = true
  activeIndex.value = index
  await nextTick()
  if (!open.value) return
  updatePosition()
  await nextTick()
  if (!open.value) return
  updatePosition()
  document.addEventListener('pointerdown', onPointerDown, true)
  window.addEventListener('keydown', onWindowKeydown, true)
  window.addEventListener('scroll', updatePosition, true)
  window.addEventListener('resize', updatePosition)
}

const toggle = () => {
  if (open.value) closeMenu(true)
  else openMenu()
}

const moveActive = delta => {
  const total = props.items.length
  if (!total) return
  let index = activeIndex.value
  for (let step = 0; step < total; step++) {
    index = (index + delta + total) % total
    if (!props.items[index].disabled) {
      activeIndex.value = index
      return
    }
  }
}

const onTriggerKeydown = event => {
  if (event.key === 'Escape' && open.value) {
    event.preventDefault()
    event.stopPropagation()
    closeMenu(true)
    return
  }
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    if (!open.value) {
      openMenu(event.key === 'ArrowDown' ? 0 : props.items.length - 1)
    } else {
      moveActive(event.key === 'ArrowDown' ? 1 : -1)
    }
    return
  }
  if (!open.value) return
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    const item = props.items[activeIndex.value]
    if (item && !item.disabled) choose(item)
    else closeMenu(true)
  } else if (event.key === 'Tab') {
    closeMenu()
  }
}

const itemClass = (item, index) => [
  'flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/60 disabled:cursor-not-allowed disabled:opacity-40',
  item.danger
    ? 'text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-500/10'
    : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900 dark:text-neutral-300 dark:hover:bg-neutral-800 dark:hover:text-neutral-100',
  index === activeIndex.value ? (item.danger ? 'bg-red-50 dark:bg-red-500/10' : 'bg-gray-100 dark:bg-neutral-800') : '',
]

const choose = item => {
  if (item.disabled) return
  closeMenu(true)
  emit('select', item.key)
}

onBeforeUnmount(removeListeners)
</script>

<style scoped>
.action-menu-enter-active,
.action-menu-leave-active {
  transition: opacity 0.12s ease, transform 0.12s ease;
}

.action-menu-enter-from,
.action-menu-leave-to {
  opacity: 0;
  transform: translateY(-4px) scale(0.98);
}
</style>
