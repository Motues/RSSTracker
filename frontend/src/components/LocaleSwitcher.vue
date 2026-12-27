<template>
  <div v-if="variant === 'segmented'" class="inline-flex h-8 items-center rounded-lg bg-gray-100 p-0.5 dark:bg-neutral-950">
    <button
      v-for="item in supportedLocales"
      :key="item.code"
      type="button"
      :class="segmentClass(item.code)"
      :aria-pressed="locale === item.code"
      @click="setLocale(item.code)"
    >
      {{ item.label }}
    </button>
  </div>

  <button
    v-else
    type="button"
    class="inline-flex h-8 w-8 items-center justify-center rounded-md text-gray-500 transition-colors hover:bg-black/5 hover:text-gray-700 dark:text-neutral-300 dark:hover:bg-white/10 dark:hover:text-neutral-100"
    :title="switchTitle"
    :aria-label="switchTitle"
    @click="cycleLocale"
  >
    <i class="ph ph-globe text-xl"></i>
  </button>
</template>

<script setup>
import { computed } from 'vue'
import { useI18n } from '../i18n'

defineProps({
  // toggle：顶栏、登录页等空间有限的位置；segmented：设置面板
  variant: { type: String, default: 'toggle' },
})

const { locale, t, setLocale, cycleLocale, supportedLocales } = useI18n()

const nextLocale = computed(() => {
  const index = supportedLocales.findIndex(item => item.code === locale.value)
  return supportedLocales[(index + 1) % supportedLocales.length]
})

const switchTitle = computed(() => t('common.switchLanguage', { language: nextLocale.value.label }))

const segmentClass = code => [
  'inline-flex h-7 items-center rounded-md px-2.5 text-xs transition-colors',
  locale.value === code
    ? 'bg-white font-medium text-brand-600 shadow-sm dark:bg-neutral-800 dark:text-brand-300'
    : 'text-gray-500 hover:text-gray-700 dark:text-neutral-400 dark:hover:text-neutral-200',
]
</script>
