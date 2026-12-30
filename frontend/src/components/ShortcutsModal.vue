<template>
  <BaseModal :open="open" :title="$t('shortcuts.title')" :subtitle="$t('shortcuts.subtitle')" @close="emit('close')">
    <template #icon>
      <i class="ph ph-keyboard text-lg"></i>
    </template>

    <div class="space-y-5">
      <section v-for="section in sections" :key="section.title">
        <h4 class="mb-2 text-xs font-semibold tracking-wide text-gray-500 dark:text-neutral-400">{{ section.title }}</h4>
        <ul class="space-y-1">
          <li v-for="item in section.items" :key="item.label"
              class="flex items-center justify-between gap-3 rounded-lg px-2.5 py-2 odd:bg-gray-50/70 dark:odd:bg-neutral-950/30">
            <span class="min-w-0 text-sm text-gray-700 dark:text-neutral-200">{{ item.label }}</span>
            <span class="flex shrink-0 items-center gap-1">
              <template v-for="(key, index) in item.keys" :key="key">
                <span v-if="index > 0" class="px-0.5 text-[11px] text-gray-300 dark:text-neutral-600" aria-hidden="true">/</span>
                <kbd :class="keycapClass">{{ keyLabels[key] }}</kbd>
              </template>
            </span>
          </li>
        </ul>
      </section>
    </div>
  </BaseModal>
</template>

<script setup>
import { computed } from 'vue'
import BaseModal from './BaseModal.vue'
import { t } from '../i18n'

defineProps({
  open: { type: Boolean, default: false },
})

const emit = defineEmits(['close'])

const keyLabels = computed(() => ({
  j: t('shortcuts.key.j'),
  k: t('shortcuts.key.k'),
  g: t('shortcuts.key.g'),
  G: t('shortcuts.key.G'),
  enter: t('shortcuts.key.enter'),
  o: t('shortcuts.key.o'),
  m: t('shortcuts.key.m'),
  s: t('shortcuts.key.s'),
  r: t('shortcuts.key.r'),
  slash: t('shortcuts.key.slash'),
  question: t('shortcuts.key.question'),
  escape: t('shortcuts.key.escape'),
}))

const sections = computed(() => [
  {
    title: t('shortcuts.section.navigation'),
    items: [
      { label: t('shortcuts.keys.next'), keys: ['j'] },
      { label: t('shortcuts.keys.prev'), keys: ['k'] },
      { label: t('shortcuts.keys.first'), keys: ['g'] },
      { label: t('shortcuts.keys.last'), keys: ['G'] },
      { label: t('shortcuts.keys.open'), keys: ['enter', 'o'] },
    ],
  },
  {
    title: t('shortcuts.section.actions'),
    items: [
      { label: t('shortcuts.keys.toggleRead'), keys: ['m'] },
      { label: t('shortcuts.keys.star'), keys: ['s'] },
      { label: t('shortcuts.keys.refresh'), keys: ['r'] },
      { label: t('shortcuts.keys.search'), keys: ['slash'] },
    ],
  },
  {
    title: t('shortcuts.section.help'),
    items: [
      { label: t('shortcuts.keys.help'), keys: ['question'] },
      { label: t('shortcuts.keys.close'), keys: ['escape'] },
    ],
  },
])

const keycapClass = 'inline-flex h-6 min-w-[1.6rem] items-center justify-center rounded-md border border-gray-200 bg-gray-50 px-1.5 font-mono text-[11px] font-medium text-gray-600 shadow-sm dark:border-neutral-700 dark:bg-neutral-800 dark:text-neutral-200'
</script>
