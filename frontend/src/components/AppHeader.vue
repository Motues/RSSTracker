<template>
  <header class="bg-white dark:bg-gray-800 border-b border-gray-200 dark:border-gray-700 shadow-sm z-10 sticky top-0">
    <!-- 第一行：标题与全局操作 -->
    <div class="px-3 py-2 md:px-4 flex items-center gap-2">
      <button class="md:hidden p-1 text-gray-600 dark:text-gray-300" @click="emit('toggle-sidebar')">
        <i class="ph ph-list text-2xl"></i>
      </button>

      <div class="min-w-0 flex-1">
        <h2 class="text-base md:text-lg font-bold text-gray-800 dark:text-gray-100 truncate">{{ title }}</h2>
        <p v-if="resultInfo" class="text-[11px] text-gray-400 truncate">{{ resultInfo }}</p>
      </div>

      <div class="flex items-center gap-0.5 shrink-0">
        <button class="hbtn" :title="'主题：' + themeLabel" @click="cycleTheme">
          <i :class="['ph text-xl', themeIcon]"></i>
        </button>
        <button class="hbtn" title="设置" @click="emit('open-settings')">
          <i class="ph ph-gear text-xl"></i>
        </button>
        <button class="hbtn" title="抓取状态与诊断" @click="emit('open-status')">
          <i class="ph ph-activity text-xl"></i>
        </button>
        <button class="hbtn" :disabled="refreshing" title="立即更新全部订阅 (r)" @click="emit('refresh')">
          <i :class="['ph ph-arrows-clockwise text-xl', refreshing ? 'animate-spin' : '']"></i>
        </button>
        <button class="hbtn hover:text-red-600" title="登出" @click="emit('logout')">
          <i class="ph ph-sign-out text-xl"></i>
        </button>
      </div>
    </div>

    <!-- 第二行：搜索与筛选（移动端横向滚动，桌面端换行） -->
    <div class="px-3 pb-2 md:px-4 flex items-center gap-2 overflow-x-auto md:flex-wrap">
      <div class="relative w-44 sm:w-56 md:w-auto md:flex-1 shrink-0">
        <i class="ph ph-magnifying-glass absolute left-2 top-1/2 -translate-y-1/2 text-gray-400"></i>
        <input ref="searchInput" :value="keyword" type="search" placeholder="搜索标题或摘要 (/ 聚焦)"
               class="w-full pl-8 pr-8 py-1.5 text-sm rounded-md border border-gray-300 dark:border-gray-600
                      bg-white dark:bg-gray-900 text-gray-800 dark:text-gray-100 placeholder-gray-400
                      focus:outline-none focus:ring-2 focus:ring-blue-500"
               @input="emit('update:keyword', $event.target.value)">
        <button v-if="keyword" class="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
                title="清空搜索" @click="emit('update:keyword', '')">
          <i class="ph ph-x"></i>
        </button>
      </div>

      <div class="flex bg-gray-100 dark:bg-gray-900 rounded-lg p-0.5 shrink-0">
        <button v-for="option in filterOptions" :key="option.value"
                :class="chipClass(filterStatus === option.value)"
                @click="emit('set-filter', option.value)">
          {{ option.label }}
        </button>
      </div>

      <button :class="['shrink-0 text-xs px-2 py-1.5 rounded-md border transition flex items-center gap-1 whitespace-nowrap',
                       starredOnly
                         ? 'border-amber-400 bg-amber-50 text-amber-600 dark:bg-amber-900/30 dark:text-amber-300'
                         : 'border-gray-300 dark:border-gray-600 text-gray-600 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700']"
              title="只看收藏" @click="emit('toggle-starred')">
        <i :class="starredOnly ? 'ph ph-star-fill' : 'ph ph-star'"></i>
        <span class="hidden sm:inline">收藏</span>
      </button>

      <select :value="sortOrder" @change="emit('set-sort', $event.target.value)"
              class="shrink-0 text-xs px-2 py-1.5 rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-gray-700 dark:text-gray-200"
              title="排序方式">
        <option value="desc">最新在前</option>
        <option value="asc">最早在前</option>
      </select>

      <select :value="timeRange" @change="emit('set-range', $event.target.value)"
              class="shrink-0 text-xs px-2 py-1.5 rounded-md border border-gray-300 dark:border-gray-600 bg-white dark:bg-gray-900 text-gray-700 dark:text-gray-200"
              title="时间范围">
        <option value="all">全部时间</option>
        <option value="today">今天</option>
        <option value="3d">近 3 天</option>
        <option value="7d">近 7 天</option>
      </select>

      <div class="flex bg-gray-100 dark:bg-gray-900 rounded-lg p-0.5 shrink-0">
        <button v-for="option in viewOptions" :key="option.value"
                :class="chipClass(viewMode === option.value)"
                :title="option.label"
                @click="emit('set-view', option.value)">
          <i :class="['ph', option.icon]"></i>
        </button>
      </div>

      <button :class="['shrink-0 text-xs px-2 py-1.5 rounded-md border transition flex items-center gap-1 whitespace-nowrap',
                       grouped
                         ? 'border-blue-400 bg-blue-50 text-blue-600 dark:bg-blue-900/30 dark:text-blue-300'
                         : 'border-gray-300 dark:border-gray-600 text-gray-600 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-700']"
              title="按订阅源分组展示" @click="emit('toggle-grouped')">
        <i class="ph ph-squares-four"></i>
        <span class="hidden sm:inline">分组</span>
      </button>

      <button class="shrink-0 text-xs px-2 py-1.5 rounded-md border border-green-300 text-green-700 hover:bg-green-50
                     dark:border-green-700 dark:text-green-300 dark:hover:bg-green-900/30 transition flex items-center gap-1 whitespace-nowrap"
              title="把当前筛选范围内的未读标记为已读" @click="emit('mark-all-read')">
        <i class="ph ph-check-square-offset"></i>
        <span class="hidden sm:inline">全部已读</span>
      </button>
    </div>
  </header>
</template>

<script setup>
import { ref } from 'vue'
import { useTheme } from '../composables/useTheme'

defineProps({
  title: { type: String, default: '全部文章' },
  keyword: { type: String, default: '' },
  filterStatus: { type: String, default: 'unread' },
  starredOnly: { type: Boolean, default: false },
  sortOrder: { type: String, default: 'desc' },
  timeRange: { type: String, default: 'all' },
  viewMode: { type: String, default: 'card' },
  grouped: { type: Boolean, default: false },
  refreshing: { type: Boolean, default: false },
  resultInfo: { type: String, default: '' },
})

const emit = defineEmits([
  'update:keyword', 'set-filter', 'set-sort', 'set-range', 'set-view',
  'toggle-starred', 'toggle-grouped', 'toggle-sidebar',
  'refresh', 'mark-all-read', 'logout', 'open-status', 'open-settings',
])

const { themeLabel, themeIcon, cycleTheme } = useTheme()

const searchInput = ref(null)

const filterOptions = [
  { value: 'unread', label: '未读' },
  { value: 'all', label: '所有' },
  { value: 'read', label: '已读' },
]

const viewOptions = [
  { value: 'card', label: '卡片视图', icon: 'ph-cards' },
  { value: 'compact', label: '紧凑视图', icon: 'ph-list' },
  { value: 'title', label: '标题视图', icon: 'ph-text-align-left' },
]

const chipClass = active =>
  `px-2 py-1 text-xs rounded-md transition ${active ? 'bg-white dark:bg-gray-700 shadow text-blue-600 dark:text-blue-300 font-medium' : 'text-gray-500 dark:text-gray-400 hover:text-gray-700 dark:hover:text-gray-200'}`

defineExpose({
  focusSearch: () => searchInput.value?.focus(),
})
</script>

<style scoped>
.hbtn {
  padding: 0.35rem;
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

:global(.dark) .hbtn {
  color: rgb(209 213 219);
}

:global(.dark) .hbtn:hover {
  background-color: rgb(255 255 255 / 0.1);
}
</style>
