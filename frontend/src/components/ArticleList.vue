<template>
  <div>
    <!-- 加载骨架屏 -->
    <SkeletonList v-if="loading && articles.length === 0" :count="4" :view-mode="viewMode" />

    <!-- 空状态 -->
    <div v-else-if="articles.length === 0" class="text-center text-gray-500 dark:text-neutral-400 mt-20 px-4">
      <i class="ph ph-newspaper text-4xl mb-2"></i>
      <p class="mb-1">{{ emptyTitle }}</p>
      <p v-if="emptyHint" class="text-xs text-gray-400 dark:text-neutral-500">{{ emptyHint }}</p>
    </div>

    <!-- 按订阅源分组 -->
    <div v-else-if="grouped" class="space-y-6 max-w-4xl mx-auto">
      <section v-for="group in groups" :key="group.key">
        <div class="sticky top-0 z-10 -mx-1 px-1 py-2 bg-gray-100/90 dark:bg-neutral-950/90 backdrop-blur
                    flex items-center justify-between gap-2 border-b border-gray-200 dark:border-neutral-800">
          <h3 class="text-sm font-bold text-gray-700 dark:text-neutral-200 truncate">
            <i class="ph ph-rss mr-1 text-brand-500"></i>{{ group.title }}
          </h3>
          <span class="text-xs text-gray-400 shrink-0">{{ $t('article.list.groupCount', { count: group.items.length }) }}</span>
        </div>
        <div :class="['mt-2 article-list-grid', listGap]">
          <ArticleCard v-for="item in group.items" :key="item.article.id"
                       :article="item.article" :view-mode="viewMode" :show-feed="false"
                       :selected="selectedId === item.article.id"
                       :selectable="selectMode" :checked="selectedArticleIds.includes(item.article.id)"
                       :index="item.index"
                       @opened="emit('opened', $event)"
                       @star="emit('star', $event)"
                       @toggle-read="emit('toggle-read', $event)"
                       @toggle-select="emit('toggle-select', $event)"
                       @mark-above-read="emit('mark-above-read', $event)" />
        </div>
      </section>
      <div v-if="hasMore" class="flex justify-center mt-6 pb-6">
        <button type="button" :disabled="loading" @click="emit('load-more')"
                class="inline-flex items-center gap-1.5 px-3 py-1.5 text-sm rounded border bg-white dark:bg-neutral-900
                       border-gray-300 dark:border-neutral-700 disabled:opacity-40 hover:bg-gray-50 dark:hover:bg-neutral-800">
          <i :class="['ph', loading ? 'ph-spinner animate-spin' : 'ph-arrow-down']"></i>
          {{ loading ? $t('article.list.loadingMore') : $t('article.list.loadMore', { loaded: articles.length, total }) }}
        </button>
      </div>
    </div>

    <!-- 普通列表 -->
    <div v-else :class="['article-list-grid', listGap]">
      <ArticleCard v-for="(article, index) in articles" :key="article.id"
                   :article="article" :view-mode="viewMode"
                   :selected="selectedId === article.id"
                   :selectable="selectMode" :checked="selectedArticleIds.includes(article.id)"
                   :index="index"
                   @opened="emit('opened', $event)"
                   @star="emit('star', $event)"
                   @toggle-read="emit('toggle-read', $event)"
                   @toggle-select="emit('toggle-select', $event)"
                   @mark-above-read="emit('mark-above-read', $event)" />
    </div>

    <!-- 分页：游标分页下页码只是"翻了几次"的计数，用 hasMore 判断有没有下一页 -->
    <div v-if="!grouped && (page > 1 || hasMore)" class="flex justify-center mt-6 mb-10 pb-10 md:pb-0">
      <div class="flex items-center gap-2">
        <button @click="emit('change-page', page - 1)" :disabled="page <= 1"
                class="px-3 py-1 text-sm rounded border bg-white dark:bg-neutral-900 border-gray-300 dark:border-neutral-700
                       disabled:opacity-40 hover:bg-gray-50 dark:hover:bg-neutral-800">
          {{ $t('article.list.previous') }}
        </button>
        <span class="px-2 text-sm text-gray-600 dark:text-neutral-300">{{ $t('article.list.pageInfo', { page }) }}</span>
        <button @click="emit('change-page', page + 1)" :disabled="!hasMore"
                class="px-3 py-1 text-sm rounded border bg-white dark:bg-neutral-900 border-gray-300 dark:border-neutral-700
                       disabled:opacity-40 hover:bg-gray-50 dark:hover:bg-neutral-800">
          {{ $t('article.list.next') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import ArticleCard from './ArticleCard.vue'
import SkeletonList from './SkeletonList.vue'
import { t } from '../i18n'

const props = defineProps({
  articles: { type: Array, default: () => [] },
  loading: { type: Boolean, default: false },
  viewMode: { type: String, default: 'card' },
  grouped: { type: Boolean, default: false },
  keyword: { type: String, default: '' },
  filterStatus: { type: String, default: 'unread' },
  starredOnly: { type: Boolean, default: false },
  timeRange: { type: String, default: 'all' },
  page: { type: Number, default: 1 },
  hasMore: { type: Boolean, default: false },
  total: { type: Number, default: 0 },
  selectedId: { type: Number, default: null },
  selectMode: { type: Boolean, default: false },
  selectedArticleIds: { type: Array, default: () => [] },
})

const emit = defineEmits(['opened', 'star', 'toggle-read', 'toggle-select', 'mark-above-read', 'change-page', 'load-more'])

const listGap = computed(() => (props.viewMode === 'card' ? 'grid grid-cols-1 gap-3 md:gap-4 max-w-4xl mx-auto' : 'grid grid-cols-1 gap-2 max-w-4xl mx-auto'))

const groups = computed(() => {
  const map = new Map()
  props.articles.forEach((article, index) => {
    const key = article.feed_id
    if (!map.has(key)) {
      map.set(key, { key, title: article.feed_title || t('article.unknownFeed'), items: [] })
    }
    // 记录全局下标，键盘快捷键滚动定位时才不会错位
    map.get(key).items.push({ article, index })
  })
  return Array.from(map.values())
})

const rangeLabel = computed(() => {
  const key = { today: 'timeRange.today', '3d': 'timeRange.3d', '7d': 'timeRange.7d' }[props.timeRange]
  return key ? t(key) : ''
})

const rangePhrase = computed(() => {
  const key = { today: 'timeRange.todayPhrase', '3d': 'timeRange.3dPhrase', '7d': 'timeRange.7dPhrase' }[props.timeRange]
  return key ? t(key) : ''
})

const emptyTitle = computed(() => {
  if (props.keyword) return t('article.list.emptyKeyword', { keyword: props.keyword })
  if (props.starredOnly) return t('article.list.emptyStarred')
  if (props.filterStatus === 'unread') return t('article.list.emptyUnread')
  if (rangePhrase.value) return t('article.list.emptyRange', { range: rangePhrase.value })
  return t('article.list.emptyDefault')
})

const emptyHint = computed(() => {
  if (props.keyword) {
    if (props.filterStatus === 'unread') return t('article.list.hintKeywordUnread')
    if (rangeLabel.value) return t('article.list.hintKeywordRange', { range: rangeLabel.value })
    return t('article.list.hintKeywordOther')
  }
  if (props.filterStatus === 'unread' && !props.starredOnly && !rangeLabel.value) {
    return t('article.list.hintUnreadDefault')
  }
  return ''
})
</script>
