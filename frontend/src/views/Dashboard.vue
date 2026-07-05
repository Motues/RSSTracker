<template>
  <div class="flex h-screen bg-white relative overflow-hidden">

    <div v-if="isSidebarOpen" @click="isSidebarOpen = false"
         class="fixed inset-0 bg-black bg-opacity-50 z-20 md:hidden transition-opacity"></div>

    <aside :class="['w-64 bg-gray-50 border-r border-gray-200 flex flex-col z-30 sidebar-transition absolute h-full md:static transform',
                    isSidebarOpen ? 'translate-x-0' : '-translate-x-full md:translate-x-0']">

      <div class="p-4 border-b border-gray-200 flex justify-between items-center bg-gray-50 sticky top-0">
        <span class="font-bold text-gray-700">订阅 ({{ feeds.length }})</span>
        <div class="flex items-center">
          <button @click="showAddModal = true" class="text-blue-600 hover:text-blue-800 p-1 rounded hover:bg-blue-100 transition mr-1" title="添加订阅">
            <i class="ph ph-plus-circle text-xl"></i>
          </button>
          <button @click="exportFeeds" class="text-green-600 hover:text-green-800 p-1 rounded hover:bg-green-100 transition mr-1" title="导出 OPML">
            <i class="ph ph-download-simple text-xl"></i>
          </button>
          <button @click="$refs.opmlInput.click()" class="text-orange-600 hover:text-orange-800 p-1 rounded hover:bg-orange-100 transition" title="导入 OPML">
            <i class="ph ph-upload-simple text-xl"></i>
          </button>
        </div>
      </div>

      <div class="flex-1 overflow-y-auto p-2">
        <div @click="selectFeed(null)"
             :class="['cursor-pointer p-3 rounded-md mb-2 flex items-center transition-colors',
                      selectedFeedId === null ? 'bg-blue-100 text-blue-700 font-medium' : 'hover:bg-gray-200 text-gray-700']">
          <i class="ph ph-list-dashes mr-3 text-lg"></i>
          <span>全部文章</span>
        </div>

        <hr class="border-t border-gray-300 my-2 mx-1">

        <div v-if="feeds.length === 0" class="text-center text-gray-400 text-sm mt-4">暂无订阅源</div>

        <div v-for="feed in feeds" :key="feed.id"
             @click="selectFeed(feed.id)"
             :class="['group flex justify-between items-center p-3 rounded-md mb-1 cursor-pointer transition-colors',
                      selectedFeedId === feed.id ? 'bg-blue-600 text-white' : 'hover:bg-gray-200 text-gray-700']">
          <div class="flex items-center overflow-hidden w-full">
            <div class="truncate text-sm flex-1 flex items-center" :title="feed.title || feed.url">
              <i v-if="feed.is_failed" class="ph ph-warning-circle text-red-500 shrink-0 mr-1" title="该订阅源连续获取失败，请检查链接"></i>
              <span>{{ feed.title || 'Unknown Feed' }}</span>
            </div>
            <span v-if="feed.unread_count > 0"
                  :class="['ml-2 text-xs px-1.5 rounded-full min-w-[1.2rem] text-center', selectedFeedId === feed.id ? 'bg-white text-blue-600' : 'bg-blue-100 text-blue-600']">
                  {{ feed.unread_count }}
            </span>
          </div>
          <div class="flex items-center shrink-0 ml-2">
            <button @click.stop="showEditFeed(feed)"
                    :class="['p-1 rounded transition', selectedFeedId === feed.id ? 'md:opacity-0 md:group-hover:opacity-100 hover:bg-blue-700 text-white' : 'md:opacity-0 md:group-hover:opacity-100 hover:bg-gray-300 text-gray-500']">
              <i class="ph ph-pencil-simple"></i>
            </button>
            <button @click.stop="deleteFeed(feed.id)"
                    :class="['p-1 rounded transition', selectedFeedId === feed.id ? 'hover:bg-blue-700 text-white' : 'md:opacity-0 md:group-hover:opacity-100 hover:bg-gray-300 text-gray-500']">
              <i class="ph ph-trash"></i>
            </button>
          </div>
        </div>
      </div>
    </aside>

    <main class="flex-1 flex flex-col h-full bg-gray-100 w-full">
      <header class="bg-white p-3 md:p-4 border-b border-gray-200 flex justify-between items-center shadow-sm z-10 sticky top-0">
        <div class="flex items-center gap-3 overflow-hidden">
          <button @click="isSidebarOpen = true" class="md:hidden text-gray-600 hover:text-blue-600 p-1">
            <i class="ph ph-list text-2xl"></i>
          </button>
          <h2 class="text-lg font-bold text-gray-800 truncate">
            {{ currentFeedTitle }}
          </h2>
        </div>

        <div class="flex items-center space-x-2 shrink-0">
          <button @click="markAllRead"
                 :disabled="markingAllRead"
                 class="flex items-center text-green-600 hover:text-white px-2 py-1 rounded hover:bg-green-600 text-xs md:text-sm transition border border-green-300 hover:border-green-600"
                 title="将当前视图中的所有未读文章标记为已读">
            <i :class="['ph ph-check-square-offset text-base md:mr-1', markingAllRead ? 'animate-spin' : '']"></i>
            <span class="hidden md:inline">全部已读</span>
          </button>

          <div class="flex bg-gray-100 rounded-lg p-1">
            <button @click="setFilter('unread')"
                    :class="['px-2 md:px-3 py-1 text-xs md:text-sm rounded-md transition', filterStatus === 'unread' ? 'bg-white shadow text-blue-600 font-medium' : 'text-gray-500 hover:text-gray-700']">
              未读
            </button>
            <button @click="setFilter('all')"
                    :class="['px-2 md:px-3 py-1 text-xs md:text-sm rounded-md transition', filterStatus === 'all' ? 'bg-white shadow text-blue-600 font-medium' : 'text-gray-500 hover:text-gray-700']">
              所有
            </button>
          </div>

          <div class="h-5 w-px bg-gray-300 mx-1 hidden sm:block"></div>

          <button @click="triggerFetch" :disabled="fetching" class="flex items-center text-gray-600 hover:text-blue-600 px-2 py-1 rounded hover:bg-gray-50">
            <i :class="['ph ph-arrows-clockwise text-xl md:mr-1', fetching ? 'animate-spin' : '']"></i>
            <span class="text-sm hidden md:inline">更新</span>
          </button>
          <button @click="logout" class="flex items-center text-gray-600 hover:text-red-600 px-2 py-1 rounded hover:bg-gray-50">
            <i class="ph ph-sign-out text-xl md:mr-1"></i>
            <span class="text-sm hidden md:inline">登出</span>
          </button>
        </div>
      </header>

      <div class="flex-1 overflow-y-auto p-3 md:p-6" id="article-container">

        <div v-if="selectedFeed && selectedFeed.is_failed && selectedFeed.suggested_url && !dismissedSuggestions.has(selectedFeed.id)"
             class="max-w-4xl mx-auto mb-4 p-4 bg-amber-50 border border-amber-200 rounded-lg shadow-sm">
          <div class="flex items-start gap-3">
            <i class="ph ph-lightbulb text-amber-500 text-xl shrink-0 mt-0.5"></i>
            <div class="flex-1 min-w-0">
              <p class="text-sm font-medium text-amber-800 mb-1">检测到可能的新订阅链接</p>
              <p class="text-xs text-amber-600 truncate mb-2">原始链接：<span class="line-through">{{ selectedFeed.url }}</span></p>
              <p class="text-xs text-amber-700 truncate">建议替换：<span class="font-mono">{{ selectedFeed.suggested_url }}</span></p>
            </div>
            <div class="flex items-center gap-2 shrink-0">
              <button @click="applySuggestion"
                      :disabled="applyingSuggest"
                      class="px-3 py-1.5 text-xs font-medium bg-amber-500 text-white rounded-md hover:bg-amber-600 transition flex items-center gap-1">
                <span v-if="applyingSuggest" class="animate-spin"><i class="ph ph-spinner"></i></span>
                <span v-else><i class="ph ph-check-circle"></i></span>
                一键替换
              </button>
              <button @click="dismissSuggestion" class="text-amber-400 hover:text-amber-600 p-1">
                <i class="ph ph-x"></i>
              </button>
            </div>
          </div>
        </div>

        <div v-if="articlesLoading && articles.length === 0" class="flex justify-center mt-10">
          <i class="ph ph-spinner animate-spin text-3xl text-blue-500"></i>
        </div>

        <div v-else-if="articles.length === 0" class="text-center text-gray-500 mt-20">
          <i class="ph ph-newspaper text-4xl mb-2"></i>
          <p>没有找到相关文章</p>
        </div>

        <div v-else class="grid grid-cols-1 gap-3 md:gap-4 max-w-4xl mx-auto">
          <div v-for="article in articles" :key="article.id"
               @click="openArticle(article)"
               :class="['p-4 rounded-lg border shadow-sm cursor-pointer active:bg-gray-50 transition-all bg-white border-gray-200 relative',
                        article.is_read ? 'opacity-60 bg-gray-50' : 'bg-white border-l-4 border-l-blue-500']">

            <div class="flex flex-col md:flex-row md:justify-between md:items-start mb-2 gap-1">
              <h3 :class="['text-base md:text-lg font-bold leading-snug', article.is_read ? 'text-gray-500' : 'text-gray-800']">
                {{ article.title }}
              </h3>
              <span class="text-xs text-gray-400 whitespace-nowrap">{{ formatDate(article.pub_date) }}</span>
            </div>

            <p class="text-gray-600 text-sm line-clamp-2 mb-3 break-words">
              {{ stripHtml(article.description) }}
            </p>

            <div class="flex justify-between items-center text-xs text-gray-400">
              <span class="truncate max-w-[150px]">From: {{ getFeedName(article.feed_id) }}</span>
              <span class="flex items-center text-blue-500">
                阅读 <i class="ph ph-arrow-square-out ml-1"></i>
              </span>
            </div>
          </div>

          <div class="flex justify-center mt-6 mb-10 pb-10 md:pb-0">
            <div class="flex space-x-2">
              <button @click="changePage(page - 1)" :disabled="page <= 1" class="px-3 py-1 text-sm bg-white border rounded disabled:opacity-50">上一页</button>
              <span class="px-3 py-1 text-sm text-gray-600 flex items-center">{{ page }} / {{ totalPages }}</span>
              <button @click="changePage(page + 1)" :disabled="page >= totalPages" class="px-3 py-1 text-sm bg-white border rounded disabled:opacity-50">下一页</button>
            </div>
          </div>
        </div>
      </div>
    </main>

    <input ref="opmlInput" type="file" accept=".opml,.xml" @change="importFeeds" class="hidden">

    <div v-if="showAddModal" class="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50 p-4">
      <div class="bg-white rounded-lg p-6 w-full max-w-md shadow-xl">
        <h3 class="text-lg font-bold mb-4">添加 RSS 订阅源</h3>
        <input v-model="newFeedUrl" type="text" placeholder="https://example.com/rss.xml" class="w-full px-3 py-2 border rounded mb-4 focus:ring-2 focus:ring-blue-500 outline-none">
        <div class="flex justify-end space-x-2">
          <button @click="showAddModal = false" class="px-4 py-2 text-gray-600 hover:bg-gray-100 rounded">取消</button>
          <button @click="addFeed" :disabled="addLoading" class="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700 flex items-center">
            <span v-if="addLoading" class="animate-spin mr-1"><i class="ph ph-spinner"></i></span>
            添加
          </button>
        </div>
      </div>
    </div>

    <div v-if="showEditModal" class="fixed inset-0 bg-black bg-opacity-50 flex items-center justify-center z-50 p-4">
      <div class="bg-white rounded-lg p-6 w-full max-w-md shadow-xl">
        <h3 class="text-lg font-bold mb-4">修改订阅链接</h3>
        <div class="text-sm text-gray-500 mb-3 truncate" :title="editingFeed?.title">当前订阅：{{ editingFeed?.title || 'Unknown Feed' }}</div>
        <input v-model="editFeedUrl" type="text" placeholder="https://example.com/rss.xml" class="w-full px-3 py-2 border rounded mb-4 focus:ring-2 focus:ring-blue-500 outline-none">
        <div class="flex justify-end space-x-2">
          <button @click="showEditModal = false" class="px-4 py-2 text-gray-600 hover:bg-gray-100 rounded">取消</button>
          <button @click="updateFeed" :disabled="editLoading" class="px-4 py-2 bg-blue-600 text-white rounded hover:bg-blue-700 flex items-center">
            <span v-if="editLoading" class="animate-spin mr-1"><i class="ph ph-spinner"></i></span>
            保存
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import api from '../api'

const router = useRouter()

const isSidebarOpen = ref(false)
const feeds = ref([])
const articles = ref([])
const selectedFeedId = ref(null)
const filterStatus = ref('unread')
const markingAllRead = ref(false)
const showAddModal = ref(false)
const newFeedUrl = ref('')
const addLoading = ref(false)
const showEditModal = ref(false)
const editFeedUrl = ref('')
const editingFeed = ref(null)
const editLoading = ref(false)
const fetching = ref(false)
const articlesLoading = ref(false)
const page = ref(1)
const pageSize = ref(10)
const totalPages = ref(1)

const currentFeedTitle = computed(() => {
  if (selectedFeedId.value === null) return '全部文章'
  const feed = feeds.value.find(f => f.id === selectedFeedId.value)
  return feed ? feed.title : '未知订阅源'
})

const selectedFeed = computed(() => {
  return feeds.value.find(f => f.id === selectedFeedId.value) || null
})

const applyingSuggest = ref(false)
const dismissedSuggestions = ref(new Set())

const applySuggestion = async () => {
  if (!selectedFeed.value || !selectedFeed.value.suggested_url) return
  applyingSuggest.value = true
  try {
    const res = await api.post(`/api/feeds/${selectedFeed.value.id}/apply-suggest`)
    if (res.data.code === 200) {
      await loadFeeds()
      await loadArticles()
    } else {
      alert(res.data.message)
    }
  } catch (e) {
    alert('替换失败: ' + (e.response?.data?.message || e.message))
  } finally {
    applyingSuggest.value = false
  }
}

const dismissSuggestion = () => {
  if (selectedFeed.value) {
    dismissedSuggestions.value.add(selectedFeed.value.id)
  }
}

const formatDate = (dateStr) => {
  if (!dateStr) return ''
  const date = new Date(dateStr)
  return date.toLocaleDateString()
}

const stripHtml = (html) => {
  if (!html) return ''
  const tmp = document.createElement('DIV')
  tmp.innerHTML = html
  return tmp.textContent || tmp.innerText || ''
}

const getFeedName = (id) => {
  const f = feeds.value.find(x => x.id === id)
  return f ? f.title : 'Unknown'
}

const loadFeeds = async () => {
  try {
    const res = await api.get('/api/feeds')
    if (res.data.code === 200) feeds.value = res.data.data
  } catch (e) { console.error(e) }
}

const loadArticles = async () => {
  articlesLoading.value = true
  try {
    const params = { page: page.value, size: pageSize.value, read_status: filterStatus.value }
    if (selectedFeedId.value !== null) params.feed_id = selectedFeedId.value
    const res = await api.get('/api/articles', { params })
    if (res.data.code === 200) {
      articles.value = res.data.data.articles
      totalPages.value = res.data.data.total_pages
    }
  } catch (e) { console.error(e) }
  finally { articlesLoading.value = false }
}

const addFeed = async () => {
  if (!newFeedUrl.value) return
  addLoading.value = true
  try {
    const res = await api.post('/api/feeds', { url: newFeedUrl.value })
    if (res.data.code === 200) {
      showAddModal.value = false
      newFeedUrl.value = ''
      await loadFeeds()
      selectFeed(null)
    } else { alert(res.data.message) }
  } catch (e) { alert('添加失败') }
  finally { addLoading.value = false }
}

const deleteFeed = async (id) => {
  if (!confirm('确定删除?')) return
  try {
    const res = await api.delete(`/api/feeds/${id}`)
    if (res.data.code === 200) {
      if (selectedFeedId.value === id) selectedFeedId.value = null
      await loadFeeds()
      await loadArticles()
    }
  } catch (e) { alert('删除失败') }
}

const showEditFeed = (feed) => {
  editingFeed.value = feed
  editFeedUrl.value = feed.url
  showEditModal.value = true
}

const updateFeed = async () => {
  if (!editFeedUrl.value || !editingFeed.value) return
  editLoading.value = true
  try {
    const res = await api.put(`/api/feeds/${editingFeed.value.id}`, { url: editFeedUrl.value })
    if (res.data.code === 200) {
      showEditModal.value = false
      editingFeed.value = null
      editFeedUrl.value = ''
      await loadFeeds()
      await loadArticles()
    } else {
      alert(res.data.message)
    }
  } catch (e) {
    alert('修改失败: ' + (e.response?.data?.message || e.message))
  } finally {
    editLoading.value = false
  }
}

const triggerFetch = async () => {
  fetching.value = true
  try {
    await api.get('/api/fetch')
    await loadFeeds()
    await loadArticles()
  } catch (e) { console.error(e) }
  finally { fetching.value = false }
}

const exportFeeds = () => {
  const token = localStorage.getItem('rss_token')
  fetch(api.defaults.baseURL + '/api/feeds/export', {
    headers: { Authorization: `Bearer ${token}` }
  })
    .then(res => res.blob())
    .then(blob => {
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'rss-subscriptions.opml'
      document.body.appendChild(a)
      a.click()
      document.body.removeChild(a)
      URL.revokeObjectURL(url)
    })
    .catch(() => alert('导出失败'))
}

const opmlInput = ref(null)

const importFeeds = async (e) => {
  const file = e.target.files[0]
  if (!file) return
  const formData = new FormData()
  formData.append('file', file)
  try {
    const res = await api.post('/api/feeds/import', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
    if (res.data.code === 200) {
      alert(res.data.message)
      await loadFeeds()
      selectFeed(null)
    } else {
      alert(res.data.message)
    }
  } catch (err) {
    alert('导入失败: ' + (err.response?.data?.message || err.message))
  } finally {
    e.target.value = ''
  }
}

const openArticle = async (article) => {
  window.open(article.link, '_blank')
  if (!article.is_read) {
    article.is_read = true
    const feed = feeds.value.find(f => f.id === article.feed_id)
    if (feed && feed.unread_count > 0) feed.unread_count--
    try { await api.patch(`/api/articles/${article.id}/read`) } catch (e) {}
  }
}

const selectFeed = (id) => {
  selectedFeedId.value = id
  page.value = 1
  isSidebarOpen.value = false
  loadArticles()
}

const setFilter = (status) => {
  filterStatus.value = status
  page.value = 1
  loadArticles()
}

const markAllRead = async () => {
  if (!confirm('确定将当前列表中所有未读文章标记为已读？')) return
  markingAllRead.value = true
  try {
    const params = {}
    if (selectedFeedId.value !== null) params.feed_id = selectedFeedId.value
    await api.post('/api/articles/mark-all-read', null, { params })
    // 重置所有文章的本地状态
    articles.value.forEach(a => { a.is_read = true })
    // 重置 feed 未读计数
    if (selectedFeedId.value !== null) {
      const feed = feeds.value.find(f => f.id === selectedFeedId.value)
      if (feed) feed.unread_count = 0
    } else {
      feeds.value.forEach(f => { f.unread_count = 0 })
    }
    await loadArticles()
  } catch (e) {
    alert('操作失败: ' + (e.response?.data?.message || e.message))
  } finally {
    markingAllRead.value = false
  }
}

const changePage = (newPage) => {
  if (newPage < 1 || newPage > totalPages.value) return
  page.value = newPage
  loadArticles()
  document.getElementById('article-container')?.scrollTo(0, 0)
}

const logout = () => {
  localStorage.removeItem('rss_token')
  router.push('/login')
}

onMounted(() => {
  loadFeeds()
  loadArticles()
})
</script>
