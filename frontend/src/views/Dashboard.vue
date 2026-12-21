<template>
  <div class="flex app-viewport bg-gray-100 dark:bg-neutral-950 relative overflow-hidden">
    <!-- 移动端侧边栏遮罩 -->
    <div v-if="sidebarOpen" class="fixed inset-0 bg-black/50 z-20 md:hidden" @click="sidebarOpen = false"></div>

    <Sidebar :feeds="feeds" :folders="folders"
             :selected-feed-id="prefs.selectedFeedId"
             :selected-folder-id="prefs.selectedFolderId"
             :starred-only="prefs.starredOnly"
             :status-panel-active="false"
             :counts="counts"
             :select-mode="selectMode"
             :selected-ids="selectedIds"
             :open="sidebarOpen"
             @select-all="selectCollection('all')"
             @select-starred="selectCollection('starred')"
             @select-feed="selectFeed"
             @select-folder="selectFolder"
             @open-status="openStatusPanel"
             @add-feed="showAddModal = true"
             @import-opml="importOpml"
             @export-opml="exportOpml"
             @edit-feed="openEditFeed"
             @delete-feed="deleteFeed"
             @new-folder="openCreateFolder"
             @rename-folder="openRenameFolder"
             @delete-folder="deleteFolder"
             @move-folder="moveFolder"
             @toggle-select-mode="toggleSelectMode"
             @toggle-select="toggleSelected"
             @select-all-feeds="selectAllFeeds"
             @batch="runBatch"
             @reorder="saveOrder" />

    <main class="flex-1 flex flex-col h-full w-full min-w-0">
      <AppHeader ref="headerRef"
                 :title="currentTitle"
                 :keyword="keywordInput"
                 :filter-status="prefs.filterStatus"
                 :starred-only="prefs.starredOnly"
                 :sort-order="prefs.sortOrder"
                 :time-range="prefs.timeRange"
                 :view-mode="prefs.viewMode"
                 :grouped="prefs.grouped"
                 :refreshing="refreshing"
                 :result-info="resultInfo"
                 @update:keyword="onKeywordInput"
                 @set-filter="setFilter"
                 @toggle-starred="toggleStarredOnly"
                 @set-sort="setSort"
                 @set-range="setRange"
                 @set-view="setViewMode"
                 @toggle-grouped="toggleGrouped"
                 @toggle-sidebar="sidebarOpen = true"
                 @refresh="refreshAll"
                 @mark-all-read="markAllRead"
                 @open-status="openStatusPanel"
                 @open-settings="openSettingsPanel"
                 @logout="logout" />

      <div ref="containerRef" class="flex-1 overflow-y-auto p-3 md:p-6" @scroll="onScroll">
        <!-- 失效订阅的替代链接提示 -->
        <div v-if="activeSuggestion"
             class="max-w-4xl mx-auto mb-4 p-4 bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-700 rounded-lg shadow-sm">
          <div class="flex items-start gap-3">
            <i class="ph ph-lightbulb text-amber-500 text-xl shrink-0 mt-0.5"></i>
            <div class="flex-1 min-w-0">
              <p class="text-sm font-medium text-amber-800 dark:text-amber-200 mb-1">检测到可能的新订阅链接</p>
              <p class="text-xs text-amber-600 dark:text-amber-300 truncate mb-1">原始链接：<span class="line-through">{{ activeSuggestion.url }}</span></p>
              <p class="text-xs text-amber-700 dark:text-amber-200 truncate">建议替换：<span class="font-mono">{{ activeSuggestion.suggested_url }}</span></p>
            </div>
            <div class="flex items-center gap-2 shrink-0">
              <button class="px-3 py-1.5 text-xs font-medium bg-amber-500 text-white rounded-md hover:bg-amber-600 flex items-center gap-1"
                      :disabled="applyingSuggest" @click="applySuggestion(activeSuggestion.id)">
                <i :class="['ph', applyingSuggest ? 'ph-spinner animate-spin' : 'ph-check-circle']"></i>一键替换
              </button>
              <button class="text-amber-400 hover:text-amber-600 p-1" title="忽略" @click="dismissSuggestion(activeSuggestion.id)">
                <i class="ph ph-x"></i>
              </button>
            </div>
          </div>
        </div>

        <ArticleList :articles="articles"
                     :loading="articlesLoading"
                     :view-mode="prefs.viewMode"
                     :grouped="prefs.grouped"
                     :keyword="prefs.keyword"
                     :filter-status="prefs.filterStatus"
                     :starred-only="prefs.starredOnly"
                     :time-range="prefs.timeRange"
                     :page="prefs.page"
                     :has-more="hasMore"
                     :total="total"
                     :limit="GROUPED_LIMIT"
                     :selected-id="selectedArticle ? selectedArticle.id : null"
                     @opened="onArticleOpened"
                     @star="toggleStar"
                     @toggle-read="toggleRead"
                     @change-page="changePage" />
      </div>
    </main>

    <AddFeedModal :open="showAddModal" :loading="addLoading"
                  @close="showAddModal = false" @submit="addFeed" />

    <EditFeedModal :open="showEditModal" :feed="editingFeed" :folders="folders" :loading="editLoading"
                   @close="showEditModal = false" @save="saveFeed" @apply-suggest="applySuggestion" />

    <FolderPromptModal :open="showFolderModal" :title="folderModalMode === 'rename' ? '重命名分组' : '新建分组'"
                       :initial="folderModalTarget ? folderModalTarget.name : ''"
                       :loading="folderSaving"
                       @close="showFolderModal = false" @submit="saveFolder" />

    <StatusPanel :open="showStatusPanel" :loading="statusLoading" :refreshing="refreshing" :data="statusData"
                 @close="showStatusPanel = false"
                 @refresh-all="refreshAll"
                 @refresh-feed="refreshFeed"
                 @apply-suggest="applySuggestion"
                 @edit="openEditFeed"
                 @delete="deleteFeed"
                 @cleanup="cleanup"
                 @open-settings="openSettingsPanel" />

    <SettingsModal :open="showSettingsPanel" :saving="settingsSaving" :cleaning="cleaning"
                   :data="settingsData"
                   @close="showSettingsPanel = false"
                   @save="saveSettings"
                   @cleanup="cleanup" />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { feedsApi, foldersApi, articlesApi, maintenanceApi, settingsApi, downloadOpml, errMsg } from '../api'
import { useToast } from '../composables/useToast'
import { useUiState } from '../composables/useUiState'
import { useKeyboard } from '../composables/useKeyboard'
import { openExternal } from '../utils/format'

import Sidebar from '../components/Sidebar.vue'
import AppHeader from '../components/AppHeader.vue'
import ArticleList from '../components/ArticleList.vue'
import AddFeedModal from '../components/AddFeedModal.vue'
import EditFeedModal from '../components/EditFeedModal.vue'
import FolderPromptModal from '../components/FolderPromptModal.vue'
import StatusPanel from '../components/StatusPanel.vue'
import SettingsModal from '../components/SettingsModal.vue'

const GROUPED_LIMIT = 300
// 侧边栏未读计数轮询间隔（页面隐藏时暂停）
const SIDEBAR_SYNC_MS = 30000

const router = useRouter()
const toast = useToast()
const { prefs, saveScroll, getScroll } = useUiState()

const feeds = ref([])
const folders = ref([])
const articles = ref([])
const total = ref(0)
const hasMore = ref(false)
const articlesLoading = ref(false)
const refreshing = ref(false)
const sidebarOpen = ref(false)

let sidebarTimer = null
let sidebarSyncing = false
let pendingWrites = 0

const statusData = ref(null)
const statusSummary = ref(null)
const statusLoading = ref(false)
const showStatusPanel = ref(false)
const applyingSuggest = ref(false)
const dismissedSuggestions = ref(new Set())

const settingsData = ref(null)
const showSettingsPanel = ref(false)
const settingsSaving = ref(false)
const cleaning = ref(false)

const selectMode = ref(false)
const selectedIds = ref([])

const showAddModal = ref(false)
const addLoading = ref(false)
const showEditModal = ref(false)
const editingFeed = ref(null)
const editLoading = ref(false)
const showFolderModal = ref(false)
const folderModalMode = ref('create')
const folderModalTarget = ref(null)
const folderSaving = ref(false)

const containerRef = ref(null)
const headerRef = ref(null)
const selectedIndex = ref(-1)
const keywordInput = ref(prefs.keyword)

// ---------- 集合 / 标题 ----------
const currentTitle = computed(() => {
  if (prefs.starredOnly) return '收藏'
  if (prefs.selectedFolderId) {
    const folder = folders.value.find(f => f.id === prefs.selectedFolderId)
    return folder ? folder.name : '分组'
  }
  if (prefs.selectedFeedId) {
    const feed = feeds.value.find(f => f.id === prefs.selectedFeedId)
    return feed ? (feed.display_title || feed.title || feed.url) : '未知订阅源'
  }
  return '全部文章'
})

const resultInfo = computed(() => {
  const parts = [`共 ${total.value} 篇`]
  if (prefs.keyword) parts.push(`匹配「${prefs.keyword}」`)
  if (prefs.filterStatus === 'unread') parts.push('仅未读')
  else if (prefs.filterStatus === 'read') parts.push('仅已读')
  if (prefs.starredOnly) parts.push('仅收藏')
  const rangeLabel = { today: '今天', '3d': '近 3 天', '7d': '近 7 天' }[prefs.timeRange]
  if (rangeLabel) parts.push(rangeLabel)
  return parts.join(' · ')
})

const counts = computed(() => {
  const unread = feeds.value.reduce((sum, feed) => sum + (feed.unread_count || 0), 0)
  const ungrouped = feeds.value
    .filter(feed => !feed.folder_id)
    .reduce((sum, feed) => sum + (feed.unread_count || 0), 0)
  return {
    all: feeds.value.length,
    unread,
    ungrouped,
    starred: statusSummary.value?.starred || 0,
    failed: feeds.value.filter(feed => feed.is_failed).length,
  }
})

const selectedArticle = computed(() => articles.value[selectedIndex.value] || null)

const activeSuggestion = computed(() => {
  const feed = feeds.value.find(f => f.id === prefs.selectedFeedId)
  if (!feed || !feed.is_failed || !feed.suggested_url) return null
  if (dismissedSuggestions.value.has(feed.id)) return null
  return feed
})

// ---------- 数据加载 ----------
const loadFeeds = async () => {
  const res = await feedsApi.list()
  if (res.data.code === 200) feeds.value = res.data.data || []
}

const loadFolders = async () => {
  const res = await foldersApi.list()
  if (res.data.code === 200) folders.value = res.data.data || []
}

const loadStatus = async () => {
  statusLoading.value = true
  try {
    const res = await feedsApi.status()
    if (res.data.code === 200) {
      statusData.value = res.data.data
      statusSummary.value = res.data.data.summary
    }
  } catch (e) {
    if (showStatusPanel.value) toast.error(errMsg(e, '读取状态失败'))
  } finally {
    statusLoading.value = false
  }
}

// 后台定时抓取或其它标签页产生新未读时，无需手动刷新就能同步侧边栏计数。
// 只刷新订阅/分组数据，不重载文章列表，避免打断阅读与滚动位置。
const syncSidebar = async () => {
  if (sidebarSyncing || refreshing.value || pendingWrites > 0) return
  sidebarSyncing = true
  try {
    await Promise.all([loadFeeds(), loadFolders()])
  } catch (e) {
    // 轮询失败保持旧数据，下一轮再试
  } finally {
    sidebarSyncing = false
  }
}

const onVisibilityChange = () => {
  if (!document.hidden) syncSidebar()
}

// 第 page 页用哪个游标请求：第 1 页没有游标，其余页取上一页末尾记录的游标
const cursorForPage = page => (page > 1 ? prefs.pageCursors[page - 1] || '' : '')

const queryParams = () => {
  const params = {
    page: prefs.page,
    size: prefs.grouped ? GROUPED_LIMIT : prefs.pageSize,
    read_status: prefs.filterStatus,
    sort: prefs.sortOrder,
    range: prefs.timeRange,
  }
  const cursor = cursorForPage(prefs.page)
  if (cursor) params.cursor = cursor
  if (prefs.keyword) params.q = prefs.keyword
  if (prefs.starredOnly) params.starred = 'true'
  if (prefs.selectedFeedId) params.feed_id = prefs.selectedFeedId
  if (prefs.selectedFolderId) params.folder_id = prefs.selectedFolderId
  if (prefs.grouped) params.group = 'feed'
  return params
}

const loadArticles = async () => {
  // 游标丢失（本地缓存被清空、或页码是从旧版本缓存恢复的）时回到第一页
  if (!prefs.grouped && prefs.page > 1 && !cursorForPage(prefs.page)) {
    prefs.page = 1
  }
  articlesLoading.value = true
  try {
    const res = await articlesApi.list(queryParams())
    if (res.data.code === 200) {
      const data = res.data.data || {}
      const list = data.articles || []
      // 页码是从本地缓存恢复的，而数据可能已经变了（清理、删源、全部读完），
      // 此时游标指向的位置已经不存在。回到第一页，改 prefs.page 会触发 watch 重新加载。
      if (!prefs.grouped && prefs.page > 1 && list.length === 0) {
        prefs.page = 1
        prefs.pageCursors = []
        return
      }
      articles.value = list
      total.value = data.total_articles || 0
      if (!prefs.grouped) {
        // 记录"下一页"的游标并丢弃更后面的旧游标，翻页时只依赖游标、不再用 offset
        const cursors = prefs.pageCursors.slice(0, prefs.page)
        cursors[prefs.page] = data.next_cursor || ''
        prefs.pageCursors = cursors
        hasMore.value = !!data.next_cursor
      }
      selectedIndex.value = articles.value.length ? 0 : -1
      await nextTick()
      if (containerRef.value) containerRef.value.scrollTop = getScroll(scrollKey.value)
    }
  } catch (e) {
    toast.error(errMsg(e, '加载文章失败'))
  } finally {
    articlesLoading.value = false
  }
}

const reloadAll = async () => {
  await Promise.all([loadFeeds(), loadFolders()])
  // 订阅被删除后回到「全部文章」
  if (prefs.selectedFeedId && !feeds.value.some(f => f.id === prefs.selectedFeedId)) {
    prefs.selectedFeedId = null
  }
  if (prefs.selectedFolderId && !folders.value.some(f => f.id === prefs.selectedFolderId)) {
    prefs.selectedFolderId = null
  }
  await loadArticles()
}

// ---------- 滚动位置记忆 ----------
const scrollKey = computed(() =>
  JSON.stringify([
    prefs.selectedFeedId, prefs.selectedFolderId, prefs.starredOnly,
    prefs.filterStatus, prefs.sortOrder, prefs.timeRange, prefs.keyword,
    prefs.viewMode, prefs.grouped, prefs.page,
  ])
)

const onScroll = () => {
  if (!containerRef.value) return
  saveScroll(scrollKey.value, containerRef.value.scrollTop)
}

// ---------- 筛选与视图 ----------
const filterSignature = computed(() =>
  JSON.stringify([
    prefs.selectedFeedId, prefs.selectedFolderId, prefs.starredOnly,
    prefs.filterStatus, prefs.sortOrder, prefs.timeRange, prefs.keyword, prefs.grouped,
  ])
)

watch([filterSignature, () => prefs.page], ([signature], [previous]) => {
  if (signature !== previous) {
    prefs.page = 1
    // 筛选条件变了，旧游标链失效，必须从头开始
    prefs.pageCursors = []
  }
  loadArticles()
})

let keywordTimer = null
const onKeywordInput = value => {
  keywordInput.value = value
  clearTimeout(keywordTimer)
  keywordTimer = setTimeout(() => {
    prefs.keyword = value.trim()
  }, 300)
}

const selectCollection = collection => {
  sidebarOpen.value = false
  if (collection === 'starred') {
    prefs.starredOnly = true
  } else {
    prefs.starredOnly = false
    prefs.selectedFeedId = null
    prefs.selectedFolderId = null
  }
}

const selectFeed = id => {
  prefs.starredOnly = false
  prefs.selectedFolderId = null
  prefs.selectedFeedId = id
  sidebarOpen.value = false
}

const selectFolder = id => {
  prefs.starredOnly = false
  prefs.selectedFeedId = null
  prefs.selectedFolderId = id
  sidebarOpen.value = false
}

const setFilter = value => { prefs.filterStatus = value }
const setSort = value => { prefs.sortOrder = value }
const setRange = value => { prefs.timeRange = value }
const setViewMode = value => { prefs.viewMode = value }
const toggleGrouped = () => { prefs.grouped = !prefs.grouped }
const toggleStarredOnly = () => { prefs.starredOnly = !prefs.starredOnly }

const changePage = page => {
  if (page < 1 || page === prefs.page) return
  // 只能向后翻到已经拿到游标的页；没有游标说明已经到底了
  if (page > prefs.page && !cursorForPage(page)) return
  prefs.page = page
  nextTick(() => {
    if (containerRef.value) containerRef.value.scrollTop = 0
  })
}

// ---------- 文章操作 ----------
const onArticleOpened = article => {
  // 卡片本身是 <a>，浏览器已经打开新标签，这里只同步已读状态
  markAsRead(article)
}

const markAsRead = async article => {
  if (article.is_read) return
  article.is_read = true
  const feed = feeds.value.find(f => f.id === article.feed_id)
  if (feed && feed.unread_count > 0) feed.unread_count -= 1
  try {
    pendingWrites++
    await articlesApi.markRead(article.id)
  } catch (e) { /* 静默失败，下次刷新会纠正 */ } finally { pendingWrites-- }
}

const toggleRead = async article => {
  const nextRead = !article.is_read
  article.is_read = nextRead
  const feed = feeds.value.find(f => f.id === article.feed_id)
  if (feed) {
    if (nextRead) feed.unread_count = Math.max(0, (feed.unread_count || 0) - 1)
    else feed.unread_count = (feed.unread_count || 0) + 1
  }
  try {
    pendingWrites++
    if (nextRead) await articlesApi.markRead(article.id)
    else await articlesApi.markUnread(article.id)
    if (!nextRead && prefs.filterStatus === 'read') loadArticles()
  } catch (e) {
    toast.error(errMsg(e, '更新阅读状态失败'))
  } finally {
    pendingWrites--
  }
}

const toggleStar = async article => {
  const nextStarred = !article.is_starred
  article.is_starred = nextStarred
  if (statusSummary.value) {
    statusSummary.value.starred = Math.max(0, (statusSummary.value.starred || 0) + (nextStarred ? 1 : -1))
  }
  try {
    if (nextStarred) await articlesApi.star(article.id)
    else await articlesApi.unstar(article.id)
    if (prefs.starredOnly && !nextStarred) loadArticles()
  } catch (e) {
    article.is_starred = !nextStarred
    toast.error(errMsg(e, '收藏失败'))
  }
}

const markAllRead = async () => {
  const ok = await toast.confirm({
    title: '标记全部已读',
    message: '将把当前筛选范围内的所有未读文章标记为已读，确定继续？',
    confirmText: '标记已读',
  })
  if (!ok) return

  try {
    const params = { ...queryParams() }
    delete params.page
    delete params.size
    delete params.group
    delete params.cursor
    const res = await articlesApi.markAllRead(params)
    toast.success(res.data.message || '已标记为已读')
    articles.value.forEach(article => { article.is_read = true })
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, '操作失败'))
  }
}

// ---------- 订阅管理 ----------
const addFeed = async url => {
  addLoading.value = true
  try {
    const res = await feedsApi.add(url)
    toast.success(res.data.message || '订阅添加成功')
    showAddModal.value = false
    await reloadAll()
    if (res.data.data?.id) {
      selectFeed(res.data.data.id)
    }
  } catch (e) {
    toast.error(errMsg(e, '添加失败'))
  } finally {
    addLoading.value = false
  }
}

const openEditFeed = feed => {
  const full = feeds.value.find(f => f.id === feed.id) || feed
  editingFeed.value = full
  showStatusPanel.value = false
  showEditModal.value = true
}

const saveFeed = async payload => {
  editLoading.value = true
  try {
    const changes = { custom_title: payload.custom_title }
    if (payload.url && payload.url !== payload.original_url) changes.url = payload.url
    await feedsApi.update(payload.id, changes)

    if (payload.folder_id !== payload.original_folder_id) {
      await feedsApi.batch({ action: 'move', ids: [payload.id], move_to: payload.folder_id })
    }

    toast.success('保存成功')
    showEditModal.value = false
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, '保存失败'))
  } finally {
    editLoading.value = false
  }
}

const deleteFeed = async feed => {
  const name = feed.display_title || feed.title || feed.url
  const ok = await toast.confirm({
    title: '删除订阅',
    message: `确定删除「${name}」吗？该订阅下的所有文章都会一并删除，且不可恢复。`,
    confirmText: '删除',
    danger: true,
  })
  if (!ok) return

  try {
    await feedsApi.remove(feed.id)
    toast.success('订阅已删除')
    showStatusPanel.value = false
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, '删除失败'))
  }
}

const refreshFeed = async id => {
  try {
    const res = await feedsApi.batch({ action: 'refresh', ids: [id] })
    const summary = res.data.data?.summary
    toast.success(summary ? `刷新完成：新增 ${summary.new_articles} 篇` : '刷新完成')
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, '刷新失败'))
  }
}

const refreshAll = async () => {
  refreshing.value = true
  try {
    const res = await maintenanceApi.fetchAll()
    const summary = res.data.data
    if (summary && summary.total) {
      let message = `${res.data.message}：成功 ${summary.succeeded}，失败 ${summary.failed}，新增 ${summary.new_articles} 篇`
      if (summary.skipped_old > 0) message += `（跳过 ${summary.skipped_old} 篇超期或已删除）`
      summary.failed > 0 ? toast.warn(message) : toast.success(message)
    } else {
      toast.info(res.data.message || '暂无订阅源')
    }
    await reloadAll()
    if (showStatusPanel.value) await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, '更新失败'))
  } finally {
    refreshing.value = false
  }
}

const openStatusPanel = async () => {
  sidebarOpen.value = false
  showStatusPanel.value = true
  await loadStatus()
}

const applySuggestion = async id => {
  applyingSuggest.value = true
  try {
    const res = await feedsApi.applySuggest(id)
    toast.success(res.data.message || '已替换链接')
    dismissedSuggestions.value.delete(id)
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, '替换失败'))
  } finally {
    applyingSuggest.value = false
  }
}

const dismissSuggestion = id => {
  dismissedSuggestions.value.add(id)
}

// ---------- 设置 ----------
const loadSettings = async () => {
  try {
    const res = await settingsApi.get()
    if (res.data.code === 200) settingsData.value = res.data.data
  } catch (e) {
    if (showSettingsPanel.value) toast.error(errMsg(e, '读取设置失败'))
  }
}

const openSettingsPanel = async () => {
  sidebarOpen.value = false
  showStatusPanel.value = false
  showSettingsPanel.value = true
  await loadSettings()
}

const saveSettings = async payload => {
  settingsSaving.value = true
  try {
    const res = await settingsApi.update(payload)
    toast.success(res.data.message || '设置已保存')
    showSettingsPanel.value = false
    await loadSettings()
  } catch (e) {
    toast.error(errMsg(e, '保存设置失败'))
  } finally {
    settingsSaving.value = false
  }
}

const cleanup = async ({ days, scope } = {}) => {
  const retentionDays = days ?? settingsData.value?.settings?.retention_days ?? 0
  const retentionScope = scope ?? settingsData.value?.settings?.retention_scope ?? 'read'

  if (!retentionDays) {
    toast.warn('保留天数为 0（不自动清理），请先设置保留天数再清理')
    return
  }

  const scopeLabel = retentionScope === 'all' ? '所有超过' : '已读且超过'
  const ok = await toast.confirm({
    title: '清理历史文章',
    message: `将删除「${scopeLabel} ${retentionDays} 天」的文章（收藏不会被删除）。删除后再次更新不会把它们加回来，确定继续？`,
    confirmText: '开始清理',
    danger: true,
  })
  if (!ok) return

  cleaning.value = true
  try {
    const res = await maintenanceApi.cleanup(retentionDays, retentionScope)
    toast.success(res.data.message || '清理完成')
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, '清理失败'))
  } finally {
    cleaning.value = false
  }
}

// ---------- 分组 ----------
const openCreateFolder = () => {
  folderModalMode.value = 'create'
  folderModalTarget.value = null
  showFolderModal.value = true
}

const openRenameFolder = folder => {
  folderModalMode.value = 'rename'
  folderModalTarget.value = folder
  showFolderModal.value = true
}

const saveFolder = async name => {
  folderSaving.value = true
  try {
    if (folderModalMode.value === 'rename' && folderModalTarget.value) {
      await foldersApi.update(folderModalTarget.value.id, { name })
      toast.success('分组已重命名')
    } else {
      await foldersApi.create(name)
      toast.success('分组已创建')
    }
    showFolderModal.value = false
    await loadFolders()
    await loadFeeds()
  } catch (e) {
    toast.error(errMsg(e, '保存失败'))
  } finally {
    folderSaving.value = false
  }
}

const deleteFolder = async folder => {
  const feedCount = feeds.value.filter(feed => feed.folder_id === folder.id).length
  const ok = await toast.confirm({
    title: '删除分组',
    message: feedCount > 0
      ? `分组「${folder.name}」将被删除，其中 ${feedCount} 个订阅会移到「未分组」（订阅本身不会被删除）。`
      : `确定删除空分组「${folder.name}」吗？`,
    confirmText: '删除分组',
    danger: true,
  })
  if (!ok) return

  try {
    await foldersApi.remove(folder.id)
    toast.success('分组已删除')
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, '删除失败'))
  }
}

const moveFolder = async ({ id, direction }) => {
  const ids = folders.value.map(folder => folder.id)
  const index = ids.indexOf(id)
  const target = index + direction
  if (index < 0 || target < 0 || target >= ids.length) return
  const next = [...ids]
  next.splice(index, 1)
  next.splice(target, 0, id)
  try {
    await foldersApi.reorder(next)
    await loadFolders()
  } catch (e) {
    toast.error(errMsg(e, '调整顺序失败'))
  }
}

// ---------- 批量操作 ----------
const toggleSelectMode = () => {
  selectMode.value = !selectMode.value
  selectedIds.value = []
}

const toggleSelected = id => {
  const index = selectedIds.value.indexOf(id)
  if (index >= 0) selectedIds.value.splice(index, 1)
  else selectedIds.value.push(id)
}

// 侧边栏搜索时「全选」只作用于当前过滤出的订阅，隐藏项保持原有选择
const selectAllFeeds = ids => {
  const targets = Array.isArray(ids) ? ids : feeds.value.map(feed => feed.id)
  if (!targets.length) return
  const allSelected = targets.every(id => selectedIds.value.includes(id))
  if (allSelected) {
    const remove = new Set(targets)
    selectedIds.value = selectedIds.value.filter(id => !remove.has(id))
  } else {
    const next = new Set(selectedIds.value)
    targets.forEach(id => next.add(id))
    selectedIds.value = Array.from(next)
  }
}

const runBatch = async ({ action, move_to }) => {
  if (!selectedIds.value.length) {
    toast.warn('请先选择订阅')
    return
  }

  const ids = [...selectedIds.value]

  if (action === 'delete') {
    const ok = await toast.confirm({
      title: '批量删除订阅',
      message: `将删除 ${ids.length} 个订阅及其全部文章，且不可恢复。`,
      confirmText: '删除',
      danger: true,
    })
    if (!ok) return
  }

  try {
    const res = await feedsApi.batch({ action, ids, move_to })
    const summary = res.data.data?.summary
    let message = res.data.message || '操作完成'
    if (summary) message += `：新增 ${summary.new_articles} 篇`
    toast.success(message)
    if (action === 'delete') toggleSelectMode()
    await reloadAll()
    if (showStatusPanel.value) await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, '操作失败'))
  }
}

const saveOrder = async items => {
  try {
    await feedsApi.reorder(items)
    await loadFeeds()
  } catch (e) {
    toast.error(errMsg(e, '保存顺序失败'))
    await loadFeeds()
  }
}

// ---------- OPML ----------
const importOpml = async file => {
  const formData = new FormData()
  formData.append('file', file)
  try {
    const res = await feedsApi.importOpml(formData)
    toast.success(res.data.message || '导入完成')
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, '导入失败'))
  }
}

const exportOpml = async () => {
  try {
    await downloadOpml()
    toast.success('已导出 OPML')
  } catch (e) {
    toast.error(errMsg(e, '导出失败'))
  }
}

const logout = async () => {
  const ok = await toast.confirm({ title: '退出登录', message: '确定要退出当前账号吗？', confirmText: '退出' })
  if (!ok) return
  localStorage.removeItem('rss_token')
  router.push('/login')
}

// ---------- 键盘快捷键 ----------
const anyModalOpen = () =>
  showAddModal.value || showEditModal.value || showFolderModal.value ||
  showStatusPanel.value || showSettingsPanel.value || !!toast.state.confirm

const scrollSelectedIntoView = () => {
  nextTick(() => {
    const element = containerRef.value?.querySelector(`[data-article-index="${selectedIndex.value}"]`)
    if (element) element.scrollIntoView({ block: 'nearest' })
  })
}

const moveSelection = delta => {
  if (!articles.value.length) return
  const next = Math.min(Math.max(selectedIndex.value + delta, 0), articles.value.length - 1)
  selectedIndex.value = next
  scrollSelectedIntoView()
}

useKeyboard({
  enabled: () => !anyModalOpen(),
  onNext: () => moveSelection(1),
  onPrev: () => moveSelection(-1),
  onFirst: () => { selectedIndex.value = 0; scrollSelectedIntoView() },
  onLast: () => { selectedIndex.value = articles.value.length - 1; scrollSelectedIntoView() },
  onOpen: () => {
    const article = selectedArticle.value
    if (article) {
      markAsRead(article)
      openExternal(article.link)
    }
  },
  onToggleRead: () => { if (selectedArticle.value) toggleRead(selectedArticle.value) },
  onStar: () => { if (selectedArticle.value) toggleStar(selectedArticle.value) },
  onRefresh: () => refreshAll(),
  onSearch: () => headerRef.value?.focusSearch(),
  onEscape: () => {
    if (showSettingsPanel.value) showSettingsPanel.value = false
    else if (showStatusPanel.value) showStatusPanel.value = false
    else if (showAddModal.value) showAddModal.value = false
    else if (showEditModal.value) showEditModal.value = false
    else if (showFolderModal.value) showFolderModal.value = false
    else if (selectMode.value) toggleSelectMode()
    else if (sidebarOpen.value) sidebarOpen.value = false
  },
})

onMounted(async () => {
  await Promise.all([loadFeeds(), loadFolders()])
  await loadArticles()
  loadStatus()
  loadSettings()
  document.addEventListener('visibilitychange', onVisibilityChange)
  sidebarTimer = setInterval(() => {
    if (!document.hidden) syncSidebar()
  }, SIDEBAR_SYNC_MS)
})

onBeforeUnmount(() => {
  if (sidebarTimer) clearInterval(sidebarTimer)
  sidebarTimer = null
  document.removeEventListener('visibilitychange', onVisibilityChange)
})
</script>
