<template>
  <header class="bg-white dark:bg-neutral-900 border-b border-gray-200 dark:border-neutral-800 shadow-sm z-10 sticky top-0">
    <!-- 第一行：标题与全局操作 -->
    <div class="px-3 py-2 md:px-4 flex items-center gap-2">
      <button class="md:hidden p-1 text-gray-600 dark:text-neutral-300" :title="$t('header.toggleSidebar')" :aria-label="$t('header.toggleSidebar')" @click="emit('toggle-sidebar')">
        <i class="ph ph-list text-2xl"></i>
      </button>

      <div class="min-w-0 flex-1">
        <h2 class="text-base md:text-lg font-bold text-gray-800 dark:text-neutral-100 truncate">{{ title || $t('common.allArticles') }}</h2>
        <p v-if="resultInfo" class="text-[11px] text-gray-400 truncate">{{ resultInfo }}</p>
      </div>

      <div class="flex items-center gap-0.5 shrink-0">
        <button class="hbtn" :title="$t('theme.title', { theme: themeLabel })" :aria-label="$t('theme.title', { theme: themeLabel })" @click="cycleTheme">
          <i :class="['ph text-xl', themeIcon]"></i>
        </button>
        <LocaleSwitcher />
        <button class="hbtn" :title="$t('header.settings')" :aria-label="$t('header.settings')" @click="emit('open-settings')">
          <i class="ph ph-gear text-xl"></i>
        </button>
        <button class="hbtn" :title="$t('header.shortcuts')" :aria-label="$t('header.shortcuts')" @click="emit('open-help')">
          <i class="ph ph-question text-xl"></i>
        </button>
        <button class="hbtn" :title="$t('header.fetchStatus')" :aria-label="$t('header.fetchStatus')" @click="emit('open-status')">
          <i class="ph ph-activity text-xl"></i>
        </button>
        <button class="hbtn" :disabled="refreshing" :title="refreshProgress ? $t('header.refreshProgress', { progress: refreshProgress }) : $t('header.refreshAll')" :aria-label="$t('header.refreshAll')" @click="emit('refresh')">
          <i :class="['ph ph-arrows-clockwise text-xl', refreshing ? 'animate-spin' : '']"></i>
        </button>
        <span v-if="refreshProgress" class="hidden text-[11px] font-medium text-brand-600 dark:text-brand-300 sm:inline">{{ refreshProgress }}</span>
        <button class="hbtn hover:text-red-600" :title="$t('header.logout')" :aria-label="$t('header.logout')" @click="emit('logout')">
          <i class="ph ph-sign-out text-xl"></i>
        </button>
      </div>
    </div>

    <!-- 第二行：搜索与筛选（移动端横向滚动，桌面端换行） -->
    <div class="px-3 pt-1 pb-2 md:px-4 flex items-center gap-2 overflow-x-auto md:flex-wrap md:overflow-visible">
      <div class="relative w-44 sm:w-56 md:w-auto md:flex-1 shrink-0">
        <i class="ph ph-magnifying-glass absolute left-2 top-1/2 -translate-y-1/2 text-gray-400"></i>
        <input ref="searchInput" :value="keyword" type="search" :placeholder="$t('header.searchPlaceholder')" :aria-label="$t('header.searchPlaceholder')" :title="$t('header.searchSyntaxHint')"
               class="w-full h-8 pl-8 pr-8 text-sm rounded-md border border-gray-300 dark:border-neutral-700
                      bg-white dark:bg-neutral-950 text-gray-800 dark:text-neutral-100 placeholder-gray-400
                      focus:outline-none focus:ring-2 focus:ring-brand-500"
               @input="emit('update:keyword', $event.target.value)">
        <button v-if="keyword" class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
                :title="$t('header.clearSearch')" :aria-label="$t('header.clearSearch')" @click="emit('update:keyword', '')">
          <i class="ph ph-x"></i>
        </button>
      </div>

      <div class="flex items-center h-8 bg-gray-100 dark:bg-neutral-950 rounded-lg p-0.5 shrink-0">
        <button v-for="option in filterOptions" :key="option.value"
                :class="chipClass(filterStatus === option.value)"
                :aria-pressed="filterStatus === option.value"
                @click="emit('set-filter', option.value)">
          {{ option.label }}
        </button>
      </div>

      <button :class="['shrink-0 h-8 text-xs px-2 rounded-md border transition flex items-center justify-center gap-1 whitespace-nowrap',
                       starredOnly
                         ? 'border-amber-400 bg-amber-50 text-amber-600 dark:bg-amber-900/30 dark:text-amber-300'
                         : 'border-gray-300 dark:border-neutral-700 text-gray-600 dark:text-neutral-300 hover:bg-gray-50 dark:hover:bg-neutral-800']"
              :title="$t('header.starredOnly')" :aria-label="$t('header.starredOnly')" :aria-pressed="starredOnly" @click="emit('toggle-starred')">
        <i :class="starredOnly ? 'ph-fill ph-star' : 'ph ph-star'"></i>
        <span class="hidden sm:inline">{{ $t('common.starred') }}</span>
      </button>

      <BaseDropdown class="shrink-0"
                    :model-value="sortOrder"
                    :options="sortOptions"
                    size="xs"
                    :title="$t('header.sortTitle')"
                    @update:modelValue="emit('set-sort', $event)" />

      <BaseDropdown class="shrink-0"
                    :model-value="timeRange"
                    :options="rangeOptions"
                    size="xs"
                    :title="$t('header.timeTitle')"
                    @update:modelValue="emit('set-range', $event)" />

      <div class="flex items-center h-8 bg-gray-100 dark:bg-neutral-950 rounded-lg p-0.5 shrink-0">
        <button v-for="option in viewOptions" :key="option.value"
                :class="chipClass(viewMode === option.value)"
                :title="option.label"
                :aria-label="option.label"
                :aria-pressed="viewMode === option.value"
                @click="emit('set-view', option.value)">
          <i :class="['ph', option.icon]"></i>
        </button>
      </div>

      <button :class="['shrink-0 h-8 text-xs px-2 rounded-md border transition flex items-center justify-center gap-1 whitespace-nowrap',
                       grouped
                         ? 'border-brand-400 bg-brand-50 text-brand-600 dark:bg-brand-900/30 dark:text-brand-300'
                         : 'border-gray-300 dark:border-neutral-700 text-gray-600 dark:text-neutral-300 hover:bg-gray-50 dark:hover:bg-neutral-800']"
              :title="$t('header.groupByFeed')" :aria-label="$t('header.groupByFeed')" :aria-pressed="grouped" @click="emit('toggle-grouped')">
        <i class="ph ph-squares-four"></i>
        <span class="hidden sm:inline">{{ $t('header.group') }}</span>
      </button>

      <button class="shrink-0 h-8 text-xs px-2 rounded-md border border-green-300 text-green-700 hover:bg-green-50
                     dark:border-green-700 dark:text-green-300 dark:hover:bg-green-900/30 transition flex items-center gap-1 whitespace-nowrap"
              :title="$t('header.markAllReadTitle')" :aria-label="$t('header.markAllReadTitle')" @click="emit('mark-all-read')">
        <i class="ph ph-check-square-offset"></i>
        <span class="hidden sm:inline">{{ $t('header.markAllRead') }}</span>
      </button>

      <button :class="['shrink-0 h-8 text-xs px-2 rounded-md border transition flex items-center justify-center gap-1 whitespace-nowrap',
                       articleSelectMode
                         ? 'border-brand-400 bg-brand-50 text-brand-600 dark:bg-brand-900/30 dark:text-brand-300'
                         : 'border-gray-300 dark:border-neutral-700 text-gray-600 dark:text-neutral-300 hover:bg-gray-50 dark:hover:bg-neutral-800']"
              :title="articleSelectMode ? $t('header.exitBatchArticles') : $t('header.batchArticles')"
              :aria-label="articleSelectMode ? $t('header.exitBatchArticles') : $t('header.batchArticles')"
              :aria-pressed="articleSelectMode" @click="emit('toggle-article-select')">
        <i :class="articleSelectMode ? 'ph ph-check-square' : 'ph ph-square'"></i>
        <span class="hidden sm:inline">{{ $t('header.batchArticles') }}</span>
      </button>
    </div>
  </header>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useTheme } from '../composables/useTheme'
import { t } from '../i18n'
import BaseDropdown from './BaseDropdown.vue'
import LocaleSwitcher from './LocaleSwitcher.vue'

defineProps({
  title: { type: String, default: '' },
  keyword: { type: String, default: '' },
  filterStatus: { type: String, default: 'unread' },
  starredOnly: { type: Boolean, default: false },
  sortOrder: { type: String, default: 'desc' },
  timeRange: { type: String, default: 'all' },
  viewMode: { type: String, default: 'card' },
  grouped: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  refreshProgress: { type: String, default: '' },
  articleSelectMode: { type: Boolean, default: false },
  resultInfo: { type: String, default: '' },
})

const emit = defineEmits([
  'update:keyword', 'set-filter', 'set-sort', 'set-range', 'set-view',
  'toggle-starred', 'toggle-grouped', 'toggle-sidebar',
  'refresh', 'mark-all-read', 'logout', 'open-status', 'open-settings',
  'open-help', 'toggle-article-select',
])

const { themeLabel, themeIcon, cycleTheme } = useTheme()

const searchInput = ref(null)

const filterOptions = computed(() => [
  { value: 'unread', label: t('header.filterUnread') },
  { value: 'all', label: t('header.filterAll') },
  { value: 'read', label: t('header.filterRead') },
])

const viewOptions = computed(() => [
  { value: 'card', label: t('header.viewCard'), icon: 'ph-cards' },
  { value: 'compact', label: t('header.viewCompact'), icon: 'ph-list' },
  { value: 'title', label: t('header.viewTitle'), icon: 'ph-text-align-left' },
])

const sortOptions = computed(() => [
  { value: 'desc', label: t('header.sortNewest') },
  { value: 'asc', label: t('header.sortOldest') },
])

const rangeOptions = computed(() => [
  { value: 'all', label: t('header.timeAll') },
  { value: 'today', label: t('header.timeToday') },
  { value: '3d', label: t('header.time3d') },
  { value: '7d', label: t('header.time7d') },
])

const chipClass = active =>
  `h-7 px-2 text-xs rounded-md transition flex items-center ${active ? 'bg-white dark:bg-neutral-800 shadow text-brand-600 dark:text-brand-300 font-medium' : 'text-gray-500 dark:text-neutral-400 hover:text-gray-700 dark:hover:text-neutral-200'}`

defineExpose({
  focusSearch: () => searchInput.value?.focus(),
})
</script>

<style scoped>
.hbtn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 2rem;
  height: 2rem;
  border-radius: 0.375rem;
  color: rgb(75 85 99);
  transition: background-color 0.15s;
}

.hbtn:hover {
  background-color: rgb(0 0 0 / 0.05);
}

.hbtn:disabled {
  opacity: 0.5;
}

.dark .hbtn {
  color: rgb(212 212 212);
}

.dark .hbtn:hover {
  background-color: rgb(255 255 255 / 0.1);
}
</style>
