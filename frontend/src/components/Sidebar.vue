<template>
  <aside :class="['w-64 shrink-0 bg-gray-50 dark:bg-gray-800 border-r border-gray-200 dark:border-gray-700 flex flex-col z-30 sidebar-transition h-full safe-bottom',
                  'absolute left-0 md:static',
                  open ? 'translate-x-0' : '-translate-x-full md:translate-x-0']">

    <!-- 顶部：标题与操作 -->
    <div class="p-3 border-b border-gray-200 dark:border-gray-700 flex items-center justify-between gap-1">
      <span class="font-bold text-gray-700 dark:text-gray-200 text-sm">
        订阅 <span class="text-gray-400 font-normal">({{ feeds.length }})</span>
      </span>
      <div class="flex items-center gap-0.5">
        <button class="icon-btn text-blue-600 dark:text-blue-400" title="添加订阅" @click="emit('add-feed')">
          <i class="ph ph-plus-circle text-lg"></i>
        </button>
        <button class="icon-btn text-emerald-600 dark:text-emerald-400" title="新建分组" @click="emit('new-folder')">
          <i class="ph ph-folder-plus text-lg"></i>
        </button>
        <button class="icon-btn text-green-600 dark:text-green-400" title="导出 OPML" @click="emit('export-opml')">
          <i class="ph ph-download-simple text-lg"></i>
        </button>
        <button class="icon-btn text-orange-600 dark:text-orange-400" title="导入 OPML" @click="$refs.opmlInput.click()">
          <i class="ph ph-upload-simple text-lg"></i>
        </button>
        <button class="icon-btn" :class="selectMode ? 'text-blue-600 dark:text-blue-400' : 'text-gray-500 dark:text-gray-400'"
                :title="selectMode ? '退出多选' : '批量管理订阅'" @click="emit('toggle-select-mode')">
          <i class="ph ph-check-square text-lg"></i>
        </button>
      </div>
    </div>

    <input ref="opmlInput" type="file" accept=".opml,.xml" class="hidden" @change="onOpmlSelected">

    <!-- 列表 -->
    <div class="flex-1 min-h-0 overflow-y-auto p-2">
      <button class="nav-row" :class="isAllActive ? navActive : navIdle" @click="emit('select-all')">
        <i class="ph ph-list-dashes mr-2 text-lg"></i>
        <span class="flex-1 text-left">全部文章</span>
        <span v-if="counts.unread > 0" :class="isAllActive ? badgeActive : badgeIdle">{{ counts.unread }}</span>
      </button>

      <button class="nav-row" :class="isStarredActive ? navActive : navIdle" @click="emit('select-starred')">
        <i class="ph ph-star mr-2 text-lg"></i>
        <span class="flex-1 text-left">收藏</span>
        <span v-if="counts.starred > 0" :class="isStarredActive ? badgeActive : badgeIdle">{{ counts.starred }}</span>
      </button>

      <button class="nav-row" :class="statusPanelActive ? navActive : navIdle" @click="emit('open-status')">
        <i class="ph ph-activity mr-2 text-lg"></i>
        <span class="flex-1 text-left">抓取状态</span>
        <span v-if="counts.failed > 0" class="text-xs px-1.5 rounded-full bg-red-100 text-red-600 dark:bg-red-900 dark:text-red-200">
          {{ counts.failed }}
        </span>
      </button>

      <hr class="border-t border-gray-300 dark:border-gray-600 my-2 mx-1">

      <div v-if="feeds.length === 0" class="text-center text-gray-400 text-sm mt-4 px-2">
        还没有订阅源，点击右上角 + 添加
      </div>

      <!-- 分组 -->
      <div v-for="folder in folders" :key="folder.id" class="mb-1">
        <div class="group flex items-center gap-1 px-2 py-1.5 rounded-md cursor-pointer transition-colors"
             :class="[
               selectedFolderId === folder.id ? 'bg-blue-600 text-white' : 'hover:bg-gray-200 dark:hover:bg-gray-700 text-gray-700 dark:text-gray-200',
               dragOver.type === 'folder' && dragOver.id === folder.id ? 'ring-2 ring-blue-400' : '',
             ]"
             @click="emit('select-folder', folder.id)"
             @dragover.prevent="onFolderDragOver(folder.id)"
             @drop.prevent="onFolderDrop(folder.id)">
          <button class="p-0.5 shrink-0" @click.stop="toggleCollapse(folder.id)">
            <i :class="['ph text-sm', isCollapsed(folder.id) ? 'ph-caret-right' : 'ph-caret-down']"></i>
          </button>
          <span class="truncate flex-1 text-sm font-medium">{{ folder.name }}</span>
          <span v-if="folderUnread(folder.id) > 0" :class="selectedFolderId === folder.id ? badgeActive : badgeIdle">{{ folderUnread(folder.id) }}</span>
          <div class="hidden md:group-hover:flex items-center shrink-0">
            <button class="p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10" title="上移" @click.stop="emit('move-folder', { id: folder.id, direction: -1 })">
              <i class="ph ph-arrow-up text-sm"></i>
            </button>
            <button class="p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10" title="下移" @click.stop="emit('move-folder', { id: folder.id, direction: 1 })">
              <i class="ph ph-arrow-down text-sm"></i>
            </button>
            <button class="p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10" title="重命名分组" @click.stop="emit('rename-folder', folder)">
              <i class="ph ph-pencil-simple text-sm"></i>
            </button>
            <button class="p-0.5 rounded hover:bg-black/10 dark:hover:bg-white/10" title="删除分组" @click.stop="emit('delete-folder', folder)">
              <i class="ph ph-trash text-sm"></i>
            </button>
          </div>
        </div>

        <div v-if="!isCollapsed(folder.id)" class="mt-0.5 space-y-0.5 pl-1">
          <FeedRow v-for="feed in grouped.map.get(folder.id) || []" :key="feed.id"
                   :feed="feed"
                   :active="selectedFeedId === feed.id"
                   :selecting="selectMode"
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
      <div v-if="grouped.ungrouped.length > 0 || folders.length > 0" class="mb-1">
        <div class="flex items-center gap-1 px-2 py-1.5 rounded-md text-xs text-gray-500 dark:text-gray-400"
             :class="dragOver.type === 'ungrouped' ? 'ring-2 ring-blue-400' : ''"
             @dragover.prevent="onUngroupedDragOver"
             @drop.prevent="onUngroupedDrop">
          <i class="ph ph-folder-simple text-sm"></i>
          <span class="flex-1">未分组</span>
          <span v-if="counts.ungrouped > 0" :class="badgeIdle">{{ counts.ungrouped }}</span>
        </div>
        <div class="mt-0.5 space-y-0.5 pl-1">
          <FeedRow v-for="feed in grouped.ungrouped" :key="feed.id"
                   :feed="feed"
                   :active="selectedFeedId === feed.id"
                   :selecting="selectMode"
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
    </div>

    <!-- 多选操作栏 -->
    <BatchBar v-if="selectMode"
              :selected-count="selectedIds.length"
              :all-selected="selectedIds.length === feeds.length && feeds.length > 0"
              :folders="folders"
              @select-all="emit('select-all-feeds')"
              @clear="emit('toggle-select-mode')"
              @action="emit('batch', $event)" />

    <div v-else class="px-3 py-2 border-t border-gray-200 dark:border-gray-700 text-[11px] text-gray-400 dark:text-gray-500 leading-relaxed">
      快捷键：j/k 移动 · Enter 打开 · m 已读 · s 收藏 · / 搜索
    </div>
  </aside>
</template>

<script setup>
import { computed, reactive, ref } from 'vue'
import FeedRow from './FeedRow.vue'
import BatchBar from './BatchBar.vue'

const props = defineProps({
  feeds: { type: Array, default: () => [] },
  folders: { type: Array, default: () => [] },
  selectedFeedId: { type: Number, default: null },
  selectedFolderId: { type: Number, default: null },
  starredOnly: { type: Boolean, default: false },
  statusPanelActive: { type: Boolean, default: false },
  counts: { type: Object, default: () => ({ all: 0, unread: 0, starred: 0, ungrouped: 0, failed: 0 }) },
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
])

const navRow = 'w-full flex items-center px-3 py-2 rounded-md mb-0.5 text-sm transition-colors'
const navActive = `${navRow} bg-blue-600 text-white font-medium`
const navIdle = `${navRow} hover:bg-gray-200 dark:hover:bg-gray-700 text-gray-700 dark:text-gray-200`
const badgeActive = 'text-xs px-1.5 rounded-full min-w-[1.2rem] text-center bg-white text-blue-600'
const badgeIdle = 'text-xs px-1.5 rounded-full min-w-[1.2rem] text-center bg-blue-100 text-blue-600 dark:bg-blue-900 dark:text-blue-200'

const collapsed = ref(new Set())
const dragFeedId = ref(null)
const dragOver = reactive({ type: '', id: null, position: '' })

const isAllActive = computed(() => props.selectedFeedId === null && props.selectedFolderId === null && !props.starredOnly)
const isStarredActive = computed(() => props.starredOnly)

const grouped = computed(() => {
  const map = new Map(props.folders.map(folder => [folder.id, []]))
  const ungrouped = []
  props.feeds.forEach(feed => {
    if (feed.folder_id && map.has(feed.folder_id)) {
      map.get(feed.folder_id).push(feed)
    } else {
      ungrouped.push(feed)
    }
  })
  return { map, ungrouped }
})

const isCollapsed = id => collapsed.value.has(id)

// 分组未读数直接由订阅计算，阅读/标记已读后无需等接口刷新就能立即同步
const folderUnread = id =>
  (grouped.value.map.get(id) || []).reduce((sum, feed) => sum + (feed.unread_count || 0), 0)
const toggleCollapse = id => {
  const next = new Set(collapsed.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  collapsed.value = next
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
  padding: 0.25rem;
  border-radius: 0.25rem;
}

.icon-btn:hover {
  background-color: rgb(0 0 0 / 0.06);
}

:global(.dark) .icon-btn:hover {
  background-color: rgb(255 255 255 / 0.1);
}
</style>
