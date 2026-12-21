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
            <i class="ph ph-rss mr-1 text-orange-500"></i>{{ group.title }}
          </h3>
          <span class="text-xs text-gray-400 shrink-0">{{ group.items.length }} 篇</span>
        </div>
        <div :class="['mt-2', listGap]">
          <ArticleCard v-for="item in group.items" :key="item.article.id"
                       :article="item.article" :view-mode="viewMode" :show-feed="false"
                       :selected="selectedId === item.article.id"
                       :data-article-index="item.index"
                       @opened="emit('opened', $event)"
                       @star="emit('star', $event)"
                       @toggle-read="emit('toggle-read', $event)" />
        </div>
      </section>
      <p v-if="truncated" class="text-center text-xs text-gray-400 pb-6">
        分组视图最多展示 {{ limit }} 篇，剩余 {{ total - articles.length }} 篇请切回普通视图或缩小筛选范围
      </p>
    </div>

    <!-- 普通列表 -->
    <div v-else :class="listGap">
      <ArticleCard v-for="(article, index) in articles" :key="article.id"
                   :article="article" :view-mode="viewMode"
                   :selected="selectedId === article.id"
                   :data-article-index="index"
                   @opened="emit('opened', $event)"
                   @star="emit('star', $event)"
                   @toggle-read="emit('toggle-read', $event)" />
    </div>

    <!-- 分页：游标分页下页码只是"翻了几次"的计数，用 hasMore 判断有没有下一页 -->
    <div v-if="!grouped && (page > 1 || hasMore)" class="flex justify-center mt-6 mb-10 pb-10 md:pb-0">
      <div class="flex items-center gap-2">
        <button @click="emit('change-page', page - 1)" :disabled="page <= 1"
                class="px-3 py-1 text-sm rounded border bg-white dark:bg-neutral-900 border-gray-300 dark:border-neutral-700
                       disabled:opacity-40 hover:bg-gray-50 dark:hover:bg-neutral-800">
          上一页
        </button>
        <span class="px-2 text-sm text-gray-600 dark:text-neutral-300">第 {{ page }} 页</span>
        <button @click="emit('change-page', page + 1)" :disabled="!hasMore"
                class="px-3 py-1 text-sm rounded border bg-white dark:bg-neutral-900 border-gray-300 dark:border-neutral-700
                       disabled:opacity-40 hover:bg-gray-50 dark:hover:bg-neutral-800">
          下一页
        </button>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import ArticleCard from './ArticleCard.vue'
import SkeletonList from './SkeletonList.vue'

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
  limit: { type: Number, default: 300 },
})

const emit = defineEmits(['opened', 'star', 'toggle-read', 'change-page'])

const listGap = computed(() => (props.viewMode === 'card' ? 'grid grid-cols-1 gap-3 md:gap-4 max-w-4xl mx-auto' : 'grid grid-cols-1 gap-2 max-w-4xl mx-auto'))

const groups = computed(() => {
  const map = new Map()
  props.articles.forEach((article, index) => {
    const key = article.feed_id
    if (!map.has(key)) {
      map.set(key, { key, title: article.feed_title || '未知订阅源', items: [] })
    }
    // 记录全局下标，键盘快捷键滚动定位时才不会错位
    map.get(key).items.push({ article, index })
  })
  return Array.from(map.values())
})

const truncated = computed(() => props.grouped && props.total > props.articles.length)

const rangeLabel = computed(() => ({ today: '今天', '3d': '近 3 天', '7d': '近 7 天' }[props.timeRange] || ''))

const emptyTitle = computed(() => {
  if (props.keyword) return `没有找到与「${props.keyword}」匹配的文章`
  if (props.starredOnly) return '还没有收藏的文章'
  if (props.filterStatus === 'unread') return '没有未读文章'
  if (rangeLabel.value) return `${rangeLabel.value}没有文章`
  return '没有找到相关文章'
})

const emptyHint = computed(() => {
  if (props.keyword) {
    if (props.filterStatus === 'unread') return '当前只在「未读」范围内搜索，可切换到「所有」再试'
    if (rangeLabel.value) return `当前限制了时间范围：${rangeLabel.value}`
    return '换个关键词试试'
  }
  if (props.filterStatus === 'unread' && !props.starredOnly && !rangeLabel.value) {
    return '所有文章都已读完，或者先到左侧添加订阅源'
  }
  return ''
})
</script>
