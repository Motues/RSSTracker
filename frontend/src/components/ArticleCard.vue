<template>
  <!-- 卡片容器与操作按钮分离：避免 <a> 嵌套 <button>，同时让中键/右键新标签仍然可用。
       合法链接用真实 <a> 承载跳转，rel="noreferrer noopener" 保证不泄露 Referer。 -->
  <div :class="wrapperClass" :data-article-index="index">
    <button v-if="selectable" type="button"
            class="absolute z-10 flex h-6 w-6 items-center justify-center rounded-md text-gray-400 transition-colors hover:bg-gray-100 hover:text-brand-600 dark:hover:bg-neutral-800"
            :class="selectBoxClass"
            :title="checked ? $t('article.deselect') : $t('article.select')"
            :aria-label="checked ? $t('article.deselect') : $t('article.select')"
            :aria-pressed="checked"
            @click.prevent.stop="emit('toggle-select', article.id)">
      <i :class="checked ? 'ph-fill ph-check-square text-brand-500 text-lg' : 'ph ph-square text-lg'"></i>
    </button>
    <component :is="linkTag"
               v-bind="linkAttrs"
               :class="cardClass"
               :data-article-index="index"
               @click="onOpen">

      <!-- 标题模式：只有一行标题 -->
      <template v-if="viewMode === 'title'">
        <span class="flex items-center gap-2 min-w-0">
          <i v-if="!article.is_read" class="ph ph-circle text-[8px] text-brand-500 shrink-0"></i>
          <span :class="['article-card-title truncate text-sm', article.is_read ? 'text-gray-500 dark:text-neutral-500' : 'text-gray-800 dark:text-neutral-100 font-medium']">
            {{ article.title || $t('article.untitled') }}
          </span>
          <span v-if="article.highlight_label" :class="highlightClass">{{ article.highlight_label }}</span>
        </span>
        <span class="text-xs text-gray-400 shrink-0">{{ relativeTime(article.pub_date) }}</span>
      </template>

      <!-- 紧凑模式：单行 + 订阅源 -->
      <template v-else-if="viewMode === 'compact'">
        <div class="flex items-center gap-3 min-w-0 flex-1">
          <i v-if="!article.is_read" class="ph ph-circle text-[8px] text-brand-500 shrink-0"></i>
          <span :class="['article-card-title truncate text-sm', article.is_read ? 'text-gray-500 dark:text-neutral-500' : 'text-gray-800 dark:text-neutral-100 font-medium']">
            {{ article.title || $t('article.untitled') }}
          </span>
          <span v-if="article.highlight_label" :class="highlightClass">{{ article.highlight_label }}</span>
        </div>
        <div class="flex items-center gap-3 shrink-0 pr-16 text-xs text-gray-400">
          <span v-if="showFeed" class="hidden sm:inline max-w-[140px] truncate">{{ article.feed_title || $t('article.unknownFeed') }}</span>
          <span class="whitespace-nowrap">{{ relativeTime(article.pub_date) }}</span>
        </div>
      </template>

      <!-- 卡片模式 -->
      <template v-else>
        <div class="flex flex-col md:flex-row md:justify-between md:items-start mb-2 gap-1">
          <h3 :class="['article-card-title text-base md:text-lg font-bold leading-snug min-w-0', article.is_read ? 'text-gray-500 dark:text-neutral-400' : 'text-gray-800 dark:text-neutral-100']">
            <i v-if="article.is_starred" class="ph-fill ph-star text-amber-400 mr-1"></i>
            {{ article.title || $t('article.untitled') }}
          </h3>
          <span class="text-xs text-gray-400 whitespace-nowrap">{{ relativeTime(article.pub_date) }}</span>
        </div>

        <p class="article-card-summary text-gray-600 dark:text-neutral-400 text-sm line-clamp-2 mb-3 break-words">
          {{ plainText }}
        </p>

        <div class="flex min-h-[24px] justify-between items-center gap-2 pr-28 text-xs text-gray-400">
          <span class="flex min-w-0 flex-1 items-center gap-2">
            <span v-if="showFeed" class="truncate max-w-[45%]">
              <i class="ph ph-rss mr-1"></i>{{ article.feed_title || $t('article.unknownFeed') }}
            </span>
            <span v-if="article.highlight_label" :class="highlightClass"><i class="ph-fill ph-tag"></i>{{ article.highlight_label }}</span>
          </span>
        </div>
      </template>
    </component>

    <div v-if="showActions" :class="actionsClass">
      <ActionButtons :article="article" @star="emit('star', $event)" @toggle-read="emit('toggle-read', $event)" @mark-above-read="emit('mark-above-read', $event)" />
      <span v-if="viewMode === 'card'" class="flex items-center text-brand-500 ml-1">
        {{ $t('article.read') }} <i class="ph ph-arrow-square-out ml-1"></i>
      </span>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { stripHtml, relativeTime, isSafeExternalUrl } from '../utils/format'
import ActionButtons from './ArticleActionButtons.vue'

const props = defineProps({
  article: { type: Object, required: true },
  viewMode: { type: String, default: 'card' },
  selected: { type: Boolean, default: false },
  selectable: { type: Boolean, default: false },
  checked: { type: Boolean, default: false },
  showFeed: { type: Boolean, default: true },
  index: { type: Number, default: null },
})

const emit = defineEmits(['opened', 'star', 'toggle-read', 'toggle-select', 'mark-above-read'])

// 预览优先使用服务端生成的纯文本摘要，旧数据/摘要为空时再回退到清洗后的 description
const plainText = computed(() => {
  const summary = typeof props.article.summary === 'string' ? props.article.summary.trim() : ''
  return summary || stripHtml(props.article.description)
})

const safeLink = computed(() => isSafeExternalUrl(props.article?.link))
const linkTag = computed(() => (safeLink.value ? 'a' : 'div'))
const linkAttrs = computed(() => (safeLink.value
  ? { href: props.article.link.trim(), target: '_blank', rel: 'noreferrer noopener' }
  : {}))

const showActions = computed(() => props.viewMode === 'card' || props.viewMode === 'compact')

const onOpen = () => {
  if (safeLink.value) emit('opened', props.article)
}

const wrapperClass = computed(() => [
  'relative group rounded-lg',
  props.selected ? 'article-selected' : '',
])

const selectBoxClass = computed(() => {
  if (props.viewMode === 'card') return 'left-3 top-3'
  return 'left-2 top-1/2 -translate-y-1/2'
})

const highlightPalette = {
  amber: 'bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300',
  red: 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300',
  green: 'bg-green-100 text-green-700 dark:bg-green-500/15 dark:text-green-300',
  blue: 'bg-blue-100 text-blue-700 dark:bg-blue-500/15 dark:text-blue-300',
  purple: 'bg-purple-100 text-purple-700 dark:bg-purple-500/15 dark:text-purple-300',
}
const highlightClass = computed(() => [
  'inline-flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium',
  highlightPalette[props.article.highlight_color] || highlightPalette.amber,
])

const cardClass = computed(() => {
  const base = ['article-card group flex rounded-lg border shadow-sm transition-colors',
    props.viewMode === 'title' ? 'items-center justify-between px-3 py-2 gap-2' : '',
    props.viewMode === 'compact' ? 'items-center justify-between px-3 py-2 gap-2' : '',
    props.viewMode === 'card' ? 'flex-col p-4' : '',
    'bg-white dark:bg-neutral-900 border-gray-200 dark:border-neutral-800',
    'group-hover:border-brand-300 dark:group-hover:border-brand-600',
    safeLink.value ? 'cursor-pointer' : 'cursor-default',
    props.article.is_read ? 'opacity-70' : '',
    props.viewMode === 'card' && !props.article.is_read ? 'border-l-4 border-l-brand-500' : '',
  ]
  if (props.selectable) {
    base.push(props.viewMode === 'card' ? '!pl-10' : '!pl-9')
  }
  return base.join(' ')
})

const actionsClass = computed(() => [
  'flex items-center gap-1 text-xs text-gray-400',
  props.viewMode === 'card' ? 'absolute bottom-3.5 right-4' : 'absolute right-2 top-1/2 -translate-y-1/2',
])
</script>
