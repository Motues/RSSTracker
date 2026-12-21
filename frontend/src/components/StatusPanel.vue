<template>
  <BaseModal :open="open" title="抓取状态与诊断" size="xl" @close="emit('close')">
    <div v-if="loading && !data" class="flex items-center justify-center py-10 text-gray-400">
      <i class="ph ph-spinner animate-spin text-2xl mr-2"></i>正在读取状态…
    </div>

    <div v-else-if="data" class="space-y-5">
      <!-- 概览 -->
      <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2">
        <div v-for="card in summaryCards" :key="card.label"
             class="p-3 rounded-lg bg-gray-50 dark:bg-neutral-950 border border-gray-200 dark:border-neutral-800">
          <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ card.label }}</p>
          <p :class="['text-lg font-bold', card.tone || 'text-gray-800 dark:text-neutral-100']">{{ card.value }}</p>
        </div>
      </div>

      <!-- 维护操作 -->
      <div class="flex flex-wrap items-center gap-2 p-3 rounded-lg bg-blue-50 dark:bg-blue-900/20 border border-blue-100 dark:border-blue-800">
        <p class="text-xs text-blue-700 dark:text-blue-300 flex-1 min-w-[200px]">
          <template v-if="data.summary.retention_days > 0">
            自动保留策略：{{ retentionScopeLabel }}超过 <b>{{ data.summary.retention_days }}</b> 天的文章会被清理；
          </template>
          <template v-else>自动保留策略：<b>已关闭</b>（不会自动清理历史文章）；</template>
          抓取间隔 <b>{{ data.summary.fetch_interval }}</b>，并发 <b>{{ data.summary.concurrency }}</b>。
        </p>
        <button class="text-xs px-2 py-1.5 rounded border border-gray-300 text-gray-600 hover:bg-gray-100
                       dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800 flex items-center gap-1"
                @click="emit('open-settings')">
          <i class="ph ph-gear"></i>修改设置
        </button>
        <button class="text-xs px-2 py-1.5 rounded border border-blue-300 text-blue-700 hover:bg-blue-100
                       dark:border-blue-600 dark:text-blue-200 dark:hover:bg-blue-900/40 flex items-center gap-1"
                :disabled="refreshing" @click="emit('refresh-all')">
          <i :class="['ph ph-arrows-clockwise', refreshing ? 'animate-spin' : '']"></i>刷新全部
        </button>
        <button class="text-xs px-2 py-1.5 rounded border border-gray-300 text-gray-600 hover:bg-gray-100
                       dark:border-neutral-700 dark:text-neutral-300 dark:hover:bg-neutral-800 flex items-center gap-1"
                @click="emit('cleanup', { days: data.summary.retention_days, scope: data.summary.retention_scope })">
          <i class="ph ph-broom"></i>立即清理历史文章
        </button>
      </div>

      <!-- 订阅明细 -->
      <div class="space-y-2">
        <div v-for="feed in data.feeds" :key="feed.id"
             class="p-3 rounded-lg border bg-white dark:bg-neutral-900 border-gray-200 dark:border-neutral-800">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-gray-800 dark:text-neutral-100 truncate flex items-center gap-1">
                <i v-if="feed.is_failed" class="ph ph-warning-circle text-red-500"
                   :title="feed.last_error || '连续抓取失败'"></i>
                {{ feed.display_title }}
              </p>
              <p class="text-[11px] text-gray-400 font-mono truncate">{{ feed.url }}</p>
            </div>
            <div class="flex items-center gap-1 shrink-0">
              <span v-if="feed.is_failed" class="text-[11px] px-2 py-0.5 rounded-full bg-red-100 text-red-600 dark:bg-red-900 dark:text-red-200">
                连续失败 {{ feed.fail_count }} 次
              </span>
              <span v-else class="text-[11px] px-2 py-0.5 rounded-full bg-green-100 text-green-700 dark:bg-green-900 dark:text-green-200">
                正常
              </span>
            </div>
          </div>

          <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-gray-500 dark:text-neutral-400">
            <span v-if="feed.folder_name"><i class="ph ph-folder-simple mr-1"></i>{{ feed.folder_name }}</span>
            <span><i class="ph ph-clock mr-1"></i>{{ feed.last_fetch ? relativeTime(feed.last_fetch) : '尚未抓取' }}</span>
            <span><i class="ph ph-timer mr-1"></i>{{ formatDuration(feed.last_duration_ms) }}</span>
            <span><i class="ph ph-newspaper mr-1"></i>{{ feed.article_count }} 篇</span>
            <span><i class="ph ph-envelope mr-1"></i>未读 {{ feed.unread_count }}</span>
            <span v-if="feed.starred_count > 0"><i class="ph ph-star mr-1"></i>收藏 {{ feed.starred_count }}</span>
          </div>

          <p v-if="feed.last_error" class="mt-2 text-[11px] text-red-500 break-all">
            最近错误：{{ feed.last_error }}
          </p>

          <div v-if="feed.suggested_url" class="mt-2 p-2 rounded bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-700">
            <p class="text-[11px] text-amber-700 dark:text-amber-300 mb-1">
              可能可用的新链接：<span class="font-mono break-all">{{ feed.suggested_url }}</span>
            </p>
            <button class="text-[11px] px-2 py-0.5 rounded bg-amber-500 text-white hover:bg-amber-600"
                    @click="emit('apply-suggest', feed.id)">
              一键替换
            </button>
          </div>

          <div class="mt-2 flex items-center gap-2">
            <button class="text-[11px] px-2 py-1 rounded border border-gray-300 dark:border-neutral-700
                           text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
                    @click="emit('refresh-feed', feed.id)">刷新这个订阅</button>
            <button class="text-[11px] px-2 py-1 rounded border border-gray-300 dark:border-neutral-700
                           text-gray-600 dark:text-neutral-300 hover:bg-gray-100 dark:hover:bg-neutral-800"
                    @click="emit('edit', feed)">编辑</button>
            <button class="text-[11px] px-2 py-1 rounded border border-red-300 dark:border-red-700
                           text-red-500 hover:bg-red-50 dark:hover:bg-red-900/30"
                    @click="emit('delete', feed)">删除</button>
          </div>
        </div>

        <p v-if="data.feeds.length === 0" class="text-center text-sm text-gray-400 py-6">还没有订阅源</p>
      </div>
    </div>

    <template #footer>
      <button class="px-4 py-2 text-sm rounded bg-blue-600 text-white hover:bg-blue-700" @click="emit('close')">关闭</button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed } from 'vue'
import BaseModal from './BaseModal.vue'
import { relativeTime, formatDuration } from '../utils/format'

const props = defineProps({
  open: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  data: { type: Object, default: null },
})

const emit = defineEmits(['close', 'refresh-all', 'refresh-feed', 'apply-suggest', 'edit', 'delete', 'cleanup', 'open-settings'])

const retentionScopeLabel = computed(() =>
  props.data?.summary?.retention_scope === 'all' ? '所有' : '已读且'
)

const summaryCards = computed(() => {
  const summary = props.data?.summary || {}
  return [
    { label: '订阅源', value: summary.feeds ?? 0 },
    { label: '分组', value: summary.folders ?? 0 },
    { label: '文章总数', value: summary.articles ?? 0 },
    { label: '未读', value: summary.unread ?? 0, tone: 'text-blue-600 dark:text-blue-400' },
    { label: '收藏', value: summary.starred ?? 0, tone: 'text-amber-500' },
    { label: '失效订阅', value: summary.failed_feeds ?? 0, tone: summary.failed_feeds ? 'text-red-500' : 'text-gray-400' },
  ]
})
</script>
