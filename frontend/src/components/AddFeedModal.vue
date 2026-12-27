<template>
  <BaseModal :open="open" :title="$t('addFeed.title')" @close="emit('close')">
    <label class="block text-sm text-gray-600 dark:text-neutral-300 mb-2">{{ $t('addFeed.label') }}</label>
    <input v-model="url" type="text" autofocus
           :placeholder="$t('addFeed.placeholder')"
           class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700
                  bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                  focus:outline-none focus:ring-2 focus:ring-brand-500"
           @keyup.enter="submit">

    <p class="mt-2 text-xs text-gray-400 dark:text-neutral-500 leading-relaxed">
      {{ $t('addFeed.hintPrefix') }}<span class="font-mono">/feed.xml</span>{{ $t('addFeed.hintSeparator') }}<span class="font-mono">/rss.xml</span>{{ $t('addFeed.hintSuffix') }}
    </p>

    <div v-if="loading" class="mt-3 flex items-center gap-2 text-sm text-brand-600 dark:text-brand-400">
      <i class="ph ph-spinner animate-spin"></i>
      {{ $t('addFeed.loading') }}
    </div>

    <template #footer>
      <button class="px-4 py-2 text-sm rounded text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
              @click="emit('close')">
        {{ $t('common.cancel') }}
      </button>
      <button class="px-4 py-2 text-sm rounded bg-brand-500 text-white hover:bg-brand-600 disabled:opacity-50
                     flex items-center gap-1"
              :disabled="loading || !url.trim()"
              @click="submit">
        <i v-if="loading" class="ph ph-spinner animate-spin"></i>
        {{ $t('addFeed.submit') }}
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'submit'])

const url = ref('')

watch(
  () => props.open,
  value => {
    if (value) url.value = ''
  }
)

const submit = () => {
  const value = url.value.trim()
  if (!value || props.loading) return
  emit('submit', value)
}
</script>
