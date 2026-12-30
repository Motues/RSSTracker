<template>
  <div class="flex app-viewport bg-gray-100 dark:bg-neutral-950 relative overflow-hidden">
    <!-- 移动端侧边栏遮罩 -->
    <div v-if="sidebarOpen" class="fixed inset-0 bg-black/50 z-20 md:hidden" @click="sidebarOpen = false"></div>

    <Sidebar :feeds="feeds" :folders="folders"
             :saved-filters="savedFilters"
             :active-saved-filter-id="activeSavedFilterId"
             :selected-feed-id="prefs.selectedFeedId"
             :selected-folder-id="prefs.selectedFolderId"
             :starred-only="prefs.starredOnly"
             :status-panel-active="showStatusPanel"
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
             @import-opml="previewOpml"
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
             @reorder="saveOrder"
             @open-rules="openRules"
             @open-help="showShortcuts = true"
             @save-filter="openSaveFilter"
             @select-saved-filter="applySavedFilter"
             @delete-saved-filter="deleteSavedFilter" />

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
                 :refresh-progress="fetchProgressText"
                 :article-select-mode="articleSelectMode"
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
                 @open-help="showShortcuts = true"
                 @toggle-article-select="toggleArticleSelectMode"
                 @logout="logout" />

      <div ref="containerRef" class="flex-1 overflow-y-auto p-3 md:p-6" @scroll="onScroll">
        <!-- 失效订阅的替代链接提示 -->
        <div v-if="activeSuggestion"
             class="max-w-4xl mx-auto mb-4 p-4 bg-amber-50 dark:bg-amber-900/20 border border-amber-200 dark:border-amber-700 rounded-lg shadow-sm">
          <div class="flex items-start gap-3">
            <i class="ph ph-lightbulb text-amber-500 text-xl shrink-0 mt-0.5"></i>
            <div class="flex-1 min-w-0">
              <p class="text-sm font-medium text-amber-800 dark:text-amber-200 mb-1">{{ $t('dashboard.suggestion.title') }}</p>
              <p class="text-xs text-amber-600 dark:text-amber-300 truncate mb-1">{{ $t('dashboard.suggestion.original') }}<span class="line-through">{{ activeSuggestion.url }}</span></p>
              <p class="text-xs text-amber-700 dark:text-amber-200 truncate">{{ $t('dashboard.suggestion.suggested') }}<span class="font-mono">{{ activeSuggestion.suggested_url }}</span></p>
            </div>
            <div class="flex items-center gap-2 shrink-0">
              <button class="px-3 py-1.5 text-xs font-medium bg-amber-500 text-white rounded-md hover:bg-amber-600 flex items-center gap-1"
                      :disabled="applyingSuggest" @click="applySuggestion(activeSuggestion.id)">
                <i :class="['ph', applyingSuggest ? 'ph-spinner animate-spin' : 'ph-check-circle']"></i>{{ $t('dashboard.suggestion.apply') }}
              </button>
              <button class="text-amber-400 hover:text-amber-600 p-1" :title="$t('dashboard.suggestion.dismiss')" :aria-label="$t('dashboard.suggestion.dismiss')" @click="dismissSuggestion(activeSuggestion.id)">
                <i class="ph ph-x"></i>
              </button>
            </div>
          </div>
        </div>

        <ArticleBatchBar v-if="articleSelectMode"
                         :selected-count="selectedArticleIds.length"
                         :all-selected="articles.length > 0 && articles.every(item => selectedArticleIds.includes(item.id))"
                         @select-all="selectAllArticles"
                         @clear="toggleArticleSelectMode"
                         @action="runArticleBatch" />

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
                     :selected-id="selectedArticle ? selectedArticle.id : null"
                     :select-mode="articleSelectMode"
                     :selected-article-ids="selectedArticleIds"
                     @opened="onArticleOpened"
                     @star="toggleStar"
                     @toggle-read="toggleRead"
                     @toggle-select="toggleArticleSelected"
                     @mark-above-read="markAboveRead"
                     @change-page="changePage"
                     @load-more="loadMoreGrouped" />
      </div>
    </main>

    <AddFeedModal :open="showAddModal" :loading="addLoading"
                  @close="showAddModal = false" @submit="addFeed" />

    <EditFeedModal :open="showEditModal" :feed="editingFeed" :folders="folders" :loading="editLoading"
                   @close="showEditModal = false" @save="saveFeed" @apply-suggest="applySuggestion" />

    <FolderPromptModal :open="showFolderModal" :title="folderModalMode === 'rename' ? $t('folderModal.renameTitle') : $t('folderModal.createTitle')"
                       :initial="folderModalTarget ? folderModalTarget.name : ''"
                       :loading="folderSaving"
                       @close="showFolderModal = false" @submit="saveFolder" />

    <StatusPanel :open="showStatusPanel" :loading="statusLoading" :refreshing="refreshing" :cleaning="cleaning" :data="statusData"
                 :job="fetchJob"
                 :diagnostics="diagnostics"
                 :diagnostics-loading="diagnosticsLoading"
                 :test-results="testResults"
                 :testing-id="testingId"
                 :reprobing-id="reprobingId"
                 :resetting-id="resettingId"
                 @close="showStatusPanel = false"
                 @refresh-all="refreshAll"
                 @refresh-feed="refreshFeed"
                 @apply-suggest="applySuggestion"
                 @edit="openEditFeed"
                 @delete="deleteFeed"
                 @cleanup="cleanup"
                 @open-settings="openSettingsPanel"
                 @load-diagnostics="loadFeedDiagnostics"
                 @test-feed="testFeed"
                 @reprobe-feed="reprobeFeed"
                 @reset-failures="resetFeedFailures"
                 @retry-job="retryFetchJob" />

    <SettingsModal :open="showSettingsPanel" :saving="settingsSaving" :cleaning="cleaning"
                   :account-saving="accountSaving" :account-updated="accountUpdated"
                   :logging-out-all="loggingOutAll"
                   :data="settingsData"
                   :backup-exporting="backupExporting"
                   :backup-importing="backupImporting"
                   :tokens="apiTokens"
                   :token-creating="tokenCreating"
                   :tokens-deleting="tokensDeleting"
                   :created-token="createdToken"
                   @close="showSettingsPanel = false"
                   @save="saveSettings"
                   @cleanup="cleanup"
                   @save-account="saveAccount"
                   @logout-all="logoutAll"
                   @export-backup="exportBackup"
                   @import-backup="importBackup"
                   @create-token="createToken"
                   @delete-token="deleteToken"
                   @clear-created-token="createdToken = null" />

    <OpmlImportModal :open="showOpmlModal"
                     :loading="opmlPreviewLoading"
                     :data="opmlPreviewData"
                     :importing="opmlImporting"
                     @close="closeOpmlModal"
                     @confirm="confirmOpmlImport" />

    <RulesModal :open="showRulesModal"
                :rules="rules"
                :feeds="feeds"
                :saving="ruleSaving"
                :applying-id="ruleApplyingId"
                @close="showRulesModal = false"
                @create="createRule"
                @update="updateRule"
                @delete="deleteRule"
                @apply="applyRule"
                @toggle="toggleRule" />

    <FolderPromptModal :open="showSavedFilterModal"
                       :title="$t('savedFilters.saveTitle')"
                       :placeholder="$t('savedFilters.namePlaceholder')"
                       :loading="savedFilterSaving"
                       @close="showSavedFilterModal = false"
                       @submit="saveCurrentFilter" />

    <ShortcutsModal :open="showShortcuts" @close="showShortcuts = false" />
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { feedsApi, foldersApi, overviewApi, articlesApi, maintenanceApi, settingsApi, accountApi, rulesApi, savedFiltersApi, tokensApi, backupApi, downloadOpml, apiMessage, errMsg } from '../api'
import { useToast } from '../composables/useToast'
import { useUiState } from '../composables/useUiState'
import { useKeyboard } from '../composables/useKeyboard'
import { useFetchJob } from '../composables/useFetchJob'
import { openExternal } from '../utils/format'
import { createRequestGate, isCanceledError } from '../utils/requestGate'
import { runOptimistic } from '../utils/optimistic'
import { t } from '../i18n'

import Sidebar from '../components/Sidebar.vue'
import AppHeader from '../components/AppHeader.vue'
import ArticleList from '../components/ArticleList.vue'
import AddFeedModal from '../components/AddFeedModal.vue'
import EditFeedModal from '../components/EditFeedModal.vue'
import FolderPromptModal from '../components/FolderPromptModal.vue'
import StatusPanel from '../components/StatusPanel.vue'
import SettingsModal from '../components/SettingsModal.vue'
import OpmlImportModal from '../components/OpmlImportModal.vue'
import RulesModal from '../components/RulesModal.vue'
import ShortcutsModal from '../components/ShortcutsModal.vue'
import ArticleBatchBar from '../components/ArticleBatchBar.vue'

const GROUPED_PAGE_SIZE = 300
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
const sidebarOpen = ref(false)
// 按源分组视图使用 offset 分页（page/size），与普通视图的游标分页互不影响
const groupedPage = ref(1)

let sidebarTimer = null
let sidebarSyncing = false
let pendingWrites = 0

const articlesGate = createRequestGate()
const overviewGate = createRequestGate()
const statusGate = createRequestGate()

const {
  job: fetchJob,
  running: refreshing,
  start: startFetchJob,
  retry: retryFetchJobAction,
  resume: resumeFetchJob,
  attach: attachFetchJob,
} = useFetchJob({ onFinished: job => handleFetchJobFinished(job) })

const fetchProgressText = computed(() => {
  const job = fetchJob.value
  if (!refreshing.value || !job?.total) return ''
  return `${job.completed}/${job.total}`
})

const statusData = ref(null)
const statusSummary = ref(null)
const statusLoading = ref(false)
const showStatusPanel = ref(false)
const applyingSuggest = ref(false)
const dismissedSuggestions = ref(new Set())

const settingsData = ref(null)
const showSettingsPanel = ref(false)
const settingsSaving = ref(false)
const accountSaving = ref(false)
const accountUpdated = ref(0)
const loggingOutAll = ref(false)
const cleaning = ref(false)
const backupExporting = ref(false)
const backupImporting = ref(false)
const apiTokens = ref([])
const tokenCreating = ref(false)
const tokensDeleting = ref(0)
const createdToken = ref(null)

const savedFilters = ref([])
const activeSavedFilterId = ref(null)
const showSavedFilterModal = ref(false)
const savedFilterSaving = ref(false)

const showOpmlModal = ref(false)
const opmlPreviewData = ref(null)
const opmlPreviewLoading = ref(false)
const opmlImporting = ref(false)
const pendingOpmlFile = ref(null)

const rules = ref([])
const showRulesModal = ref(false)
const ruleSaving = ref(false)
const ruleApplyingId = ref(0)

const showShortcuts = ref(false)

const articleSelectMode = ref(false)
const selectedArticleIds = ref([])

const diagnostics = ref({})
const diagnosticsLoading = ref(0)
const testResults = ref({})
const testingId = ref(0)
const reprobingId = ref(0)
const resettingId = ref(0)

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
  if (prefs.starredOnly) return t('common.starred')
  if (prefs.selectedFolderId) {
    const folder = folders.value.find(f => f.id === prefs.selectedFolderId)
    return folder ? folder.name : t('dashboard.title.folder')
  }
  if (prefs.selectedFeedId) {
    const feed = feeds.value.find(f => f.id === prefs.selectedFeedId)
    return feed ? (feed.display_title || feed.title || feed.url) : t('dashboard.title.unknownFeed')
  }
  return t('dashboard.title.allArticles')
})

const resultInfo = computed(() => {
  const parts = [t('dashboard.result.total', { count: total.value })]
  if (prefs.keyword) parts.push(t('dashboard.result.keyword', { keyword: prefs.keyword }))
  if (prefs.filterStatus === 'unread') parts.push(t('dashboard.result.unreadOnly'))
  else if (prefs.filterStatus === 'read') parts.push(t('dashboard.result.readOnly'))
  if (prefs.starredOnly) parts.push(t('dashboard.result.starredOnly'))
  const rangeKey = { today: 'timeRange.today', '3d': 'timeRange.3d', '7d': 'timeRange.7d' }[prefs.timeRange]
  if (rangeKey) parts.push(t(rangeKey))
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

// /api/overview 一次请求返回 feeds + folders，初始化与侧边栏轮询都用它
const loadOverview = async () => {
  const request = overviewGate.begin()
  try {
    const res = await overviewApi.get({ signal: request.signal })
    if (!overviewGate.isLatest(request.id)) return
    if (res.data.code === 200) {
      const data = res.data.data || {}
      feeds.value = data.feeds || []
      folders.value = data.folders || []
    }
  } catch (e) {
    if (isCanceledError(e) || !overviewGate.isLatest(request.id)) return
    throw e
  }
}

const loadStatus = async () => {
  const request = statusGate.begin()
  statusLoading.value = true
  try {
    const res = await feedsApi.status({ signal: request.signal })
    if (!statusGate.isLatest(request.id)) return
    if (res.data.code === 200) {
      statusData.value = res.data.data
      statusSummary.value = res.data.data.summary
    }
  } catch (e) {
    if (isCanceledError(e) || !statusGate.isLatest(request.id)) return
    if (showStatusPanel.value) toast.error(errMsg(e, t('toast.loadStatusFailed')))
  } finally {
    if (statusGate.isLatest(request.id)) statusLoading.value = false
  }
}

// 后台定时抓取或其它标签页产生新未读时，无需手动刷新就能同步侧边栏计数。
// 只刷新订阅/分组数据，不重载文章列表，避免打断阅读与滚动位置。
const syncSidebar = async () => {
  if (sidebarSyncing || refreshing.value || pendingWrites > 0) return
  sidebarSyncing = true
  try {
    await loadOverview()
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

const queryParams = pageOverride => {
  const page = pageOverride ?? (prefs.grouped ? groupedPage.value : prefs.page)
  const hasReadSyntax = /\bis:(read|unread)\b/i.test(prefs.keyword || '')
  const params = {
    page,
    size: prefs.grouped ? GROUPED_PAGE_SIZE : prefs.pageSize,
    read_status: hasReadSyntax ? 'all' : prefs.filterStatus,
    sort: prefs.sortOrder,
    range: prefs.timeRange,
  }
  if (!prefs.grouped) {
    const cursor = cursorForPage(page)
    if (cursor) params.cursor = cursor
  }
  if (prefs.keyword) params.q = prefs.keyword
  if (prefs.starredOnly) params.starred = 'true'
  if (prefs.selectedFeedId) params.feed_id = prefs.selectedFeedId
  if (prefs.selectedFolderId) params.folder_id = prefs.selectedFolderId
  if (prefs.grouped) params.group = 'feed'
  return params
}

const loadArticles = async ({ append = false, page: pageOverride } = {}) => {
  // 游标丢失（本地缓存被清空、或页码是从旧版本缓存恢复的）时回到第一页
  if (!prefs.grouped && prefs.page > 1 && !cursorForPage(prefs.page)) {
    prefs.page = 1
    prefs.pageCursors = []
  }
  const isGrouped = prefs.grouped
  const requestPage = append ? (pageOverride || groupedPage.value + 1) : undefined
  const request = articlesGate.begin()
  articlesLoading.value = true
  try {
    const res = await articlesApi.list(queryParams(requestPage), { signal: request.signal })
    if (!articlesGate.isLatest(request.id)) return
    if (res.data.code === 200) {
      const data = res.data.data || {}
      const list = data.articles || []
      // 页码是从本地缓存恢复的，而数据可能已经变了（清理、删源、全部读完），
      // 此时游标指向的位置已经不存在。回到第一页，改 prefs.page 会触发 watch 重新加载。
      if (!isGrouped && !append && prefs.page > 1 && list.length === 0) {
        prefs.page = 1
        prefs.pageCursors = []
        return
      }
      if (isGrouped && append) {
        articles.value = [...articles.value, ...list]
        groupedPage.value = requestPage
      } else {
        articles.value = list
      }
      total.value = data.total_articles || 0
      if (isGrouped) {
        // 分组视图走 offset 分页：已加载数量小于总数说明还能继续加载
        hasMore.value = articles.value.length < total.value
      } else {
        // 记录"下一页"的游标并丢弃更后面的旧游标，翻页时只依赖游标、不再用 offset
        const cursors = prefs.pageCursors.slice(0, prefs.page)
        cursors[prefs.page] = data.next_cursor || ''
        prefs.pageCursors = cursors
        hasMore.value = !!data.next_cursor
      }
      if (!append) {
        selectedIndex.value = articles.value.length ? 0 : -1
        await nextTick()
        if (containerRef.value) containerRef.value.scrollTop = getScroll(scrollKey.value)
      }
    }
  } catch (e) {
    if (isCanceledError(e) || !articlesGate.isLatest(request.id)) return
    toast.error(errMsg(e, t('toast.loadArticlesFailed')))
  } finally {
    if (articlesGate.isLatest(request.id)) articlesLoading.value = false
  }
}

// 按源分组视图的「加载更多」：请求下一页并追加，筛选/刷新时重置回第一页
const loadMoreGrouped = async () => {
  if (!prefs.grouped || articlesLoading.value || !hasMore.value) return
  await loadArticles({ append: true, page: groupedPage.value + 1 })
}

const reloadAll = async () => {
  await loadOverview()
  // 订阅被删除后回到「全部文章」
  if (prefs.selectedFeedId && !feeds.value.some(f => f.id === prefs.selectedFeedId)) {
    prefs.selectedFeedId = null
  }
  if (prefs.selectedFolderId && !folders.value.some(f => f.id === prefs.selectedFolderId)) {
    prefs.selectedFolderId = null
  }
  if (prefs.grouped) groupedPage.value = 1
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
    groupedPage.value = 1
  }
  loadArticles()
})

let keywordTimer = null
const onKeywordInput = value => {
  keywordInput.value = value
  activeSavedFilterId.value = null
  clearTimeout(keywordTimer)
  keywordTimer = setTimeout(() => {
    prefs.keyword = value.trim()
  }, 300)
}

const selectCollection = collection => {
  sidebarOpen.value = false
  activeSavedFilterId.value = null
  if (collection === 'starred') {
    prefs.starredOnly = true
  } else {
    prefs.starredOnly = false
    prefs.selectedFeedId = null
    prefs.selectedFolderId = null
  }
}

const selectFeed = id => {
  activeSavedFilterId.value = null
  prefs.starredOnly = false
  prefs.selectedFolderId = null
  prefs.selectedFeedId = id
  sidebarOpen.value = false
}

const selectFolder = id => {
  activeSavedFilterId.value = null
  prefs.starredOnly = false
  prefs.selectedFeedId = null
  prefs.selectedFolderId = id
  sidebarOpen.value = false
}

const setFilter = value => { activeSavedFilterId.value = null; prefs.filterStatus = value }
const setSort = value => { activeSavedFilterId.value = null; prefs.sortOrder = value }
const setRange = value => { activeSavedFilterId.value = null; prefs.timeRange = value }
const setViewMode = value => { prefs.viewMode = value }
const toggleGrouped = () => { activeSavedFilterId.value = null; prefs.grouped = !prefs.grouped }
const toggleStarredOnly = () => { activeSavedFilterId.value = null; prefs.starredOnly = !prefs.starredOnly }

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
  // 卡片链接已由浏览器打开新标签，这里只同步已读状态
  markAsRead(article)
}

// 当前阅读筛选是否仍应包含指定阅读状态的文章
const matchesReadFilter = isRead => {
  if (prefs.filterStatus === 'unread') return !isRead
  if (prefs.filterStatus === 'read') return isRead
  return true
}

// 从当前列表原地移除（不重载、保留滚动位置），并同步 total / hasMore / 选中项
const removeArticleFromList = article => {
  const index = articles.value.findIndex(item => item.id === article.id)
  if (index < 0) return
  articles.value.splice(index, 1)
  total.value = Math.max(0, total.value - 1)
  if (prefs.grouped) hasMore.value = articles.value.length < total.value
  if (!articles.value.length) {
    selectedIndex.value = -1
  } else if (selectedIndex.value > index) {
    selectedIndex.value -= 1
  } else if (selectedIndex.value === index && selectedIndex.value >= articles.value.length) {
    selectedIndex.value = articles.value.length - 1
  }
}

const submitOptimistic = options => runOptimistic({
  ...options,
  onPending: delta => {
    pendingWrites = Math.max(0, pendingWrites + delta)
  },
})

const markAsRead = async article => {
  if (!article || article.is_read) return
  const feed = feeds.value.find(f => f.id === article.feed_id)
  await submitOptimistic({
    apply: () => {
      const snapshot = { isRead: article.is_read, unread: feed ? feed.unread_count : undefined }
      article.is_read = true
      if (feed && feed.unread_count > 0) feed.unread_count -= 1
      return snapshot
    },
    rollback: snapshot => {
      article.is_read = snapshot.isRead
      if (feed && snapshot.unread !== undefined) feed.unread_count = snapshot.unread
    },
    commit: () => articlesApi.markRead(article.id),
    onSuccess: () => {
      if (!matchesReadFilter(true)) removeArticleFromList(article)
    },
    onError: e => toast.error(errMsg(e, t('toast.updateReadFailed'))),
  })
}

const toggleRead = async article => {
  if (!article) return
  const nextRead = !article.is_read
  const feed = feeds.value.find(f => f.id === article.feed_id)
  await submitOptimistic({
    apply: () => {
      const snapshot = { isRead: article.is_read, unread: feed ? feed.unread_count : undefined }
      article.is_read = nextRead
      if (feed) {
        if (nextRead) feed.unread_count = Math.max(0, (feed.unread_count || 0) - 1)
        else feed.unread_count = (feed.unread_count || 0) + 1
      }
      return snapshot
    },
    rollback: snapshot => {
      article.is_read = snapshot.isRead
      if (feed && snapshot.unread !== undefined) feed.unread_count = snapshot.unread
    },
    commit: () => (nextRead ? articlesApi.markRead(article.id) : articlesApi.markUnread(article.id)),
    onSuccess: () => {
      if (!matchesReadFilter(nextRead)) removeArticleFromList(article)
    },
    onError: e => toast.error(errMsg(e, t('toast.updateReadFailed'))),
  })
}

const toggleStar = async article => {
  if (!article) return
  const nextStarred = !article.is_starred
  await submitOptimistic({
    apply: () => {
      const snapshot = {
        isStarred: article.is_starred,
        starred: statusSummary.value ? statusSummary.value.starred : undefined,
      }
      article.is_starred = nextStarred
      if (statusSummary.value) {
        statusSummary.value.starred = Math.max(0, (statusSummary.value.starred || 0) + (nextStarred ? 1 : -1))
      }
      return snapshot
    },
    rollback: snapshot => {
      article.is_starred = snapshot.isStarred
      if (statusSummary.value && snapshot.starred !== undefined) {
        statusSummary.value.starred = snapshot.starred
      }
    },
    commit: () => (nextStarred ? articlesApi.star(article.id) : articlesApi.unstar(article.id)),
    onSuccess: () => {
      if (prefs.starredOnly && !nextStarred) removeArticleFromList(article)
    },
    onError: e => toast.error(errMsg(e, t('toast.starFailed'))),
  })
}

const markAllRead = async () => {
  const ok = await toast.confirm({
    title: t('dashboard.confirm.markAllRead.title'),
    message: t('dashboard.confirm.markAllRead.message'),
    confirmText: t('dashboard.confirm.markAllRead.confirm'),
  })
  if (!ok) return

  try {
    const params = { ...queryParams() }
    delete params.page
    delete params.size
    delete params.group
    delete params.cursor
    const res = await articlesApi.markAllRead(params)
    showUndoToast(res.data, 'api.article.markedRead', { count: res.data.data?.affected ?? 0 })
    articles.value.forEach(article => { article.is_read = true })
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  }
}

// ---------- 订阅管理 ----------
const addFeed = async url => {
  addLoading.value = true
  try {
    const res = await feedsApi.add(url)
    toast.success(apiMessage(res.data, 'api.feed.added'))
    showAddModal.value = false
    await reloadAll()
    if (res.data.data?.id) {
      selectFeed(res.data.data.id)
    }
  } catch (e) {
    toast.error(errMsg(e, t('toast.addFailed')))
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
    // 把自定义标题/URL/分组合并进一次 PUT，不再先 PUT 再 batch move
    const changes = {}
    if (payload.custom_title !== (payload.original_custom_title || '')) {
      changes.custom_title = payload.custom_title
    }
    if (payload.url && payload.url !== payload.original_url) changes.url = payload.url
    if (payload.folder_id !== payload.original_folder_id) {
      changes.folder_id = payload.folder_id
    }
    if (payload.fetch_paused !== payload.original_fetch_paused) changes.fetch_paused = payload.fetch_paused
    if ((payload.fetch_interval || '') !== (payload.original_fetch_interval || '')) changes.fetch_interval = payload.fetch_interval
    if (payload.fetch_priority !== payload.original_fetch_priority) changes.fetch_priority = payload.fetch_priority
    const retention = payload.retention_days ?? null
    const originalRetention = payload.original_retention_days ?? null
    if (retention !== originalRetention) changes.retention_days = retention
    if (payload.auto_disable_after_failures !== payload.original_auto_disable_after_failures) {
      changes.auto_disable_after_failures = payload.auto_disable_after_failures
    }
    if (Object.keys(changes).length) await feedsApi.update(payload.id, changes)

    toast.success(t('toast.saved'))
    showEditModal.value = false
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveFailed')))
  } finally {
    editLoading.value = false
  }
}

const deleteFeed = async feed => {
  const name = feed.display_title || feed.title || feed.url
  const ok = await toast.confirm({
    title: t('dashboard.confirm.deleteFeed.title'),
    message: t('dashboard.confirm.deleteFeed.message', { name }),
    confirmText: t('dashboard.confirm.deleteFeed.confirm'),
    danger: true,
  })
  if (!ok) return

  try {
    await feedsApi.remove(feed.id)
    toast.success(t('toast.feedDeleted'))
    showStatusPanel.value = false
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, t('toast.deleteFailed')))
  }
}

const handleFetchJobFinished = async job => {
  if (!job) return
  if (job.total > 0) {
    let message = t(job.timed_out ? 'api.fetch.timedOut' : 'api.fetch.completed', {
      succeeded: job.succeeded,
      failed: job.failed,
      new_articles: job.new_articles,
    })
    if (job.skipped_old > 0) message += t('api.fetch.skipped', { count: job.skipped_old })
    if (job.failed > 0 || job.timed_out) toast.warn(message)
    else toast.success(message)
  }
  await reloadAll()
  if (showStatusPanel.value) await loadStatus()
}

const refreshFeed = async id => {
  try {
    const result = await startFetchJob({ feed_ids: [id] })
    if (result.noFeeds) {
      toast.info(apiMessage(result.response.data, 'api.fetch.noFeeds'))
      return
    }
    if (result.alreadyRunning) toast.info(t('toast.refreshAlreadyRunning'))
  } catch (e) {
    toast.error(errMsg(e, t('toast.refreshFailed')))
  }
}

const refreshAll = async () => {
  if (refreshing.value) return
  try {
    const result = await startFetchJob({})
    if (result.noFeeds) {
      toast.info(apiMessage(result.response.data, 'api.fetch.noFeeds'))
      return
    }
    if (result.alreadyRunning) toast.info(t('toast.refreshAlreadyRunning'))
  } catch (e) {
    toast.error(errMsg(e, t('toast.updateFailed')))
  }
}

const retryFetchJob = async jobId => {
  try {
    await retryFetchJobAction(jobId)
  } catch (e) {
    toast.error(errMsg(e, t('toast.refreshFailed')))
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
    toast.success(apiMessage(res.data, 'api.feed.suggestApplied'))
    dismissedSuggestions.value.delete(id)
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, t('toast.replaceFailed')))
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
    const [settingsRes, accountRes, tokensRes] = await Promise.all([settingsApi.get(), accountApi.get(), tokensApi.list()])
    if (settingsRes.data.code === 200) {
      const account = accountRes.data.code === 200 ? accountRes.data.data : null
      settingsData.value = { ...settingsRes.data.data, account }
    }
    if (tokensRes.data.code === 200) apiTokens.value = tokensRes.data.data || []
  } catch (e) {
    if (showSettingsPanel.value) toast.error(errMsg(e, t('toast.loadSettingsFailed')))
  }
}

const openSettingsPanel = async () => {
  sidebarOpen.value = false
  showStatusPanel.value = false
  createdToken.value = null
  showSettingsPanel.value = true
  await loadSettings()
}

const saveSettings = async payload => {
  settingsSaving.value = true
  try {
    const res = await settingsApi.update(payload)
    toast.success(apiMessage(res.data, res.data.data?.rescheduled ? 'api.settings.savedRescheduled' : 'api.settings.saved'))
    showSettingsPanel.value = false
    await loadSettings()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveSettingsFailed')))
  } finally {
    settingsSaving.value = false
  }
}

const saveAccount = async payload => {
  accountSaving.value = true
  try {
    const res = await accountApi.update(payload)
    toast.success(apiMessage(res.data, 'api.account.updated'))
    // 修改用户名/密码后旧 token 会失效，后端可能返回新 token；有则立即替换，保持当前会话登录
    const nextToken = res.data.token || res.data.data?.token
    if (nextToken) localStorage.setItem('rss_token', nextToken)
    if (settingsData.value) {
      const account = res.data.data ? { ...res.data.data } : null
      if (account) delete account.token
      settingsData.value = { ...settingsData.value, account }
    }
    accountUpdated.value += 1
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveAccountFailed')))
  } finally {
    accountSaving.value = false
  }
}

const cleanup = async ({ days, scope, vacuum } = {}) => {
  if (cleaning.value) return
  const current = settingsData.value?.settings || {}
  const retentionDays = days ?? current.retention_days ?? 0
  const retentionScope = scope ?? current.retention_scope ?? 'read'
  const usePolicies = (days === undefined || days === current.retention_days) &&
    (scope === undefined || scope === current.retention_scope)

  if (!usePolicies && !retentionDays) {
    toast.warn(t('toast.cleanupNoRetention'))
    return
  }

  const scopeText = t(
    retentionScope === 'all' ? 'dashboard.confirm.cleanup.scopeAll' : 'dashboard.confirm.cleanup.scopeRead',
    { count: retentionDays },
  )
  const ok = await toast.confirm({
    title: t('dashboard.confirm.cleanup.title'),
    message: usePolicies
      ? t('dashboard.confirm.cleanup.policyMessage')
      : t('dashboard.confirm.cleanup.message', { scope: scopeText }),
    confirmText: t('dashboard.confirm.cleanup.confirm'),
    danger: true,
  })
  if (!ok) return

  cleaning.value = true
  try {
    const res = await maintenanceApi.cleanup(
      usePolicies ? undefined : retentionDays,
      usePolicies ? undefined : retentionScope,
      !!vacuum,
    )
    const deleted = res.data.data?.deleted ?? 0
    toast.success(apiMessage(res.data, deleted > 0 ? 'api.cleanup.done' : 'api.cleanup.none', { count: deleted }))
    await reloadAll()
    await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, t('toast.cleanupFailed')))
  } finally {
    cleaning.value = false
  }
}

const logoutAll = async () => {
  if (loggingOutAll.value) return
  const ok = await toast.confirm({
    title: t('dashboard.confirm.logoutAll.title'),
    message: t('dashboard.confirm.logoutAll.message'),
    confirmText: t('dashboard.confirm.logoutAll.confirm'),
    danger: true,
  })
  if (!ok) return
  loggingOutAll.value = true
  try {
    const res = await accountApi.logoutAll()
    localStorage.removeItem('rss_token')
    localStorage.removeItem('rss_default_credentials')
    toast.success(apiMessage(res.data, 'api.account.loggedOutAll'))
    showSettingsPanel.value = false
    router.push('/login')
  } catch (e) {
    toast.error(errMsg(e, t('toast.logoutAllFailed')))
  } finally {
    loggingOutAll.value = false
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
      toast.success(t('toast.folderRenamed'))
    } else {
      await foldersApi.create(name)
      toast.success(t('toast.folderCreated'))
    }
    showFolderModal.value = false
    await loadOverview()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveFailed')))
  } finally {
    folderSaving.value = false
  }
}

const deleteFolder = async folder => {
  const feedCount = feeds.value.filter(feed => feed.folder_id === folder.id).length
  const ok = await toast.confirm({
    title: t('dashboard.confirm.deleteFolder.title'),
    message: feedCount > 0
      ? t('dashboard.confirm.deleteFolder.messageWithFeeds', { name: folder.name, count: feedCount })
      : t('dashboard.confirm.deleteFolder.messageEmpty', { name: folder.name }),
    confirmText: t('dashboard.confirm.deleteFolder.confirm'),
    danger: true,
  })
  if (!ok) return

  try {
    await foldersApi.remove(folder.id)
    toast.success(t('toast.folderDeleted'))
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.deleteFailed')))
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
    toast.error(errMsg(e, t('toast.orderFailed')))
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
    toast.warn(t('toast.selectFeedsFirst'))
    return
  }

  const ids = [...selectedIds.value]

  if (action === 'refresh') {
    try {
      const result = await startFetchJob({ feed_ids: ids })
      if (result.noFeeds) {
        toast.info(apiMessage(result.response.data, 'api.fetch.noFeeds'))
        return
      }
      if (result.alreadyRunning) {
        toast.info(t('toast.refreshAlreadyRunning'))
        return
      }
      toggleSelectMode()
    } catch (e) {
      toast.error(errMsg(e, t('toast.refreshFailed')))
    }
    return
  }

  if (action === 'delete') {
    const ok = await toast.confirm({
      title: t('dashboard.confirm.batchDelete.title'),
      message: t('dashboard.confirm.batchDelete.message', { count: ids.length }),
      confirmText: t('dashboard.confirm.batchDelete.confirm'),
      danger: true,
    })
    if (!ok) return
  }

  try {
    const res = await feedsApi.batch({ action, ids, move_to })
    const affected = res.data.data?.affected ?? ids.length
    const fallbackByAction = {
      delete: ['api.feed.batchDeleted', { count: affected }],
      mark_read: ['api.article.markedRead', { count: affected }],
      move: ['api.feed.moved', { count: affected }],
    }
    const [fallbackKey, fallbackParams] = fallbackByAction[action] || ['toast.operationDone', {}]
    toast.success(apiMessage(res.data, fallbackKey, fallbackParams))
    if (action === 'delete') toggleSelectMode()
    await reloadAll()
    if (showStatusPanel.value) await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  }
}

const saveOrder = async items => {
  try {
    await feedsApi.reorder(items)
    await loadFeeds()
  } catch (e) {
    toast.error(errMsg(e, t('toast.orderSaveFailed')))
    await loadFeeds()
  }
}

// ---------- OPML ----------
const previewOpml = async file => {
  pendingOpmlFile.value = file
  opmlPreviewData.value = null
  opmlPreviewLoading.value = true
  showOpmlModal.value = true
  const formData = new FormData()
  formData.append('file', file)
  try {
    const res = await feedsApi.previewOpml(formData)
    if (res.data.code === 200) opmlPreviewData.value = res.data.data
    else showOpmlModal.value = false
  } catch (e) {
    showOpmlModal.value = false
    toast.error(errMsg(e, t('toast.importFailed')))
  } finally {
    opmlPreviewLoading.value = false
  }
}

const closeOpmlModal = () => {
  if (opmlImporting.value) return
  showOpmlModal.value = false
  pendingOpmlFile.value = null
  opmlPreviewData.value = null
}

const confirmOpmlImport = async ({ selected, autoDiscover, fetchMode }) => {
  if (!pendingOpmlFile.value || opmlImporting.value) return
  opmlImporting.value = true
  const formData = new FormData()
  formData.append('file', pendingOpmlFile.value)
  if (Array.isArray(selected)) formData.append('selected', JSON.stringify(selected))
  formData.append('auto_discover', autoDiscover ? 'true' : 'false')
  formData.append('fetch_mode', fetchMode || 'background')
  try {
    const res = await feedsApi.importOpml(formData)
    toast.success(apiMessage(res.data, 'api.opml.imported', {
      imported: res.data.data?.imported ?? 0,
      skipped: res.data.data?.skipped ?? 0,
      new_folders: res.data.data?.new_folders ?? 0,
    }))
    const jobId = res.data.data?.job_id
    showOpmlModal.value = false
    pendingOpmlFile.value = null
    opmlPreviewData.value = null
    await reloadAll()
    if (jobId) {
      attachFetchJob(jobId, { announce: true }).catch(() => {})
    }
  } catch (e) {
    toast.error(errMsg(e, t('toast.importFailed')))
  } finally {
    opmlImporting.value = false
  }
}

const exportOpml = async () => {
  try {
    await downloadOpml()
    toast.success(t('toast.opmlExported'))
  } catch (e) {
    toast.error(errMsg(e, t('toast.exportFailed')))
  }
}

const logout = async () => {
  const ok = await toast.confirm({
    title: t('dashboard.confirm.logout.title'),
    message: t('dashboard.confirm.logout.message'),
    confirmText: t('dashboard.confirm.logout.confirm'),
  })
  if (!ok) return
  localStorage.removeItem('rss_token')
  localStorage.removeItem('rss_default_credentials')
  router.push('/login')
}

// ---------- 文章批量操作与撤销 ----------
const undoArticles = async token => {
  if (!token) return
  try {
    const res = await articlesApi.undo(token)
    toast.success(apiMessage(res.data, 'api.article.undone', { count: res.data.data?.affected ?? 0 }))
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.undoFailed')))
  }
}

const showUndoToast = (responseData, fallbackKey, fallbackParams) => {
  const message = apiMessage(responseData, fallbackKey, fallbackParams)
  const token = responseData?.data?.undo_token
  if (token) {
    toast.action(message, {
      type: 'success',
      label: t('toast.undo'),
      duration: 8000,
      onClick: () => undoArticles(token),
    })
  } else {
    toast.success(message)
  }
}

const toggleArticleSelectMode = () => {
  articleSelectMode.value = !articleSelectMode.value
  selectedArticleIds.value = []
}

const toggleArticleSelected = id => {
  const index = selectedArticleIds.value.indexOf(id)
  if (index >= 0) selectedArticleIds.value.splice(index, 1)
  else selectedArticleIds.value.push(id)
}

const selectAllArticles = () => {
  const all = articles.value.length > 0 && articles.value.every(item => selectedArticleIds.value.includes(item.id))
  selectedArticleIds.value = all ? [] : articles.value.map(item => item.id)
}

const runArticleBatch = async action => {
  if (!selectedArticleIds.value.length) {
    toast.warn(t('toast.selectArticlesFirst'))
    return
  }
  const ids = [...selectedArticleIds.value]
  try {
    const res = await articlesApi.batch({ action, ids })
    showUndoToast(res.data, 'api.article.batchUpdated', { count: res.data.data?.affected ?? 0 })
    selectedArticleIds.value = []
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  }
}

const markAboveRead = async article => {
  if (!article) return
  const params = { ...queryParams() }
  delete params.page
  delete params.size
  delete params.group
  delete params.cursor
  try {
    const res = await articlesApi.markAboveRead(article.id, params)
    showUndoToast(res.data, 'api.article.markedRead', { count: res.data.data?.affected ?? 0 })
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.updateReadFailed')))
  }
}

// ---------- 保存筛选（智能列表） ----------
const loadSavedFilters = async () => {
  try {
    const res = await savedFiltersApi.list()
    if (res.data.code === 200) savedFilters.value = res.data.data || []
  } catch (e) { /* 轮询失败保持旧数据 */ }
}

const currentFilterParams = () => ({
  keyword: prefs.keyword,
  filter_status: prefs.filterStatus,
  starred_only: prefs.starredOnly,
  time_range: prefs.timeRange,
  sort_order: prefs.sortOrder,
  view_mode: prefs.viewMode,
  grouped: prefs.grouped,
  page_size: prefs.pageSize,
  feed_id: prefs.selectedFeedId,
  folder_id: prefs.selectedFolderId,
})

const openSaveFilter = () => {
  sidebarOpen.value = false
  showSavedFilterModal.value = true
}

const saveCurrentFilter = async name => {
  savedFilterSaving.value = true
  try {
    const res = await savedFiltersApi.create({ name, params: currentFilterParams() })
    toast.success(apiMessage(res.data, 'api.savedFilter.created'))
    showSavedFilterModal.value = false
    await loadSavedFilters()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveFailed')))
  } finally {
    savedFilterSaving.value = false
  }
}

const applySavedFilter = filter => {
  const p = filter.params || {}
  const feedExists = p.feed_id && feeds.value.some(feed => feed.id === p.feed_id)
  const folderExists = p.folder_id && folders.value.some(folder => folder.id === p.folder_id)
  prefs.keyword = typeof p.keyword === 'string' ? p.keyword : ''
  keywordInput.value = prefs.keyword
  prefs.filterStatus = ['unread', 'all', 'read'].includes(p.filter_status) ? p.filter_status : 'unread'
  prefs.starredOnly = !!p.starred_only
  prefs.timeRange = ['all', 'today', '3d', '7d'].includes(p.time_range) ? p.time_range : 'all'
  prefs.sortOrder = p.sort_order === 'asc' ? 'asc' : 'desc'
  prefs.viewMode = ['card', 'compact', 'title'].includes(p.view_mode) ? p.view_mode : 'card'
  prefs.grouped = !!p.grouped
  prefs.pageSize = [10, 20, 50, 100].includes(p.page_size) ? p.page_size : 10
  prefs.selectedFeedId = feedExists ? p.feed_id : null
  prefs.selectedFolderId = !feedExists && folderExists ? p.folder_id : null
  prefs.page = 1
  prefs.pageCursors = []
  groupedPage.value = 1
  activeSavedFilterId.value = filter.id
  sidebarOpen.value = false
}

const deleteSavedFilter = async filter => {
  const ok = await toast.confirm({
    title: t('dashboard.confirm.deleteSavedFilter.title'),
    message: t('dashboard.confirm.deleteSavedFilter.message', { name: filter.name }),
    confirmText: t('dashboard.confirm.deleteSavedFilter.confirm'),
    danger: true,
  })
  if (!ok) return
  try {
    const res = await savedFiltersApi.remove(filter.id)
    toast.success(apiMessage(res.data, 'api.savedFilter.deleted'))
    if (activeSavedFilterId.value === filter.id) activeSavedFilterId.value = null
    await loadSavedFilters()
  } catch (e) {
    toast.error(errMsg(e, t('toast.deleteFailed')))
  }
}

// ---------- 规则引擎 ----------
const loadRules = async () => {
  try {
    const res = await rulesApi.list()
    if (res.data.code === 200) rules.value = res.data.data || []
  } catch (e) {
    if (showRulesModal.value) toast.error(errMsg(e, t('toast.loadRulesFailed')))
  }
}

const openRules = async () => {
  sidebarOpen.value = false
  showStatusPanel.value = false
  showSettingsPanel.value = false
  showRulesModal.value = true
  await loadRules()
}

const createRule = async payload => {
  ruleSaving.value = true
  try {
    const res = await rulesApi.create(payload)
    toast.success(apiMessage(res.data, 'api.rule.created'))
    await loadRules()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveFailed')))
  } finally {
    ruleSaving.value = false
  }
}

const updateRule = async ({ id, payload }) => {
  ruleSaving.value = true
  try {
    const res = await rulesApi.update(id, payload)
    toast.success(apiMessage(res.data, 'api.rule.updated'))
    await loadRules()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveFailed')))
  } finally {
    ruleSaving.value = false
  }
}

const toggleRule = async ({ rule, enabled }) => {
  try {
    await rulesApi.update(rule.id, { enabled })
    await loadRules()
  } catch (e) {
    toast.error(errMsg(e, t('toast.saveFailed')))
  }
}

const deleteRule = async rule => {
  const ok = await toast.confirm({
    title: t('dashboard.confirm.deleteRule.title'),
    message: t('dashboard.confirm.deleteRule.message', { name: rule.name }),
    confirmText: t('dashboard.confirm.deleteRule.confirm'),
    danger: true,
  })
  if (!ok) return
  try {
    const res = await rulesApi.remove(rule.id)
    toast.success(apiMessage(res.data, 'api.rule.deleted'))
    await loadRules()
    await reloadAll()
    if (showStatusPanel.value) await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, t('toast.deleteFailed')))
  }
}

const applyRule = async rule => {
  ruleApplyingId.value = rule.id
  try {
    const res = await rulesApi.apply(rule.id)
    toast.success(apiMessage(res.data, 'api.rule.applied', { count: res.data.data?.affected ?? 0 }))
    await reloadAll()
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  } finally {
    ruleApplyingId.value = 0
  }
}

// ---------- 订阅诊断 ----------
const loadFeedDiagnostics = async id => {
  diagnosticsLoading.value = id
  try {
    const res = await feedsApi.diagnostics(id)
    if (res.data.code === 200) diagnostics.value = { ...diagnostics.value, [id]: res.data.data }
  } catch (e) {
    toast.error(errMsg(e, t('toast.loadDiagnosticsFailed')))
  } finally {
    if (diagnosticsLoading.value === id) diagnosticsLoading.value = 0
  }
}

const testFeed = async feed => {
  testingId.value = feed.id
  try {
    const res = await feedsApi.test(feed.id)
    testResults.value = { ...testResults.value, [feed.id]: res.data.data }
    if (res.data.data?.ok) toast.success(t('toast.feedTestOk'))
    else toast.warn(t('toast.feedTestFailed'))
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  } finally {
    if (testingId.value === feed.id) testingId.value = 0
  }
}

const reprobeFeed = async feed => {
  reprobingId.value = feed.id
  try {
    const res = await feedsApi.reprobe(feed.id)
    const found = !!res.data.data?.suggested_url
    toast.success(apiMessage(res.data, found ? 'api.feed.reprobed' : 'api.feed.noAlternativeFound'))
    await reloadAll()
    if (showStatusPanel.value) await loadStatus()
    if (diagnostics.value[feed.id]) await loadFeedDiagnostics(feed.id)
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  } finally {
    if (reprobingId.value === feed.id) reprobingId.value = 0
  }
}

const resetFeedFailures = async feed => {
  resettingId.value = feed.id
  try {
    const res = await feedsApi.resetFailures(feed.id)
    toast.success(apiMessage(res.data, 'api.feed.failuresReset'))
    await reloadAll()
    if (showStatusPanel.value) await loadStatus()
    if (diagnostics.value[feed.id]) await loadFeedDiagnostics(feed.id)
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  } finally {
    if (resettingId.value === feed.id) resettingId.value = 0
  }
}

// ---------- 数据备份 ----------
const exportBackup = async () => {
  backupExporting.value = true
  try {
    const res = await backupApi.export()
    const blob = new Blob([JSON.stringify(res.data, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    const stamp = new Date().toISOString().slice(0, 19).replaceAll('-', '').replaceAll(':', '').replace('T', '')
    a.href = url
    a.download = `rss-tracker-backup-${stamp}.json`
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
    toast.success(t('toast.backupExported'))
  } catch (e) {
    toast.error(errMsg(e, t('toast.exportFailed')))
  } finally {
    backupExporting.value = false
  }
}

const importBackup = async file => {
  const ok = await toast.confirm({
    title: t('dashboard.confirm.restoreBackup.title'),
    message: t('dashboard.confirm.restoreBackup.message'),
    confirmText: t('dashboard.confirm.restoreBackup.confirm'),
    danger: true,
  })
  if (!ok) return
  backupImporting.value = true
  const formData = new FormData()
  formData.append('file', file)
  try {
    const res = await backupApi.import(formData)
    toast.success(apiMessage(res.data, 'api.backup.restored', {
      feeds: res.data.data?.feeds ?? 0,
      articles: res.data.data?.articles ?? 0,
    }))
    showSettingsPanel.value = false
    await loadOverview()
    await loadArticles()
    await loadSavedFilters()
    await loadSettings()
    if (showStatusPanel.value) await loadStatus()
  } catch (e) {
    toast.error(errMsg(e, t('toast.restoreFailed')))
  } finally {
    backupImporting.value = false
  }
}

// ---------- API 令牌 ----------
const refreshTokens = async () => {
  const res = await tokensApi.list()
  if (res.data.code === 200) apiTokens.value = res.data.data || []
}

const createToken = async payload => {
  tokenCreating.value = true
  try {
    const res = await tokensApi.create(payload)
    createdToken.value = res.data.data || null
    toast.success(apiMessage(res.data, 'api.token.created'))
    await refreshTokens()
  } catch (e) {
    toast.error(errMsg(e, t('toast.operationFailed')))
  } finally {
    tokenCreating.value = false
  }
}

const deleteToken = async token => {
  const ok = await toast.confirm({
    title: t('dashboard.confirm.deleteToken.title'),
    message: t('dashboard.confirm.deleteToken.message', { name: token.name }),
    confirmText: t('dashboard.confirm.deleteToken.confirm'),
    danger: true,
  })
  if (!ok) return
  tokensDeleting.value = token.id
  try {
    const res = await tokensApi.remove(token.id)
    toast.success(apiMessage(res.data, 'api.token.deleted'))
    if (createdToken.value?.id === token.id) createdToken.value = null
    await refreshTokens()
  } catch (e) {
    toast.error(errMsg(e, t('toast.deleteFailed')))
  } finally {
    tokensDeleting.value = 0
  }
}


// ---------- 键盘快捷键 ----------
const anyModalOpen = () =>
  showAddModal.value || showEditModal.value || showFolderModal.value ||
  showStatusPanel.value || showSettingsPanel.value || showOpmlModal.value ||
  showRulesModal.value || showSavedFilterModal.value || showShortcuts.value ||
  !!toast.state.confirm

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
    if (article && openExternal(article.link)) {
      markAsRead(article)
    }
  },
  onToggleRead: () => { if (selectedArticle.value) toggleRead(selectedArticle.value) },
  onStar: () => { if (selectedArticle.value) toggleStar(selectedArticle.value) },
  onRefresh: () => refreshAll(),
  onSearch: () => headerRef.value?.focusSearch(),
  onHelp: () => { showShortcuts.value = true },
  onEscape: () => {
    if (showSettingsPanel.value) showSettingsPanel.value = false
    else if (showStatusPanel.value) showStatusPanel.value = false
    else if (showRulesModal.value) showRulesModal.value = false
    else if (showOpmlModal.value) closeOpmlModal()
    else if (showSavedFilterModal.value) showSavedFilterModal.value = false
    else if (showShortcuts.value) showShortcuts.value = false
    else if (showAddModal.value) showAddModal.value = false
    else if (showEditModal.value) showEditModal.value = false
    else if (showFolderModal.value) showFolderModal.value = false
    else if (selectMode.value) toggleSelectMode()
    else if (sidebarOpen.value) sidebarOpen.value = false
  },
})

onMounted(async () => {
  const remindDefaultCredentials = localStorage.getItem('rss_default_credentials') === '1'
  localStorage.removeItem('rss_default_credentials')
  if (remindDefaultCredentials) {
    // 默认凭据登录后立刻打开设置并加载账号信息，不等待列表数据
    showSettingsPanel.value = true
    loadSettings()
  }
  await loadOverview().catch(() => {})
  await loadArticles()
  loadStatus()
  loadSavedFilters()
  resumeFetchJob()
  if (!remindDefaultCredentials) loadSettings()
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
