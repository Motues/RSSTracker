<template>
  <aside :class="['w-64 shrink-0 bg-white dark:bg-neutral-900 border-r border-gray-200/80 dark:border-neutral-800 flex flex-col z-30 sidebar-transition h-full safe-bottom',
                  'absolute left-0 md:static',
                  open ? 'translate-x-0' : '-translate-x-full md:translate-x-0']">

    <!-- 品牌区 -->
    <div class="flex shrink-0 items-center gap-3 border-b border-gray-200/80 px-4 py-4 dark:border-neutral-800">
      <img src="/favicon.svg?v=3" alt="" class="h-10 w-10 shrink-0" draggable="false">
      <div class="min-w-0">
        <p class="truncate text-sm font-bold tracking-tight text-gray-900 dark:text-white">RSS Tracker</p>
        <p class="truncate text-[11px] text-gray-400 dark:text-neutral-500">{{ $t('sidebar.subtitle') }}</p>
      </div>
    </div>

    <input ref="opmlInput" type="file" accept=".opml,.xml" class="hidden" @change="onOpmlSelected">

    <!-- 主导航 -->
    <nav class="shrink-0 space-y-0.5 px-3 pt-3" :aria-label="$t('sidebar.navLabel')">
      <button type="button" class="sidebar-row" :class="isAllActive ? 'sidebar-active' : 'sidebar-idle'" @click="emit('select-all')">
        <span v-if="isAllActive" class="sidebar-accent"></span>
        <i :class="['ph ph-list-dashes shrink-0 text-[17px]', isAllActive ? '' : 'text-gray-400 dark:text-neutral-500']"></i>
        <span class="flex-1 text-left">{{ $t('common.allArticles') }}</span>
        <span v-if="counts.unread > 0" :class="['sidebar-badge', isAllActive ? 'sidebar-badge-active' : 'sidebar-badge-idle']">{{ counts.unread }}</span>
      </button>

      <button type="button" class="sidebar-row" :class="isStarredActive ? 'sidebar-active' : 'sidebar-idle'" @click="emit('select-starred')">
        <span v-if="isStarredActive" class="sidebar-accent"></span>
        <i :class="['ph ph-star shrink-0 text-[17px]', isStarredActive ? '' : 'text-gray-400 dark:text-neutral-500']"></i>
        <span class="flex-1 text-left">{{ $t('common.starred') }}</span>
        <span v-if="counts.starred > 0" :class="['sidebar-badge', isStarredActive ? 'sidebar-badge-active' : 'sidebar-badge-idle']">{{ counts.starred }}</span>
      </button>

      <button type="button" class="sidebar-row" :class="statusPanelActive ? 'sidebar-active' : 'sidebar-idle'" @click="emit('open-status')">
        <span v-if="statusPanelActive" class="sidebar-accent"></span>
        <i :class="['ph ph-activity shrink-0 text-[17px]', statusPanelActive ? '' : 'text-gray-400 dark:text-neutral-500']"></i>
        <span class="flex-1 text-left">{{ $t('sidebar.fetchStatus') }}</span>
        <span v-if="counts.failed > 0" class="sidebar-badge sidebar-badge-danger">{{ counts.failed }}</span>
      </button>

      <button type="button" class="sidebar-row sidebar-idle" @click="emit('open-rules')">
        <i class="ph ph-funnel shrink-0 text-[17px] text-gray-400 dark:text-neutral-500"></i>
        <span class="flex-1 text-left">{{ $t('sidebar.rules') }}</span>
      </button>
    </nav>

    <div class="mx-3 mt-3 h-px shrink-0 bg-gray-200/80 dark:bg-neutral-800"></div>

    <!-- 智能列表（保存的筛选） -->
    <div class="shrink-0 px-3 pt-3">
      <div class="flex items-center justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2">
          <span class="text-[11px] font-semibold uppercase tracking-[0.12em] text-gray-400 dark:text-neutral-500">{{ $t('sidebar.savedFilters') }}</span>
          <span class="sidebar-badge sidebar-badge-idle font-normal">{{ savedFilters.length }}</span>
        </div>
        <button type="button" class="icon-btn text-brand-600 dark:text-brand-400" :title="$t('sidebar.saveCurrentFilter')" :aria-label="$t('sidebar.saveCurrentFilter')" @click="emit('save-filter')">
          <i class="ph ph-bookmark-simple text-lg"></i>
        </button>
      </div>
      <div v-if="savedFilters.length === 0" class="mt-1.5 text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('sidebar.savedFiltersEmpty') }}</div>
      <div v-else class="mt-1.5 space-y-0.5">
        <div v-for="filter in savedFilters" :key="filter.id" class="group/filter relative flex items-center">
          <button type="button" class="sidebar-row py-1.5 pr-7 text-[12px]"
                  :class="activeSavedFilterId === filter.id ? 'sidebar-active' : 'sidebar-idle'"
                  :title="filter.name" @click="emit('select-saved-filter', filter)">
            <span v-if="activeSavedFilterId === filter.id" class="sidebar-accent"></span>
            <i class="ph ph-funnel shrink-0 text-[14px] text-gray-400 dark:text-neutral-500"></i>
            <span class="min-w-0 flex-1 truncate text-left">{{ filter.name }}</span>
          </button>
          <button type="button" class="absolute right-1.5 flex h-6 w-6 items-center justify-center rounded text-gray-400 opacity-0 transition-opacity hover:bg-black/5 hover:text-red-500 group-hover/filter:opacity-100 focus-visible:opacity-100 dark:hover:bg-white/10"
                  :title="$t('common.delete')" :aria-label="$t('common.delete')" @click.stop="emit('delete-saved-filter', filter)">
            <i class="ph ph-x text-xs"></i>
          </button>
        </div>
      </div>
    </div>

    <!-- 订阅区标题与操作 -->
    <div class="shrink-0 px-3 pt-3">
      <div class="flex items-center justify-between gap-2">
        <div class="flex min-w-0 items-center gap-2">
          <span class="text-[11px] font-semibold uppercase tracking-[0.12em] text-gray-400 dark:text-neutral-500">{{ $t('sidebar.feeds') }}</span>
          <span class="sidebar-badge sidebar-badge-idle font-normal">{{ feedCountLabel }}</span>
        </div>
        <div class="flex items-center gap-0.5">
          <button type="button" class="icon-btn text-brand-600 dark:text-brand-400" :title="$t('sidebar.addFeed')" :aria-label="$t('sidebar.addFeed')" @click="emit('add-feed')">
            <i class="ph ph-plus text-lg"></i>
          </button>
          <button type="button" class="icon-btn transition-colors" :class="selectMode ? 'text-brand-600 ring-1 ring-brand-200 dark:text-brand-300 dark:ring-brand-500/30' : 'text-gray-500 dark:text-neutral-400'"
                  :title="selectMode ? $t('sidebar.exitSelectMode') : $t('sidebar.batchManage')" :aria-label="selectMode ? $t('sidebar.exitSelectMode') : $t('sidebar.batchManage')" @click="emit('toggle-select-mode')">
            <i class="ph ph-check-square text-lg"></i>
          </button>
          <BaseActionMenu :label="$t('sidebar.moreFeedActions')" icon="ph-dots-three" :items="moreMenuItems" @select="onMoreAction" />
        </div>
      </div>

      <!-- 订阅源搜索：按显示昵称 / 原标题 / 网址过滤 -->
      <div v-if="feeds.length > 0" class="relative mt-2.5">
        <i class="ph ph-magnifying-glass pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-sm text-gray-400 dark:text-neutral-500"></i>
        <input v-model="feedQuery" type="text" inputmode="search" :aria-label="$t('sidebar.searchFeedsLabel')"
               :placeholder="$t('sidebar.searchFeedsPlaceholder')"
               class="h-8 w-full rounded-lg border border-gray-200 bg-gray-50 pl-8 pr-8 text-xs text-gray-700 placeholder-gray-400 transition-colors focus:border-brand-400 focus:bg-white focus:outline-none focus:ring-2 focus:ring-brand-500/20 dark:border-neutral-800 dark:bg-neutral-950/70 dark:text-neutral-200 dark:placeholder-neutral-500 dark:focus:border-brand-500/60 dark:focus:bg-neutral-950">
        <button v-if="feedQuery" type="button" :title="$t('sidebar.clearFeedSearch')" :aria-label="$t('sidebar.clearFeedSearch')"
                class="absolute right-1.5 top-1/2 -translate-y-1/2 rounded-md p-1 text-gray-400 transition-colors hover:bg-gray-200 hover:text-gray-600 dark:hover:bg-neutral-800 dark:hover:text-neutral-200"
                @click="feedQuery = ''">
          <i class="ph ph-x text-xs"></i>
        </button>
      </div>
    </div>

    <!-- 订阅列表 -->
    <div class="min-h-0 flex-1 overflow-y-auto px-2 pb-2 pt-2">
      <div v-if="feeds.length === 0" class="mt-6 flex flex-col items-center gap-2 px-4 text-center">
        <div class="flex h-10 w-10 items-center justify-center rounded-xl bg-gray-100 text-gray-400 dark:bg-neutral-800 dark:text-neutral-500">
          <i class="ph ph-rss text-xl"></i>
        </div>
        <p class="text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('sidebar.emptyTitle') }}<br>{{ $t('sidebar.emptyHint') }}</p>
      </div>
      <div v-else-if="searching && filteredFeeds.length === 0" class="mt-6 px-4 text-center">
        <div class="mx-auto flex h-10 w-10 items-center justify-center rounded-xl bg-gray-100 text-gray-400 dark:bg-neutral-800 dark:text-neutral-500">
          <i class="ph ph-magnifying-glass text-lg"></i>
        </div>
        <p class="mt-2 break-words text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('sidebar.noMatch', { query: feedQuery.trim() }) }}</p>
        <button type="button" class="mt-2 text-xs font-medium text-brand-600 hover:underline dark:text-brand-400" @click="feedQuery = ''">{{ $t('sidebar.clearSearch') }}</button>
      </div>

      <template v-else>
        <!-- 分组 -->
        <div v-for="folder in visibleFolders" :key="folder.id" class="group/folder mb-1">
          <div class="relative flex cursor-pointer items-center gap-1 rounded-lg px-1.5 py-1.5 transition-colors"
               :class="[
                 selectedFolderId === folder.id ? 'sidebar-active' : 'sidebar-idle',
                 dragOver.type === 'folder' && dragOver.id === folder.id ? 'ring-2 ring-brand-400' : '',
               ]"
               @click="emit('select-folder', folder.id)"
               @dragover.prevent="onFolderDragOver(folder.id)"
               @drop.prevent="onFolderDrop(folder.id)">
            <span v-if="selectedFolderId === folder.id" class="sidebar-accent"></span>
            <button type="button" class="flex h-6 w-5 shrink-0 items-center justify-center rounded text-gray-400 transition-colors hover:bg-black/5 hover:text-gray-700 dark:text-neutral-500 dark:hover:bg-white/5 dark:hover:text-neutral-200"
                    :title="isCollapsed(folder.id) ? $t('sidebar.expandFolder') : $t('sidebar.collapseFolder')"
                    :aria-label="isCollapsed(folder.id) ? $t('sidebar.expandFolder') : $t('sidebar.collapseFolder')"
                    :aria-expanded="!isCollapsed(folder.id)"
                    @click.stop="toggleCollapse(folder.id)">
              <i :class="['ph text-xs', isCollapsed(folder.id) ? 'ph-caret-right' : 'ph-caret-down']"></i>
            </button>
            <i :class="['ph shrink-0 text-[15px]', isCollapsed(folder.id) ? 'ph-folder' : 'ph-folder-open',
                         selectedFolderId === folder.id ? 'text-brand-500 dark:text-brand-300' : 'text-gray-400 dark:text-neutral-500']"></i>
            <span class="min-w-0 flex-1 truncate text-[13px] font-medium">{{ folder.name }}</span>
            <span v-if="folderUnread(folder.id) > 0" :class="['sidebar-badge', selectedFolderId === folder.id ? 'sidebar-badge-active' : 'sidebar-badge-idle']">{{ folderUnread(folder.id) }}</span>

            <!-- 桌面端分组操作：悬停 / 聚焦时显示 -->
            <span class="hidden md:inline-flex md:opacity-0 md:transition-opacity md:group-hover/folder:opacity-100 md:group-focus-within/folder:opacity-100" @click.stop>
              <BaseActionMenu :label="$t('sidebar.manageFolder')" icon="ph-dots-three" :items="folderMenuItems(folder)" @select="key => onFolderAction(key, folder)" />
            </span>

            <!-- 移动端没有 hover，直接显示重命名/删除 -->
            <div class="flex shrink-0 items-center gap-0.5 md:hidden">
              <button type="button" class="flex h-7 w-7 items-center justify-center rounded-md text-gray-400 transition-colors hover:bg-black/5 hover:text-gray-600 dark:hover:bg-white/5 dark:hover:text-neutral-200"
                      :title="$t('sidebar.renameFolder')" :aria-label="$t('sidebar.renameFolder')" @click.stop="emit('rename-folder', folder)">
                <i class="ph ph-pencil-simple text-sm"></i>
              </button>
              <button type="button" class="flex h-7 w-7 items-center justify-center rounded-md text-gray-400 transition-colors hover:bg-red-50 hover:text-red-500 dark:hover:bg-red-500/10 dark:hover:text-red-300"
                      :title="$t('sidebar.deleteFolder')" :aria-label="$t('sidebar.deleteFolder')" @click.stop="emit('delete-folder', folder)">
                <i class="ph ph-trash text-sm"></i>
              </button>
            </div>
          </div>

          <div v-if="!isCollapsed(folder.id)" class="mt-0.5 space-y-0.5 pl-3 pr-0.5">
            <FeedRow v-for="feed in grouped.map.get(folder.id) || []" :key="feed.id"
                     :feed="feed"
                     :active="selectedFeedId === feed.id"
                     :selecting="selectMode"
                     :drag-disabled="searching"
                     :checked="selectedIds.includes(feed.id)"
                     :dragging="dragFeedId === feed.id"
                     :drop-indicator="indicatorFor(feed.id)"
                     @select="emit('select-feed', $event)"
                     @toggle-select="emit('toggle-select', $event)"
                     @edit="emit('edit-feed', $event)"
                     @remove="emit('delete-feed', $event)"
                     @dragstart="onDragStart"
                     @dragend="onDragEnd"
                     @dragover-row="onRowDragOver"
                     @drop-row="onRowDrop" />
          </div>
        </div>

        <!-- 未分组 -->
        <div v-if="grouped.ungrouped.length > 0 || (!searching && folders.length > 0)" class="mb-1">
          <div class="relative flex cursor-pointer items-center gap-1 rounded-lg px-1.5 py-1.5 text-gray-500 transition-colors hover:bg-gray-100 dark:text-neutral-400 dark:hover:bg-neutral-800/70"
               :class="dragOver.type === 'ungrouped' ? 'ring-2 ring-brand-400' : ''"
               @dragover.prevent="onUngroupedDragOver"
               @drop.prevent="onUngroupedDrop"
               @click="toggleUngrouped">
            <button type="button" class="flex h-6 w-5 shrink-0 items-center justify-center rounded text-gray-400 transition-colors hover:bg-black/5 hover:text-gray-700 dark:text-neutral-500 dark:hover:bg-white/5 dark:hover:text-neutral-200"
                    :title="isUngroupedCollapsed ? $t('sidebar.expandUngrouped') : $t('sidebar.collapseUngrouped')"
                    :aria-label="isUngroupedCollapsed ? $t('sidebar.expandUngrouped') : $t('sidebar.collapseUngrouped')"
                    :aria-expanded="!isUngroupedCollapsed"
                    @click.stop="toggleUngrouped">
              <i :class="['ph text-xs', isUngroupedCollapsed ? 'ph-caret-right' : 'ph-caret-down']"></i>
            </button>
            <i class="ph ph-folder-simple shrink-0 text-[15px] text-gray-400 dark:text-neutral-500"></i>
            <span class="min-w-0 flex-1 truncate text-[13px] font-medium">{{ $t('common.ungrouped') }}</span>
            <span v-if="counts.ungrouped > 0" class="sidebar-badge sidebar-badge-idle">{{ counts.ungrouped }}</span>
          </div>
          <div v-if="!isUngroupedCollapsed" class="mt-0.5 space-y-0.5 pl-3 pr-0.5">
            <FeedRow v-for="feed in grouped.ungrouped" :key="feed.id"
                     :feed="feed"
                     :active="selectedFeedId === feed.id"
                     :selecting="selectMode"
                     :drag-disabled="searching"
                     :checked="selectedIds.includes(feed.id)"
                     :dragging="dragFeedId === feed.id"
                     :drop-indicator="indicatorFor(feed.id)"
                     @select="emit('select-feed', $event)"
                     @toggle-select="emit('toggle-select', $event)"
                     @edit="emit('edit-feed', $event)"
                     @remove="emit('delete-feed', $event)"
                     @dragstart="onDragStart"
                     @dragend="onDragEnd"
                     @dragover-row="onRowDragOver"
                     @drop-row="onRowDrop" />
          </div>
        </div>
      </template>
    </div>

    <!-- 多选操作栏 -->
    <BatchBar v-if="selectMode"
              :selected-count="selectedIds.length"
              :all-selected="filteredFeeds.length > 0 && filteredFeeds.every(feed => selectedIds.includes(feed.id))"
              :folders="folders"
              @select-all="emit('select-all-feeds', filteredFeeds.map(feed => feed.id))"
              @clear="emit('toggle-select-mode')"
              @action="emit('batch', $event)" />

    <button v-else type="button" class="shrink-0 space-y-1 border-t border-gray-200/80 px-3 py-2.5 text-left text-[11px] leading-relaxed text-gray-400 transition-colors hover:bg-gray-50 hover:text-gray-600 dark:border-neutral-800 dark:text-neutral-500 dark:hover:bg-neutral-800/40 dark:hover:text-neutral-300"
            @click="emit('open-help')">
      <p><span class="font-medium text-gray-500 dark:text-neutral-400">{{ $t('sidebar.shortcuts') }}</span><span class="mx-1 text-gray-300 dark:text-neutral-700">·</span>{{ $t('sidebar.shortcutsMove') }}</p>
      <p>{{ $t('sidebar.shortcutsActions') }}</p>
    </button>
  </aside>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import FeedRow from './FeedRow.vue'
import BatchBar from './BatchBar.vue'
import BaseActionMenu from './BaseActionMenu.vue'
import { t } from '../i18n'

const props = defineProps({
  feeds: { type: Array, default: () => [] },
  folders: { type: Array, default: () => [] },
  selectedFeedId: { type: Number, default: null },
  selectedFolderId: { type: Number, default: null },
  starredOnly: { type: Boolean, default: false },
  statusPanelActive: { type: Boolean, default: false },
  counts: { type: Object, default: () => ({ all: 0, unread: 0, starred: 0, ungrouped: 0, failed: 0 }) },
  savedFilters: { type: Array, default: () => [] },
  activeSavedFilterId: { type: Number, default: null },
  selectMode: { type: Boolean, default: false },
  selectedIds: { type: Array, default: () => [] },
  open: { type: Boolean, default: false },
})

const emit = defineEmits([
  'select-all', 'select-starred', 'select-feed', 'select-folder',
  'add-feed', 'import-opml', 'export-opml', 'open-status',
  'edit-feed', 'delete-feed',
  'new-folder', 'rename-folder', 'delete-folder', 'move-folder',
  'toggle-select-mode', 'toggle-select', 'select-all-feeds',
  'batch', 'reorder',
  'open-rules', 'open-help', 'save-filter', 'select-saved-filter', 'delete-saved-filter',
])

const collapsed = ref(new Set())
const ungroupedCollapsed = ref(false)
const dragFeedId = ref(null)
const dragOver = reactive({ type: '', id: null, position: '' })
const feedQuery = ref('')
const opmlInput = ref(null)

const moreMenuItems = computed(() => [
  { key: 'new-folder', label: t('sidebar.newFolder'), icon: 'ph-folder-plus' },
  { key: 'import-opml', label: t('sidebar.importOpml'), icon: 'ph-upload-simple' },
  { key: 'export-opml', label: t('sidebar.exportOpml'), icon: 'ph-download-simple' },
])

const isAllActive = computed(() =>
  props.selectedFeedId === null && props.selectedFolderId === null && !props.starredOnly && !props.statusPanelActive)
const isStarredActive = computed(() => props.starredOnly)

// 订阅源搜索：同时匹配显示昵称、原标题与订阅链接
const normalizedQuery = computed(() => feedQuery.value.trim().toLowerCase())
const searching = computed(() => normalizedQuery.value.length > 0)

const matchesQuery = feed => {
  if (!searching.value) return true
  const haystack = [feed.display_title, feed.custom_title, feed.title, feed.url]
    .filter(Boolean)
    .join('\n')
    .toLowerCase()
  return haystack.includes(normalizedQuery.value)
}

const filteredFeeds = computed(() => props.feeds.filter(matchesQuery))

const feedCountLabel = computed(() =>
  searching.value ? `${filteredFeeds.value.length}/${props.feeds.length}` : String(props.feeds.length)
)

const grouped = computed(() => {
  const map = new Map(props.folders.map(folder => [folder.id, []]))
  const ungrouped = []
  filteredFeeds.value.forEach(feed => {
    if (feed.folder_id && map.has(feed.folder_id)) {
      map.get(feed.folder_id).push(feed)
    } else {
      ungrouped.push(feed)
    }
  })
  return { map, ungrouped }
})

// 搜索时只显示命中的分组；未搜索时保持原有全部分组
const visibleFolders = computed(() => {
  if (!searching.value) return props.folders
  return props.folders.filter(folder => (grouped.value.map.get(folder.id) || []).length > 0)
})

// 搜索时自动展开命中的分组，避免结果藏在折叠分组里
const isCollapsed = id => !searching.value && collapsed.value.has(id)
const isUngroupedCollapsed = computed(() => !searching.value && ungroupedCollapsed.value)

// 分组未读数直接由订阅计算，阅读/标记已读后无需等接口刷新就能立即同步
const folderUnread = id =>
  (grouped.value.map.get(id) || []).reduce((sum, feed) => sum + (feed.unread_count || 0), 0)

const toggleCollapse = id => {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
}

const toggleUngrouped = () => {
  if (!searching.value) ungroupedCollapsed.value = !ungroupedCollapsed.value
}

const folderMenuItems = folder => {
  const index = props.folders.findIndex(item => item.id === folder.id)
  return [
    { key: 'up', label: t('sidebar.moveFolderUp'), icon: 'ph-arrow-up', disabled: searching.value || index <= 0 },
    { key: 'down', label: t('sidebar.moveFolderDown'), icon: 'ph-arrow-down', disabled: searching.value || index < 0 || index >= props.folders.length - 1 },
    { key: 'rename', label: t('sidebar.renameFolder'), icon: 'ph-pencil-simple' },
    { key: 'delete', label: t('sidebar.deleteFolder'), icon: 'ph-trash', danger: true },
  ]
}

const onFolderAction = (key, folder) => {
  if (key === 'up') emit('move-folder', { id: folder.id, direction: -1 })
  else if (key === 'down') emit('move-folder', { id: folder.id, direction: 1 })
  else if (key === 'rename') emit('rename-folder', folder)
  else if (key === 'delete') emit('delete-folder', folder)
}

const onMoreAction = key => {
  if (key === 'new-folder') emit('new-folder')
  else if (key === 'import-opml') opmlInput.value?.click()
  else if (key === 'export-opml') emit('export-opml')
}

const indicatorFor = id => (dragOver.id === id && dragOver.type === 'row' ? dragOver.position : '')

const onOpmlSelected = event => {
  const file = event.target.files?.[0]
  if (file) emit('import-opml', file)
  event.target.value = ''
}

const onDragStart = id => {
  dragFeedId.value = id
}

const onDragEnd = () => {
  dragFeedId.value = null
  dragOver.type = ''
  dragOver.id = null
  dragOver.position = ''
}

const onRowDragOver = ({ id, position }) => {
  if (!dragFeedId.value || dragFeedId.value === id) return
  dragOver.type = 'row'
  dragOver.id = id
  dragOver.position = position
}

const onFolderDragOver = id => {
  if (!dragFeedId.value) return
  dragOver.type = 'folder'
  dragOver.id = id
  dragOver.position = ''
}

const onUngroupedDragOver = () => {
  if (!dragFeedId.value) return
  dragOver.type = 'ungrouped'
  dragOver.id = null
  dragOver.position = ''
}

const feedsInFolder = folderId =>
  folderId === null
    ? props.feeds.filter(feed => !feed.folder_id || !props.folders.some(folder => folder.id === feed.folder_id))
    : props.feeds.filter(feed => feed.folder_id === folderId)

// 拖拽结束后把目标分组的完整顺序发给后端
const emitOrder = (folderId, orderedFeeds) => {
  const items = orderedFeeds.map((feed, index) => ({
    id: feed.id,
    folder_id: folderId,
    sort_order: index + 1,
  }))
  if (items.length) emit('reorder', items)
}

const onRowDrop = targetId => {
  const draggedId = dragFeedId.value
  if (!draggedId || draggedId === targetId) return onDragEnd()

  const target = props.feeds.find(feed => feed.id === targetId)
  if (!target) return onDragEnd()

  const folderId = target.folder_id && props.folders.some(f => f.id === target.folder_id) ? target.folder_id : null
  const list = feedsInFolder(folderId).filter(feed => feed.id !== draggedId)
  const dragged = props.feeds.find(feed => feed.id === draggedId)
  const index = list.findIndex(feed => feed.id === targetId)
  const insertAt = dragOver.position === 'bottom' ? index + 1 : index
  list.splice(insertAt, 0, dragged)

  emitOrder(folderId, list)
  onDragEnd()
}

const onFolderDrop = folderId => {
  const draggedId = dragFeedId.value
  if (!draggedId) return onDragEnd()
  const list = feedsInFolder(folderId).filter(feed => feed.id !== draggedId)
  const dragged = props.feeds.find(feed => feed.id === draggedId)
  list.push(dragged)
  emitOrder(folderId, list)
  onDragEnd()
}

const onUngroupedDrop = () => onFolderDrop(null)
</script>

<style scoped>
.icon-btn {
  display: inline-flex;
  width: 1.75rem;
  height: 1.75rem;
  align-items: center;
  justify-content: center;
  border-radius: 0.5rem;
  transition: background-color 0.15s ease, color 0.15s ease;
}

.icon-btn:hover {
  background-color: rgb(0 0 0 / 0.05);
}

.dark .icon-btn:hover {
  background-color: rgb(255 255 255 / 0.08);
}
</style>
