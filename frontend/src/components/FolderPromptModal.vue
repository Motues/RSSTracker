<template>
  <BaseModal :open="open" :title="title || $t('folderModal.createTitle')" size="sm" @close="emit('close')">
    <input v-model="name" type="text" :placeholder="placeholder || $t('folderModal.placeholder')" autofocus
           class="w-full px-3 py-2 text-sm rounded-md border border-gray-300 dark:border-neutral-700
                  bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100
                  focus:outline-none focus:ring-2 focus:ring-brand-500"
           @keyup.enter="submit">

    <template #footer>
      <button class="px-4 py-2 text-sm rounded text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
              @click="emit('close')">
        {{ $t('common.cancel') }}
      </button>
      <button class="px-4 py-2 text-sm rounded bg-brand-500 text-white hover:bg-brand-600 disabled:opacity-50"
              :disabled="loading || !name.trim()" @click="submit">
        {{ $t('common.confirm') }}
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  initial: { type: String, default: '' },
  placeholder: { type: String, default: '' },
  loading: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'submit'])

const name = ref('')

watch(
  () => props.open,
  value => {
    if (value) name.value = props.initial || ''
  }
)

const submit = () => {
  const value = name.value.trim()
  if (!value || props.loading) return
  emit('submit', value)
}
</script>
