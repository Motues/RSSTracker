<template>
  <div ref="rootRef" :class="rootClass">
    <button
      ref="triggerRef"
      type="button"
      :class="triggerClass"
      :disabled="disabled"
      :title="title || undefined"
      aria-haspopup="listbox"
      :aria-expanded="open"
      :aria-controls="menuId"
      :aria-activedescendant="open ? optionId(activeIndex) : undefined"
      @click="toggle"
      @keydown="onTriggerKeydown"
    >
      <i v-if="selectedOption?.icon" :class="['ph', selectedOption.icon, 'shrink-0']"></i>
      <span class="min-w-0 truncate" :class="{ 'text-gray-400 dark:text-neutral-500': !selectedOption }">
        {{ selectedOption ? selectedOption.label : (placeholder || $t('common.selectPlaceholder')) }}
      </span>
      <i :class="['ph ph-caret-down shrink-0 text-[10px] opacity-70 transition-transform duration-150',
                  open ? 'rotate-180' : '']"></i>
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        :id="menuId"
        ref="menuRef"
        role="listbox"
        :aria-label="title || placeholder || $t('common.selectPlaceholder')"
        :style="menuStyle"
        class="fixed z-[85] max-h-60 overflow-y-auto rounded-md border border-gray-200 bg-white py-1 shadow-xl
               ring-1 ring-black/5 dark:border-neutral-800 dark:bg-neutral-900 dark:ring-white/10"
        @mousedown.prevent
      >
        <button
          v-for="(option, index) in options"
          :id="optionId(index)"
          :key="String(option.value) + '-' + index"
          type="button"
          role="option"
          :aria-selected="isSelected(option)"
          :data-value="String(option.value)"
          :class="optionClass(option, index)"
          @click="choose(option)"
          @mouseenter="activeIndex = index"
        >
          <i v-if="option.icon" :class="['ph', option.icon, 'shrink-0']"></i>
          <span class="min-w-0 flex-1 truncate text-left">{{ option.label }}</span>
          <i v-if="isSelected(option)" class="ph ph-check shrink-0 text-brand-600 dark:text-brand-300"></i>
        </button>
        <div v-if="!options.length" class="px-3 py-2 text-xs text-gray-400 dark:text-neutral-500">{{ $t('common.noOptions') }}</div>
      </div>
    </Teleport>
  </div>
</template>

<script>
// 模块作用域计数器：同一模块的所有实例共享，保证每个下拉的 id 唯一
let dropdownUid = 0
</script>

<script setup>
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'

const props = defineProps({
  modelValue: { type: [String, Number, Boolean], default: '' },
  // [{ value, label, icon? }]
  options: { type: Array, default: () => [] },
  placeholder: { type: String, default: '' },
  disabled: { type: Boolean, default: false },
  title: { type: String, default: '' },
  size: { type: String, default: 'sm' }, // xs | sm | md
  block: { type: Boolean, default: false },
  align: { type: String, default: 'left' }, // left | right
  menuMinWidth: { type: Number, default: 0 },
})

const emit = defineEmits(['update:modelValue', 'change'])

const rootRef = ref(null)
const triggerRef = ref(null)
const menuRef = ref(null)
const open = ref(false)
const activeIndex = ref(-1)
const menuId = `base-dropdown-${++dropdownUid}`

const sameValue = (a, b) => a === b || String(a) === String(b)

const selectedOption = computed(() =>
  props.options.find(option => sameValue(option.value, props.modelValue)) || null
)

const selectedIndex = computed(() =>
  props.options.findIndex(option => sameValue(option.value, props.modelValue))
)

const isSelected = option => sameValue(option.value, props.modelValue)

const rootClass = computed(() => [
  'relative inline-flex max-w-full align-middle',
  props.block ? 'w-full' : '',
])

const sizeClass = computed(() => ({
  xs: 'h-8 px-2 text-xs',
  sm: 'px-3 py-2 text-sm',
  md: 'px-3.5 py-2.5 text-sm',
}[props.size] || 'px-3 py-2 text-sm'))

const optionSizeClass = computed(() => ({
  xs: 'text-xs',
  sm: 'text-sm',
  md: 'text-sm',
}[props.size] || 'text-sm'))

const triggerClass = computed(() => [
  'flex w-full items-center justify-between gap-1.5 rounded-md border bg-white text-left transition-colors',
  'border-gray-300 text-gray-700 hover:bg-gray-50',
  'dark:border-neutral-700 dark:bg-neutral-950 dark:text-neutral-200 dark:hover:bg-neutral-800/60',
  'focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-500',
  'disabled:cursor-not-allowed disabled:opacity-50',
  sizeClass.value,
])

const optionClass = (option, index) => [
  'flex w-full items-center gap-2 px-3 py-1.5 transition-colors',
  optionSizeClass.value,
  isSelected(option)
    ? 'bg-brand-50 text-brand-700 dark:bg-brand-900/30 dark:text-brand-200'
    : 'text-gray-700 dark:text-neutral-200',
  index === activeIndex.value
    ? (isSelected(option)
      ? 'bg-brand-100 dark:bg-brand-900/50'
      : 'bg-gray-100 dark:bg-neutral-800/70')
    : '',
]

// 菜单用 fixed 定位并 Teleport 到 body，避免被 header / 侧边栏的滚动容器裁切
const placement = reactive({ top: 0, left: 0, minWidth: 0 })

const menuStyle = computed(() => ({
  top: `${placement.top}px`,
  left: `${placement.left}px`,
  minWidth: `${placement.minWidth}px`,
  maxWidth: 'min(20rem, calc(100vw - 1rem))',
}))

const optionId = index => `${menuId}-option-${index}`

const updatePosition = () => {
  const trigger = triggerRef.value
  if (!trigger || !open.value) return

  const rect = trigger.getBoundingClientRect()
  const menu = menuRef.value
  const menuWidth = Math.max(menu?.offsetWidth || 0, rect.width, props.menuMinWidth)
  const menuHeight = menu?.offsetHeight || 0
  const gap = 4
  const viewportW = window.innerWidth
  const viewportH = window.innerHeight

  let top = rect.bottom + gap
  if (menuHeight && rect.bottom + gap + menuHeight > viewportH - 8 && rect.top - gap - menuHeight > 8) {
    top = rect.top - gap - menuHeight
  }

  let left = props.align === 'right' ? rect.right - menuWidth : rect.left
  left = Math.min(Math.max(8, left), Math.max(8, viewportW - menuWidth - 8))

  placement.top = Math.round(top)
  placement.left = Math.round(left)
  placement.minWidth = Math.round(Math.max(rect.width, props.menuMinWidth))
}

const scrollActiveIntoView = () => {
  const menu = menuRef.value
  if (!menu) return
  const active = menu.querySelectorAll('[role="option"]')[activeIndex.value]
  if (active) active.scrollIntoView({ block: 'nearest' })
}

const removeGlobalListeners = () => {
  document.removeEventListener('pointerdown', onPointerDown, true)
  window.removeEventListener('scroll', updatePosition, true)
  window.removeEventListener('resize', updatePosition)
}

const closeMenu = (refocus = false) => {
  if (!open.value) return
  open.value = false
  activeIndex.value = -1
  removeGlobalListeners()
  if (refocus) nextTick(() => triggerRef.value?.focus())
}

const onPointerDown = event => {
  const target = event.target
  if (rootRef.value?.contains(target) || menuRef.value?.contains(target)) return
  closeMenu()
}

const openMenu = async () => {
  if (props.disabled || open.value) return

  open.value = true
  activeIndex.value = selectedIndex.value >= 0 ? selectedIndex.value : 0
  await nextTick()
  if (!open.value) return

  updatePosition()
  // 菜单渲染后才能量出真实高度/宽度，再校正一次位置
  await nextTick()
  updatePosition()
  scrollActiveIntoView()

  document.addEventListener('pointerdown', onPointerDown, true)
  window.addEventListener('scroll', updatePosition, true)
  window.addEventListener('resize', updatePosition)
}

const toggle = () => {
  if (props.disabled) return
  if (open.value) closeMenu()
  else openMenu()
}

const choose = option => {
  if (!isSelected(option)) {
    emit('update:modelValue', option.value)
    emit('change', option.value)
  }
  closeMenu(true)
}

const moveActive = delta => {
  const total = props.options.length
  if (!total) return
  activeIndex.value = (activeIndex.value + delta + total) % total
  nextTick(scrollActiveIntoView)
}

const onTriggerKeydown = event => {
  if (props.disabled) return

  switch (event.key) {
    case 'ArrowDown':
    case 'ArrowUp':
      event.preventDefault()
      if (!open.value) openMenu()
      else moveActive(event.key === 'ArrowDown' ? 1 : -1)
      break
    case 'Home':
      if (!open.value) return
      event.preventDefault()
      activeIndex.value = 0
      nextTick(scrollActiveIntoView)
      break
    case 'End':
      if (!open.value) return
      event.preventDefault()
      activeIndex.value = Math.max(0, props.options.length - 1)
      nextTick(scrollActiveIntoView)
      break
    case 'Enter':
    case ' ':
      if (!open.value) return
      event.preventDefault()
      if (props.options[activeIndex.value]) choose(props.options[activeIndex.value])
      break
    case 'Escape':
      if (!open.value) return
      event.preventDefault()
      // 下拉菜单在弹窗内时，Esc 只关闭菜单，不要连带关闭弹窗
      event.stopPropagation()
      closeMenu(true)
      break
    case 'Tab':
      if (open.value) closeMenu()
      break
    default:
      break
  }
}

watch(() => props.disabled, value => {
  if (value) closeMenu()
})

watch(() => props.options.length, total => {
  if (activeIndex.value >= total) activeIndex.value = Math.max(0, total - 1)
})

onBeforeUnmount(removeGlobalListeners)
</script>
