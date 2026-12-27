<template>
  <!-- 用真实 <a> 承载跳转：中键/右键新标签、悬浮显示地址都能正常工作，
       并且 rel="noreferrer" 保证不把本站地址作为 Referer 发给对方 -->
  <a :href="article.link || '#'" target="_blank" rel="noreferrer noopener"
     :class="cardClass" @click="emit('opened', article)">

    <!-- 标题模式：只有一行标题 -->
    <template v-if="viewMode === 'title'">
      <span class="flex items-center gap-2 min-w-0">
        <i v-if="!article.is_read" class="ph ph-circle text-[8px] text-brand-500 shrink-0"></i>
        <span :class="['truncate text-sm', article.is_read ? 'text-gray-500 dark:text-neutral-500' : 'text-gray-800 dark:text-neutral-100 font-medium']">
          {{ article.title || $t('article.untitled') }}
        </span>
      </span>
      <span class="text-xs text-gray-400 shrink-0">{{ relativeTime(article.pub_date) }}</span>
    </template>

    <!-- 紧凑模式：单行 + 订阅源 -->
    <template v-else-if="viewMode === 'compact'">
      <div class="flex items-center gap-3 min-w-0 flex-1">
        <i v-if="!article.is_read" class="ph ph-circle text-[8px] text-brand-500 shrink-0"></i>
        <span :class="['truncate text-sm', article.is_read ? 'text-gray-500 dark:text-neutral-500' : 'text-gray-800 dark:text-neutral-100 font-medium']">
          {{ article.title || $t('article.untitled') }}
        </span>
      </div>
      <div class="flex items-center gap-3 shrink-0 text-xs text-gray-400">
        <span v-if="showFeed" class="hidden sm:inline max-w-[140px] truncate">{{ article.feed_title || $t('article.unknownFeed') }}</span>
        <span class="whitespace-nowrap">{{ relativeTime(article.pub_date) }}</span>
        <ActionButtons :article="article" @star="emit('star', $event)" @toggle-read="emit('toggle-read', $event)" />
      </div>
    </template>

    <!-- 卡片模式 -->
    <template v-else>
      <div class="flex flex-col md:flex-row md:justify-between md:items-start mb-2 gap-1">
        <h3 :class="['text-base md:text-lg font-bold leading-snug min-w-0', article.is_read ? 'text-gray-500 dark:text-neutral-400' : 'text-gray-800 dark:text-neutral-100']">
          <i v-if="article.is_starred" class="ph ph-star-fill text-amber-400 mr-1"></i>
          {{ article.title || $t('article.untitled') }}
        </h3>
        <span class="text-xs text-gray-400 whitespace-nowrap">{{ relativeTime(article.pub_date) }}</span>
      </div>

      <p class="text-gray-600 dark:text-neutral-400 text-sm line-clamp-2 mb-3 break-words">
        {{ plainText }}
      </p>

      <div class="flex justify-between items-center gap-2 text-xs text-gray-400">
        <span v-if="showFeed" class="truncate max-w-[45%]">
          <i class="ph ph-rss mr-1"></i>{{ article.feed_title || $t('article.unknownFeed') }}
        </span>
        <div class="flex items-center gap-1 ml-auto">
          <ActionButtons :article="article" @star="emit('star', $event)" @toggle-read="emit('toggle-read', $event)" />
          <span class="flex items-center text-brand-500 ml-1">
            {{ $t('article.read') }} <i class="ph ph-arrow-square-out ml-1"></i>
          </span>
        </div>
      </div>
    </template>
  </a>
</template>

<script setup>
import { computed } from 'vue'
import { stripHtml, relativeTime } from '../utils/format'
import ActionButtons from './ArticleActionButtons.vue'

const props = defineProps({
  article: { type: Object, required: true },
  viewMode: { type: String, default: 'card' },
  selected: { type: Boolean, default: false },
  showFeed: { type: Boolean, default: true },
})

const emit = defineEmits(['opened', 'star', 'toggle-read'])

const plainText = computed(() => stripHtml(props.article.description))

const cardClass = computed(() => {
  const base = ['group flex rounded-lg border shadow-sm cursor-pointer transition-colors',
    props.viewMode === 'title' ? 'items-center justify-between px-3 py-2 gap-2' : '',
    props.viewMode === 'compact' ? 'items-center justify-between px-3 py-2 gap-2' : '',
    props.viewMode === 'card' ? 'flex-col p-4' : '',
    'bg-white dark:bg-neutral-900 border-gray-200 dark:border-neutral-800',
    'hover:border-brand-300 dark:hover:border-brand-600',
    props.article.is_read ? 'opacity-70' : '',
    props.viewMode === 'card' && !props.article.is_read ? 'border-l-4 border-l-brand-500' : '',
    props.selected ? 'article-selected' : '',
  ]
  return base.join(' ')
})
</script>
