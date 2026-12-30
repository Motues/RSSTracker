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

      <!-- 异步刷新任务进度 -->
      <div v-if="job" class="rounded-2xl border border-gray-200/80 bg-white p-3.5 dark:border-neutral-800 dark:bg-neutral-900">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex min-w-0 items-center gap-2">
            <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300">
              <i :class="['ph', job.status === 'running' ? 'ph-spinner animate-spin' : 'ph-list-checks']"></i>
            </div>
            <div class="min-w-0">
              <p class="text-xs font-semibold text-gray-800 dark:text-neutral-100">{{ $t('status.job.title') }}</p>
              <p class="mt-0.5 text-[11px] text-gray-400 dark:text-neutral-500">
                {{ $t('status.job.progress', { completed: job.completed, total: job.total }) }} · {{ $t('status.job.new', { count: job.new_articles }) }} · {{ $t('status.job.failed', { count: job.failed }) }}
                <template v-if="job.skipped_paused"> · {{ $t('status.job.paused', { count: job.skipped_paused }) }}</template>
                <template v-if="job.skipped_not_due"> · {{ $t('status.job.notDue', { count: job.skipped_not_due }) }}</template>
              </p>
            </div>
          </div>
          <div class="flex items-center gap-2">
            <span :class="jobStatusClass(job.status)">{{ jobStatusLabel(job.status) }}</span>
            <button v-if="job.status !== 'running' && job.failed > 0" type="button" :class="secondaryButton" @click="emit('retry-job', job.id)">
              <i class="ph ph-arrow-clockwise"></i>{{ $t('status.job.retry') }}
            </button>
          </div>
        </div>
        <div class="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-gray-100 dark:bg-neutral-800">
          <div class="h-full rounded-full bg-brand-500 transition-all" :style="{ width: `${jobProgress}%` }"></div>
        </div>
        <div v-if="(job.feeds || []).length" class="mt-2.5 grid grid-cols-1 gap-1 sm:grid-cols-2">
          <div v-for="item in job.feeds" :key="item.feed_id" class="flex min-w-0 items-center justify-between gap-2 rounded-lg bg-gray-50/70 px-2 py-1 text-[11px] dark:bg-neutral-950/40">
            <span class="flex min-w-0 items-center gap-1.5">
              <span :class="['h-1.5 w-1.5 shrink-0 rounded-full', jobFeedDot(item.status)]"></span>
              <span class="truncate text-gray-700 dark:text-neutral-200" :title="item.url">{{ item.title }}</span>
            </span>
            <span class="shrink-0 text-right text-gray-400 dark:text-neutral-500">
              <template v-if="item.status === 'succeeded'">+{{ item.new_articles }}<template v-if="item.ignored_articles"> · {{ $t('status.job.ignored', { count: item.ignored_articles }) }}</template></template>
              <template v-else-if="item.status === 'failed'"><span class="text-red-500" :title="item.error">{{ $t('status.job.feedFailed') }}</span></template>
              <template v-else-if="item.status === 'skipped'">{{ jobReasonLabel(item.reason || 'not_due') }}</template>
              <template v-else>{{ jobFeedStatusLabel(item.status) }}</template>
            </span>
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
                  <i v-else-if="feed.fetch_paused" class="ph ph-pause-circle shrink-0 text-gray-400 dark:text-neutral-500" :title="feed.auto_disabled ? $t('feedRow.autoDisabledTooltip') : $t('feedRow.pausedTooltip')"></i>
                  <span class="truncate">{{ feed.display_title }}</span>
                </p>
                <p class="mt-0.5 truncate font-mono text-[11px] text-gray-400 dark:text-neutral-500" :title="feed.url">{{ feed.url }}</p>
                <p v-if="feed.final_url && feed.final_url !== feed.url" class="mt-0.5 truncate font-mono text-[11px] text-gray-400 dark:text-neutral-500" :title="feed.final_url">
                  {{ $t('status.finalUrl') }}{{ feed.final_url }}
                </p>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1.5">
              <span v-if="feed.fetch_paused" class="inline-flex items-center gap-1 rounded-full bg-gray-100 px-2 py-0.5 text-[11px] font-medium text-gray-600 dark:bg-neutral-800 dark:text-neutral-300">
                <i class="ph ph-pause"></i>{{ feed.auto_disabled ? $t('status.autoDisabled') : $t('status.paused') }}
              </span>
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
            <span v-if="feed.fetch_interval" :class="metaChip"><i class="ph ph-timer"></i>{{ $t('status.feedInterval', { interval: feed.fetch_interval }) }}</span>
            <span v-if="feed.fetch_priority > 0" :class="metaChip"><i class="ph ph-arrow-up"></i>{{ $t('status.priorityHigh') }}</span>
            <span v-else-if="feed.fetch_priority < 0" :class="metaChip"><i class="ph ph-arrow-down"></i>{{ $t('status.priorityLow') }}</span>
            <span v-if="feed.retention_days !== null && feed.retention_days !== undefined" :class="metaChip"><i class="ph ph-broom"></i>{{ feed.retention_days === 0 ? $t('editFeed.retentionNever') : $t('editFeed.retentionDays', { count: feed.retention_days }) }}</span>
            <span v-if="feed.last_http_status" :class="metaChip"><i class="ph ph-globe"></i>HTTP {{ feed.last_http_status }}</span>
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

          <div v-if="expanded.has(feed.id)" class="mt-3 space-y-3 rounded-xl border border-gray-200/80 bg-white p-3 dark:border-neutral-800 dark:bg-neutral-900/60">
            <div class="flex flex-wrap items-center gap-2">
              <button type="button" :class="secondaryButton" :disabled="testingId === feed.id" @click="emit('test-feed', feed)">
                <i :class="['ph', testingId === feed.id ? 'ph-spinner animate-spin' : 'ph-plugs-connected']"></i>{{ $t('status.diagnostics.test') }}
              </button>
              <button type="button" :class="secondaryButton" :disabled="reprobingId === feed.id" @click="emit('reprobe-feed', feed)">
                <i :class="['ph', reprobingId === feed.id ? 'ph-spinner animate-spin' : 'ph-magnifying-glass']"></i>{{ $t('status.diagnostics.reprobe') }}
              </button>
              <button type="button" :class="secondaryButton" :disabled="resettingId === feed.id" @click="emit('reset-failures', feed)">
                <i :class="['ph', resettingId === feed.id ? 'ph-spinner animate-spin' : 'ph-arrow-counter-clockwise']"></i>{{ $t('status.diagnostics.resetFailures') }}
              </button>
            </div>

            <div v-if="testResults[feed.id]" class="rounded-lg border p-2.5 text-[11px] leading-relaxed"
                 :class="testResults[feed.id].ok ? 'border-emerald-200 bg-emerald-50/60 text-emerald-800 dark:border-emerald-500/30 dark:bg-emerald-500/5 dark:text-emerald-200' : 'border-red-200 bg-red-50/60 text-red-700 dark:border-red-500/30 dark:bg-red-500/5 dark:text-red-300'">
              <p class="font-medium">{{ testResults[feed.id].ok ? $t('status.diagnostics.testOk') : $t('status.diagnostics.testFailed') }}</p>
              <p v-if="testResults[feed.id].status_code">{{ $t('status.diagnostics.testStatus', { status: testResults[feed.id].status_code, duration: testResults[feed.id].duration_ms }) }}</p>
              <p v-if="testResults[feed.id].title">{{ testResults[feed.id].title }} ({{ $t('status.diagnostics.itemCount', { count: testResults[feed.id].item_count || 0 }) }})</p>
              <p v-if="testResults[feed.id].error" class="break-all">{{ testResults[feed.id].error }}</p>
              <RedirectChain v-if="testResults[feed.id].redirect_chain?.length" :chain="testResults[feed.id].redirect_chain" />
            </div>

            <div v-if="diagnosticsLoading === feed.id" class="flex items-center gap-2 text-xs text-gray-400">
              <i class="ph ph-spinner animate-spin"></i>{{ $t('status.diagnostics.loading') }}
            </div>
            <div v-else-if="diagnostics[feed.id]" class="space-y-2">
              <div v-if="diagnostics[feed.id].latest_redirect_chain?.length" class="text-[11px] text-gray-500 dark:text-neutral-400">
                <p class="mb-1 font-medium text-gray-600 dark:text-neutral-300">{{ $t('status.diagnostics.redirectChain') }}</p>
                <RedirectChain :chain="diagnostics[feed.id].latest_redirect_chain" />
              </div>
              <div>
                <p class="mb-1 text-[11px] font-medium text-gray-600 dark:text-neutral-300">{{ $t('status.diagnostics.history') }}</p>
                <div v-if="(diagnostics[feed.id].history || []).length === 0" class="text-[11px] text-gray-400 dark:text-neutral-500">{{ $t('status.diagnostics.noHistory') }}</div>
                <div v-else class="max-h-48 space-y-1 overflow-y-auto">
                  <div v-for="item in diagnostics[feed.id].history" :key="item.id"
                       class="rounded-lg border border-gray-200/70 bg-gray-50/60 px-2 py-1.5 text-[11px] dark:border-neutral-800 dark:bg-neutral-950/40">
                    <div class="flex flex-wrap items-center justify-between gap-1">
                      <span class="flex items-center gap-1.5 font-medium text-gray-700 dark:text-neutral-200">
                        <span :class="['h-1.5 w-1.5 rounded-full', item.success ? 'bg-emerald-500' : 'bg-red-500']"></span>
                        {{ item.status_code ? `HTTP ${item.status_code}` : $t('status.diagnostics.noStatus') }}
                        <span v-if="item.not_modified" class="text-gray-400">(304)</span>
                      </span>
                      <span class="text-gray-400 dark:text-neutral-500">{{ formatDateTime(item.attempted_at) }} · {{ formatDuration(item.duration_ms) }}</span>
                    </div>
                    <p v-if="item.final_url" class="mt-0.5 truncate font-mono text-[10px] text-gray-400 dark:text-neutral-500" :title="item.final_url">{{ item.final_url }}</p>
                    <p v-if="item.error" class="mt-0.5 break-words text-red-500 dark:text-red-300">{{ item.error }}</p>
                    <RedirectChain v-if="item.redirect_chain?.length" :chain="item.redirect_chain" />
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="mt-3 flex flex-wrap items-center gap-2 border-t border-gray-200/70 pt-3 dark:border-neutral-800">
            <button type="button" :class="secondaryButton" @click="emit('refresh-feed', feed.id)"><i class="ph ph-arrows-clockwise"></i>{{ $t('status.refreshFeed') }}</button>
            <button type="button" :class="secondaryButton" @click="toggleDetails(feed)"><i class="ph ph-stethoscope"></i>{{ expanded.has(feed.id) ? $t('status.diagnostics.hide') : $t('status.diagnostics.show') }}</button>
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
import RedirectChain from './RedirectChain.vue'
import { relativeTime, formatDuration, formatDateTime } from '../utils/format'
import { t } from '../i18n'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  cleaning: { type: Boolean, default: false },
  data: { type: Object, default: null },
  job: { type: Object, default: null },
  diagnostics: { type: Object, default: () => ({}) },
  diagnosticsLoading: { type: Number, default: 0 },
  testResults: { type: Object, default: () => ({}) },
  testingId: { type: Number, default: 0 },
  reprobingId: { type: Number, default: 0 },
  resettingId: { type: Number, default: 0 },
})

const emit = defineEmits(['close', 'refresh-all', 'refresh-feed', 'apply-suggest', 'edit', 'delete', 'cleanup', 'open-settings', 'load-diagnostics', 'test-feed', 'reprobe-feed', 'reset-failures', 'retry-job'])

const filter = ref('all')
const expanded = ref(new Set())

const toggleDetails = feed => {
  const next = new Set(expanded.value)
  if (next.has(feed.id)) next.delete(feed.id)
  else {
    next.add(feed.id)
    emit('load-diagnostics', feed.id)
  }
  expanded.value = next
}

const jobProgress = computed(() => {
  const job = props.job
  if (!job || !job.total) return 0
  return Math.min(100, Math.round((job.completed / job.total) * 100))
})

const jobStatusClass = status => {
  const base = 'shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium'
  if (status === 'running') return `${base} bg-brand-50 text-brand-600 dark:bg-brand-500/10 dark:text-brand-300`
  if (status === 'completed') return `${base} bg-emerald-50 text-emerald-700 dark:bg-emerald-500/10 dark:text-emerald-300`
  if (status === 'failed') return `${base} bg-red-50 text-red-600 dark:bg-red-500/10 dark:text-red-300`
  return `${base} bg-amber-50 text-amber-700 dark:bg-amber-500/10 dark:text-amber-300`
}

const jobFeedDot = status => ({
  succeeded: 'bg-emerald-500',
  failed: 'bg-red-500',
  running: 'bg-brand-500 animate-pulse',
  skipped: 'bg-gray-300 dark:bg-neutral-600',
})[status] || 'bg-gray-300 dark:bg-neutral-600'

const jobStatusLabel = status => ({
  running: t('status.job.status.running'),
  completed: t('status.job.status.completed'),
  partial: t('status.job.status.partial'),
  failed: t('status.job.status.failed'),
}[status] || status)

const jobReasonLabel = reason => ({
  paused: t('status.job.reason.paused'),
  backoff: t('status.job.reason.backoff'),
  not_due: t('status.job.reason.not_due'),
  canceled: t('status.job.reason.canceled'),
}[reason] || t('status.job.reason.not_due'))

const jobFeedStatusLabel = status => ({
  pending: t('status.job.feed.pending'),
  running: t('status.job.feed.running'),
  skipped: t('status.job.feed.skipped'),
}[status] || status)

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
