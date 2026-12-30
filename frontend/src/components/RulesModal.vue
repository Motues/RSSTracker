<template>
  <BaseModal :open="open" :title="$t('rules.title')" :subtitle="$t('rules.subtitle')" size="xl" @close="emit('close')">
    <template #icon>
      <i class="ph ph-funnel text-lg"></i>
    </template>

    <div class="space-y-4">
      <!-- 编辑表单 -->
      <form class="rounded-2xl border border-brand-200/70 bg-brand-50/30 p-3.5 dark:border-brand-500/20 dark:bg-brand-500/5" @submit.prevent="submit">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h4 class="text-sm font-semibold text-gray-800 dark:text-neutral-100">{{ editingId ? $t('rules.editTitle') : $t('rules.newTitle') }}</h4>
          <button v-if="editingId" type="button" class="text-xs text-gray-500 hover:underline dark:text-neutral-400" @click="resetForm">{{ $t('rules.cancelEdit') }}</button>
        </div>
        <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label class="field-label mb-1.5" for="rule-name">{{ $t('rules.name') }}</label>
            <input id="rule-name" v-model.trim="form.name" type="text" maxlength="80" :placeholder="$t('rules.namePlaceholder')" class="field-input w-full">
          </div>
          <div>
            <label class="field-label mb-1.5">{{ $t('rules.feed') }}</label>
            <BaseDropdown v-model="form.feedValue" :options="feedOptions" size="sm" block :title="$t('rules.feed')" />
          </div>
          <div>
            <label class="field-label mb-1.5" for="rule-keyword">{{ $t('rules.keyword') }}</label>
            <input id="rule-keyword" v-model.trim="form.keyword" type="text" maxlength="200" :placeholder="$t('rules.keywordPlaceholder')" class="field-input w-full">
          </div>
          <div>
            <label class="field-label mb-1.5" for="rule-author">{{ $t('rules.author') }}</label>
            <input id="rule-author" v-model.trim="form.author" type="text" maxlength="100" :placeholder="$t('rules.authorPlaceholder')" class="field-input w-full">
          </div>
        </div>
        <p class="mt-1.5 text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('rules.conditionsHint') }}</p>

        <div class="mt-3 rounded-xl border border-gray-200/80 bg-white p-3 dark:border-neutral-800 dark:bg-neutral-900/60">
          <span class="field-label mb-2 block">{{ $t('rules.actions') }}</span>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-gray-700 dark:text-neutral-200">
            <label class="flex cursor-pointer items-center gap-1.5"><input v-model="form.mark_read" type="checkbox" class="h-4 w-4 accent-brand-600">{{ $t('rules.markRead') }}</label>
            <label class="flex cursor-pointer items-center gap-1.5"><input v-model="form.star" type="checkbox" class="h-4 w-4 accent-brand-600">{{ $t('rules.star') }}</label>
            <label class="flex cursor-pointer items-center gap-1.5"><input v-model="form.ignore" type="checkbox" class="h-4 w-4 accent-brand-600">{{ $t('rules.ignore') }}</label>
          </div>
          <p v-if="form.ignore" class="mt-1.5 text-[11px] leading-relaxed text-amber-600 dark:text-amber-300">{{ $t('rules.ignoreHint') }}</p>
          <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="field-label mb-1.5" for="rule-highlight">{{ $t('rules.highlight') }}</label>
              <input id="rule-highlight" v-model.trim="form.highlight_label" type="text" maxlength="40" :placeholder="$t('rules.highlightPlaceholder')" class="field-input w-full">
            </div>
            <div>
              <label class="field-label mb-1.5">{{ $t('rules.highlightColor') }}</label>
              <BaseDropdown v-model="form.highlight_color" :options="colorOptions" size="sm" block :title="$t('rules.highlightColor')" />
            </div>
          </div>
        </div>
        <div class="mt-3 flex flex-wrap items-center justify-between gap-2">
          <label class="flex cursor-pointer items-center gap-1.5 text-xs text-gray-600 dark:text-neutral-300">
            <input v-model="form.enabled" type="checkbox" class="h-4 w-4 accent-brand-600">{{ $t('rules.enabled') }}
          </label>
          <button type="submit" :disabled="saving || !canSubmit" class="inline-flex h-8 items-center gap-1.5 rounded-lg bg-brand-500 px-3 text-xs font-medium text-white transition-colors hover:bg-brand-600 disabled:cursor-not-allowed disabled:opacity-50">
            <i :class="['ph', saving ? 'ph-spinner animate-spin' : 'ph-check']"></i>{{ editingId ? $t('rules.save') : $t('rules.create') }}
          </button>
        </div>
      </form>

      <!-- 规则列表 -->
      <div class="space-y-2">
        <div class="flex items-center justify-between gap-2">
          <h4 class="text-xs font-semibold tracking-wide text-gray-500 dark:text-neutral-400">{{ $t('rules.listTitle') }}</h4>
          <span class="sidebar-badge sidebar-badge-idle font-normal">{{ rules.length }}</span>
        </div>
        <div v-if="rules.length === 0" class="flex flex-col items-center gap-2 rounded-xl border border-dashed border-gray-200 py-8 text-gray-400 dark:border-neutral-800 dark:text-neutral-500">
          <i class="ph ph-funnel text-2xl"></i>
          <p class="text-xs">{{ $t('rules.empty') }}</p>
        </div>
        <div v-for="rule in rules" :key="rule.id" class="rounded-xl border border-gray-200/80 bg-gray-50/50 p-3 dark:border-neutral-800 dark:bg-neutral-950/30" :class="rule.enabled ? '' : 'opacity-70'">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <p class="flex flex-wrap items-center gap-1.5 text-sm font-medium text-gray-800 dark:text-neutral-100">
                <span class="truncate">{{ rule.name }}</span>
                <span :class="rule.enabled ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300' : 'bg-gray-100 text-gray-500 dark:bg-neutral-800 dark:text-neutral-400'" class="rounded-full px-1.5 py-0.5 text-[10px] font-medium">
                  {{ rule.enabled ? $t('rules.enabledOn') : $t('rules.enabledOff') }}
                </span>
              </p>
              <div class="mt-1 flex flex-wrap gap-1.5 text-[11px] text-gray-500 dark:text-neutral-400">
                <span v-if="rule.feed_id" class="rounded-md bg-white px-1.5 py-0.5 ring-1 ring-inset ring-gray-200/70 dark:bg-neutral-900 dark:ring-neutral-800"><i class="ph ph-rss mr-1"></i>{{ feedTitle(rule.feed_id) }}</span>
                <span v-else class="rounded-md bg-white px-1.5 py-0.5 ring-1 ring-inset ring-gray-200/70 dark:bg-neutral-900 dark:ring-neutral-800"><i class="ph ph-rss mr-1"></i>{{ $t('rules.feedAll') }}</span>
                <span v-if="rule.keyword" class="rounded-md bg-white px-1.5 py-0.5 ring-1 ring-inset ring-gray-200/70 dark:bg-neutral-900 dark:ring-neutral-800">{{ $t('rules.keyword') }}: {{ rule.keyword }}</span>
                <span v-if="rule.author" class="rounded-md bg-white px-1.5 py-0.5 ring-1 ring-inset ring-gray-200/70 dark:bg-neutral-900 dark:ring-neutral-800">{{ $t('rules.author') }}: {{ rule.author }}</span>
              </div>
              <div class="mt-1.5 flex flex-wrap gap-1.5 text-[11px]">
                <span v-if="rule.mark_read" class="rounded-full bg-green-50 px-2 py-0.5 text-green-700 dark:bg-green-500/10 dark:text-green-300">{{ $t('rules.markRead') }}</span>
                <span v-if="rule.star" class="rounded-full bg-amber-50 px-2 py-0.5 text-amber-700 dark:bg-amber-500/10 dark:text-amber-300">{{ $t('rules.star') }}</span>
                <span v-if="rule.ignore" class="rounded-full bg-gray-100 px-2 py-0.5 text-gray-600 dark:bg-neutral-800 dark:text-neutral-300">{{ $t('rules.ignore') }}</span>
                <span v-if="rule.highlight_label" class="rounded-full px-2 py-0.5" :class="highlightClass(rule.highlight_color)">{{ $t('rules.highlight') }}: {{ rule.highlight_label }}</span>
              </div>
            </div>
            <div class="flex flex-wrap items-center gap-1">
              <button type="button" class="icon-action" :title="$t('rules.toggle')" :aria-label="$t('rules.toggle')" @click="emit('toggle', { rule, enabled: !rule.enabled })">
                <i :class="rule.enabled ? 'ph ph-toggle-right text-brand-500' : 'ph ph-toggle-left text-gray-400'" class="text-lg"></i>
              </button>
              <button type="button" class="icon-action" :title="$t('rules.applyExisting')" :aria-label="$t('rules.applyExisting')" :disabled="applyingId === rule.id" @click="emit('apply', rule)">
                <i :class="['ph', applyingId === rule.id ? 'ph-spinner animate-spin' : 'ph-play']"></i>
              </button>
              <button type="button" class="icon-action" :title="$t('common.edit')" :aria-label="$t('common.edit')" @click="edit(rule)"><i class="ph ph-pencil-simple"></i></button>
              <button type="button" class="icon-action hover:!text-red-600" :title="$t('common.delete')" :aria-label="$t('common.delete')" @click="emit('delete', rule)"><i class="ph ph-trash"></i></button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <button type="button" class="rounded px-4 py-2 text-sm text-gray-600 hover:bg-gray-100 dark:text-neutral-300 dark:hover:bg-neutral-800" @click="emit('close')">{{ $t('common.close') }}</button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import BaseDropdown from './BaseDropdown.vue'
import { t } from '../i18n'

const props = defineProps({
  open: { type: Boolean, default: false },
  rules: { type: Array, default: () => [] },
  feeds: { type: Array, default: () => [] },
  saving: { type: Boolean, default: false },
  applyingId: { type: Number, default: 0 },
})

const emit = defineEmits(['close', 'create', 'update', 'delete', 'apply', 'toggle'])

const editingId = ref(0)
const form = reactive({
  name: '',
  enabled: true,
  feedValue: '0',
  keyword: '',
  author: '',
  mark_read: false,
  star: false,
  ignore: false,
  highlight_label: '',
  highlight_color: 'amber',
})

const feedOptions = computed(() => [
  { value: '0', label: t('rules.feedAll') },
  ...props.feeds.map(feed => ({ value: String(feed.id), label: feed.display_title || feed.title || feed.url })),
])

const colorOptions = computed(() => [
  { value: 'amber', label: t('rules.colorAmber') },
  { value: 'red', label: t('rules.colorRed') },
  { value: 'green', label: t('rules.colorGreen') },
  { value: 'blue', label: t('rules.colorBlue') },
  { value: 'purple', label: t('rules.colorPurple') },
])

const canSubmit = computed(() => {
  const hasCondition = form.keyword.trim() || form.author.trim()
  const hasAction = form.mark_read || form.star || form.ignore || form.highlight_label.trim()
  return !!form.name.trim() && !!hasCondition && !!hasAction
})

const resetForm = () => {
  editingId.value = 0
  form.name = ''
  form.enabled = true
  form.feedValue = '0'
  form.keyword = ''
  form.author = ''
  form.mark_read = false
  form.star = false
  form.ignore = false
  form.highlight_label = ''
  form.highlight_color = 'amber'
}

const edit = rule => {
  editingId.value = rule.id
  form.name = rule.name || ''
  form.enabled = !!rule.enabled
  form.feedValue = rule.feed_id ? String(rule.feed_id) : '0'
  form.keyword = rule.keyword || ''
  form.author = rule.author || ''
  form.mark_read = !!rule.mark_read
  form.star = !!rule.star
  form.ignore = !!rule.ignore
  form.highlight_label = rule.highlight_label || ''
  form.highlight_color = rule.highlight_color || 'amber'
}

watch(() => props.open, open => {
  if (open) resetForm()
})

const payload = () => ({
  name: form.name.trim(),
  enabled: form.enabled,
  feed_id: Number(form.feedValue),
  keyword: form.keyword.trim(),
  author: form.author.trim(),
  mark_read: form.mark_read,
  star: form.star,
  ignore: form.ignore,
  highlight_label: form.highlight_label.trim(),
  highlight_color: form.highlight_label.trim() ? form.highlight_color : '',
})

const submit = () => {
  if (!canSubmit.value || props.saving) return
  if (editingId.value) emit('update', { id: editingId.value, payload: payload() })
  else emit('create', payload())
  resetForm()
}

const feedTitle = id => {
  const feed = props.feeds.find(item => item.id === id)
  return feed ? (feed.display_title || feed.title || feed.url) : `#${id}`
}

const highlightPalette = {
  amber: 'bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300',
  red: 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300',
  green: 'bg-green-100 text-green-700 dark:bg-green-500/15 dark:text-green-300',
  blue: 'bg-blue-100 text-blue-700 dark:bg-blue-500/15 dark:text-blue-300',
  purple: 'bg-purple-100 text-purple-700 dark:bg-purple-500/15 dark:text-purple-300',
}
const highlightClass = color => highlightPalette[color] || highlightPalette.amber
</script>

<style scoped>
.field-input {
  height: 2.25rem;
  padding: 0 0.75rem;
  font-size: 0.8125rem;
  border-radius: 0.5rem;
  border: 1px solid rgb(229 231 235);
  background-color: #fff;
  color: rgb(17 24 39);
}
.dark .field-input {
  border-color: rgb(38 38 38);
  background-color: rgb(10 10 10);
  color: rgb(245 245 245);
}
.field-input:focus {
  outline: none;
  border-color: rgb(var(--brand-400));
  box-shadow: 0 0 0 3px rgb(var(--brand-500) / 0.15);
}
.field-label {
  display: block;
  font-size: 0.6875rem;
  font-weight: 500;
  color: rgb(107 114 128);
}
.dark .field-label {
  color: rgb(163 163 163);
}
.icon-action {
  display: inline-flex;
  height: 1.75rem;
  width: 1.75rem;
  align-items: center;
  justify-content: center;
  border-radius: 0.5rem;
  color: rgb(156 163 175);
  transition: background-color 0.15s ease, color 0.15s ease;
}
.icon-action:hover {
  background-color: rgb(0 0 0 / 0.05);
  color: rgb(55 65 81);
}
.dark .icon-action:hover {
  background-color: rgb(255 255 255 / 0.08);
  color: rgb(229 229 229);
}
</style>