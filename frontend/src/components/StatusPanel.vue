<template>
  <BaseModal :open="open" :title="$t('status.title')" :subtitle="$t('status.subtitle')" size="xl" @close="emit('close')">
    <template #icon>
      <i class="ph ph-activity text-lg"></i>
    </template>

    <div v-if="loading && !data" class="flex flex-col items-center justify-center gap-3 py-12 text-gray-400">
      <i class="ph ph-spinner animate-spin text-2xl"></i>
      <span class="text-sm">{{ $t('status.loading') }}</span>
    </div>

    <div v-else-if="data" class="space-y-4 sm:space-y-5">
      <!-- 概览 -->
      <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6">
        <div v-for="card in summaryCards" :key="card.label" class="rounded-xl border border-gray-200/80 bg-gray-50/60 p-3 dark:border-neutral-800 dark:bg-neutral-950/40">
          <div class="flex items-center justify-between gap-2">
            <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ card.label }}</p>
            <span :class="['flex h-7 w-7 shrink-0 items-center justify-center rounded-lg', card.iconClass]">
              <i :class="['ph', card.icon, 'text-sm']"></i>
            </span>
          </div>
          <p :class="['mt-1.5 text-xl font-bold tabular-nums', card.valueClass]">{{ card.value }}</p>
        </div>
      </div>

      <!-- 保留策略与维护操作 -->
      <div class="rounded-2xl border border-gray-200/80 bg-white p-3.5 dark:border-neutral-800 dark:bg-neutral-900">
        <div class="flex flex-col gap-3 lg:flex-row lg:items-center">
          <div class="flex min-w-0 flex-1 items-start gap-2.5">
            <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300">
              <i class="ph ph-shield-check text-base"></i>
            </div>
            <p class="min-w-0 text-xs leading-relaxed text-gray-600 dark:text-neutral-300">
              <template v-if="data.summary.retention_days > 0">{{ $t('status.retention.autoPrefix') }}{{ retentionScopePrefix }} <b class="font-semibold text-gray-800 dark:text-neutral-100">{{ data.summary.retention_days }}</b> {{ $t('status.retention.daysSuffix') }}</template>
              <template v-else>{{ $t('status.retention.autoPrefix') }}<b class="font-semibold text-gray-800 dark:text-neutral-100">{{ $t('status.retention.offLabel') }}</b>{{ $t('status.retention.offSuffix') }}</template>
              <span class="whitespace-nowrap">{{ $t('status.retention.fetchInterval') }} <b class="font-semibold text-gray-800 dark:text-neutral-100">{{ data.summary.fetch_interval }}</b></span>{{ $t('common.clauseSeparator') }}<span class="whitespace-nowrap">{{ $t('status.retention.concurrency') }} <b class="font-semibold text-gray-800 dark:text-neutral-100">{{ data.summary.concurrency }}</b></span>{{ $t('common.sentenceEnd') }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-2 lg:justify-end">
            <button type="button" :class="secondaryButton" @click="emit('open-settings')"><i class="ph ph-gear"></i>{{ $t('status.buttons.settings') }}</button>
            <button type="button" :class="primaryButton" :disabled="refreshing" @click="emit('refresh-all')">
              <i :class="['ph ph-arrows-clockwise', refreshing ? 'animate-spin' : '']"></i>{{ $t('status.buttons.refreshAll') }}
            </button>
            <button type="button" :class="secondaryButton" :disabled="cleaning" @click="emit('cleanup', { days: data.summary.retention_days, scope: data.summary.retention_scope, vacuum: true })">
              <i :class="['ph', cleaning ? 'ph-spinner animate-spin' : 'ph-broom']"></i>{{ $t('status.buttons.cleanupNow') }}
            </button>
          </div>
        </div>
      </div>

      <!-- 订阅明细 -->
      <div class="space-y-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <h4 class="text-xs font-semibold tracking-wide text-gray-500 dark:text-neutral-400">{{ $t('status.details') }}</h4>
            <span class="sidebar-badge sidebar-badge-idle font-normal">{{ data.feeds.length }}</span>
          </div>
          <div v-if="data.feeds.length > 0" class="flex items-center gap-0.5 rounded-lg bg-gray-100 p-0.5 dark:bg-neutral-950">
            <button v-for="tab in filterTabs" :key="tab.value" type="button" :class="filterClass(tab.value)" :disabled="tab.disabled" @click="filter = tab.value">
              {{ tab.label }}<span class="ml-1 tabular-nums opacity-70">{{ tab.count }}</span>
            </button>
          </div>
        </div>

        <div v-for="feed in visibleFeeds" :key="feed.id"
             :class="['rounded-xl border p-3.5 transition-colors', feed.is_failed ? 'border-red-200/80 bg-red-50/20 dark:border-red-500/20 dark:bg-red-500/[0.03]' : 'border-gray-200/80 bg-gray-50/40 dark:border-neutral-800 dark:bg-neutral-950/30']">
          <div class="flex items-start justify-between gap-3">
            <div class="flex min-w-0 items-start gap-2.5">
              <span class="mt-1.5 flex h-2 w-2 shrink-0 rounded-full" :class="feed.is_failed ? 'bg-red-500' : 'bg-emerald-500'"></span>
              <div class="min-w-0">
                <p class="flex min-w-0 items-center gap-1.5 text-sm font-medium text-gray-800 dark:text-neutral-100">
                  <i v-if="feed.is_failed" class="ph ph-warning-circle shrink-0 text-red-500" :title="feed.last_error || $t('status.failedTooltip')"></i>
                  <span class="truncate">{{ feed.display_title }}</span>
                </p>
                <p class="mt-0.5 truncate font-mono text-[11px] text-gray-400 dark:text-neutral-500" :title="feed.url">{{ feed.url }}</p>
                <p v-if="feed.final_url && feed.final_url !== feed.url" class="mt-0.5 truncate font-mono text-[11px] text-gray-400 dark:text-neutral-500" :title="feed.final_url">
                  {{ $t('status.finalUrl') }}{{ feed.final_url }}
                </p>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1.5">
              <span v-if="feed.fetching" class="inline-flex items-center gap-1 rounded-full bg-brand-50 px-2 py-0.5 text-[11px] font-medium text-brand-600 dark:bg-brand-500/10 dark:text-brand-300">
                <i class="ph ph-spinner animate-spin"></i>{{ $t('status.fetching') }}
              </span>
              <span :class="['inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium', feed.is_failed ? 'bg-red-50 text-red-600 dark:bg-red-500/10 dark:text-red-300' : 'bg-emerald-50 text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300']">
                <span :class="['h-1.5 w-1.5 rounded-full', feed.is_failed ? 'bg-red-500' : 'bg-emerald-500']"></span>
                {{ feed.is_failed ? $t('status.failedCount', { count: feed.fail_count }) : $t('status.normal') }}
              </span>
            </div>
          </div>

          <div class="mt-2.5 flex flex-wrap gap-1.5 text-[11px] text-gray-500 dark:text-neutral-400">
            <span v-if="feed.folder_name" :class="metaChip"><i class="ph ph-folder-simple"></i>{{ feed.folder_name }}</span>
            <span :class="metaChip"><i class="ph ph-clock"></i>{{ (feed.last_fetch || feed.last_fetch_attempt) ? relativeTime(feed.last_fetch || feed.last_fetch_attempt) : $t('status.neverFetched') }}</span>
            <span :class="metaChip"><i class="ph ph-timer"></i>{{ formatDuration(feed.last_duration_ms) }}</span>
            <span v-if="feed.next_fetch_at" :class="metaChip"><i class="ph ph-arrows-clockwise"></i>{{ $t('status.nextFetch', { time: formatDateTime(feed.next_fetch_at) }) }}</span>
            <span :class="metaChip"><i class="ph ph-newspaper"></i>{{ $t('status.articleCount', { count: feed.article_count }) }}</span>
            <span :class="metaChip"><i class="ph ph-envelope"></i>{{ $t('status.unreadCount', { count: feed.unread_count }) }}</span>
            <span v-if="feed.starred_count > 0" :class="metaChip"><i class="ph ph-star"></i>{{ $t('status.starredCount', { count: feed.starred_count }) }}</span>
          </div>

          <p v-if="feed.last_error" class="mt-2.5 flex items-start gap-1.5 rounded-lg border border-red-100 bg-red-50/70 px-2.5 py-2 text-[11px] leading-relaxed text-red-600 dark:border-red-500/20 dark:bg-red-500/5 dark:text-red-300">
            <i class="ph ph-warning mt-0.5 shrink-0"></i>
            <span class="min-w-0 break-all"><span class="font-medium">{{ $t('status.lastError') }}</span>{{ feed.last_error }}</span>
          </p>

          <div v-if="feed.suggested_url" class="mt-2.5 rounded-xl border border-amber-200/80 bg-amber-50/80 p-3 dark:border-amber-500/20 dark:bg-amber-500/5">
            <div class="flex items-start gap-2">
              <i class="ph ph-lightbulb mt-0.5 shrink-0 text-amber-500"></i>
              <div class="min-w-0 flex-1">
                <p class="text-[11px] font-medium text-amber-800 dark:text-amber-200">{{ $t('status.suggestedTitle') }}</p>
                <p class="mt-1 break-all font-mono text-[11px] text-amber-700 dark:text-amber-300">{{ feed.suggested_url }}</p>
                <button type="button" class="mt-2 inline-flex h-7 items-center gap-1 rounded-lg bg-amber-500 px-2.5 text-[11px] font-medium text-white transition-colors hover:bg-amber-600" @click="emit('apply-suggest', feed.id)">
                  <i class="ph ph-arrow-right"></i>{{ $t('status.applySuggestion') }}
                </button>
              </div>
            </div>
          </div>

          <div class="mt-3 flex flex-wrap items-center gap-2 border-t border-gray-200/70 pt-3 dark:border-neutral-800">
            <button type="button" :class="secondaryButton" @click="emit('refresh-feed', feed.id)"><i class="ph ph-arrows-clockwise"></i>{{ $t('status.refreshFeed') }}</button>
            <button type="button" :class="secondaryButton" @click="emit('edit', feed)"><i class="ph ph-pencil-simple"></i>{{ $t('common.edit') }}</button>
            <button type="button" :class="[dangerButton, 'ml-auto']" @click="emit('delete', feed)"><i class="ph ph-trash"></i>{{ $t('common.delete') }}</button>
          </div>
        </div>

        <div v-if="data.feeds.length === 0" class="flex flex-col items-center gap-2 rounded-xl border border-dashed border-gray-200 py-8 text-gray-400 dark:border-neutral-800 dark:text-neutral-500">
          <i class="ph ph-rss text-2xl"></i>
          <p class="text-xs">{{ $t('status.emptyFeeds') }}</p>
        </div>
        <div v-else-if="visibleFeeds.length === 0" class="flex flex-col items-center gap-2 rounded-xl border border-dashed border-gray-200 py-8 text-gray-400 dark:border-neutral-800 dark:text-neutral-500">
          <i class="ph ph-check-circle text-2xl text-emerald-500"></i>
          <p class="text-xs">{{ $t('status.allHealthy') }}</p>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="mr-auto flex min-w-0 flex-1 items-center gap-2 text-[11px] text-gray-400 dark:text-neutral-500">
        <template v-if="refreshing">
          <i class="ph ph-spinner animate-spin text-sm text-brand-500"></i>
          <span>{{ $t('status.refreshing') }}</span>
        </template>
        <template v-else>
          <i class="ph ph-shield-check text-sm text-emerald-500"></i>
          <span class="truncate">{{ $t('status.dataNote') }}</span>
        </template>
      </div>
      <button type="button" :class="primaryButton" @click="emit('close')">{{ $t('common.close') }}</button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import { relativeTime, formatDuration, formatDateTime } from '../utils/format'
import { t } from '../i18n'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  cleaning: { type: Boolean, default: false },
  data: { type: Object, default: null },
})

const emit = defineEmits(['close', 'refresh-all', 'refresh-feed', 'apply-suggest', 'edit', 'delete', 'cleanup', 'open-settings'])

const filter = ref('all')

const retentionScopePrefix = computed(() =>
  props.data?.summary?.retention_scope === 'all' ? t('status.retention.allPrefix') : t('status.retention.readPrefix')
)

const summaryCards = computed(() => {
  const summary = props.data?.summary || {}
  const failed = summary.failed_feeds ?? 0
  return [
    { label: t('status.summary.feeds'), value: summary.feeds ?? 0, icon: 'ph-rss', iconClass: 'bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300', valueClass: 'text-gray-800 dark:text-neutral-100' },
    { label: t('status.summary.folders'), value: summary.folders ?? 0, icon: 'ph-folders', iconClass: 'bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300', valueClass: 'text-gray-800 dark:text-neutral-100' },
    { label: t('status.summary.articles'), value: summary.articles ?? 0, icon: 'ph-newspaper', iconClass: 'bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300', valueClass: 'text-gray-800 dark:text-neutral-100' },
    { label: t('status.summary.unread'), value: summary.unread ?? 0, icon: 'ph-envelope-simple', iconClass: 'bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300', valueClass: 'text-brand-600 dark:text-brand-300' },
    { label: t('status.summary.starred'), value: summary.starred ?? 0, icon: 'ph-star', iconClass: 'bg-amber-50 text-amber-600 dark:bg-amber-500/10 dark:text-amber-300', valueClass: 'text-amber-500 dark:text-amber-300' },
    {
      label: t('status.summary.failed'),
      value: failed,
      icon: 'ph-warning-circle',
      iconClass: failed ? 'bg-red-50 text-red-600 dark:bg-red-500/10 dark:text-red-300' : 'bg-gray-100 text-gray-400 dark:bg-neutral-800 dark:text-neutral-500',
      valueClass: failed ? 'text-red-500' : 'text-gray-400 dark:text-neutral-500',
    },
  ]
})

const failedFeeds = computed(() => (props.data?.feeds || []).filter(feed => feed.is_failed))

const filterTabs = computed(() => [
  { value: 'all', label: t('status.filterAll'), count: props.data?.feeds?.length || 0, disabled: false },
  { value: 'failed', label: t('status.filterFailed'), count: failedFeeds.value.length, disabled: failedFeeds.value.length === 0 },
])

const visibleFeeds = computed(() =>
  filter.value === 'failed' ? failedFeeds.value : (props.data?.feeds || [])
)

watch(() => props.open, open => {
  if (open) filter.value = 'all'
})

watch(() => failedFeeds.value.length, count => {
  if (count === 0 && filter.value === 'failed') filter.value = 'all'
})

const filterClass = value => [
  'h-7 rounded-md px-2.5 text-[11px] font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/50 disabled:cursor-not-allowed disabled:opacity-40',
  filter.value === value
    ? 'bg-white text-gray-800 shadow-sm dark:bg-neutral-800 dark:text-neutral-100'
    : 'text-gray-500 hover:text-gray-700 dark:text-neutral-400 dark:hover:text-neutral-200',
]

const secondaryButton = 'inline-flex h-8 items-center gap-1.5 rounded-lg border border-gray-200 bg-white px-2.5 text-xs font-medium text-gray-600 transition-colors hover:bg-gray-50 hover:text-gray-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/50 disabled:cursor-not-allowed disabled:opacity-50 dark:border-neutral-800 dark:bg-neutral-900 dark:text-neutral-300 dark:hover:bg-neutral-800 dark:hover:text-neutral-100'
const primaryButton = 'inline-flex h-8 items-center gap-1.5 rounded-lg bg-brand-500 px-3 text-xs font-medium text-white shadow-sm shadow-brand-500/20 transition-colors hover:bg-brand-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 dark:focus-visible:ring-offset-neutral-900'
const dangerButton = 'inline-flex h-8 items-center gap-1.5 rounded-lg border border-red-200 bg-white px-2.5 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-500/40 dark:border-red-500/30 dark:bg-neutral-900 dark:text-red-300 dark:hover:bg-red-500/10'
const metaChip = 'inline-flex items-center gap-1 rounded-md bg-white px-1.5 py-0.5 ring-1 ring-inset ring-gray-200/70 dark:bg-neutral-900 dark:ring-neutral-800'
</script>
