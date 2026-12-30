import { onBeforeUnmount, ref } from 'vue'
import { maintenanceApi, openFetchJobStream } from '../api'

// 管理异步刷新任务：启动、SSE 实时进度、断线自动轮询兜底与失败重试。
export function useFetchJob({ onFinished } = {}) {
  const job = ref(null)
  const running = ref(false)
  let announcedId = ''
  let streamController = null
  let pollTimer = null
  let disposed = false

  const stopStream = () => {
    if (streamController) {
      streamController.abort()
      streamController = null
    }
  }
  const stopPoll = () => {
    if (pollTimer) {
      clearTimeout(pollTimer)
      pollTimer = null
    }
  }
  const stopAll = () => {
    stopStream()
    stopPoll()
  }

  const announce = next => {
    if (!next || next.status === 'running') return
    if (announcedId === next.id) return
    announcedId = next.id
    onFinished?.(next)
  }

  const applyJob = (next, options = {}) => {
    if (!next || disposed) return
    const shouldAnnounce = options.announce !== false
    job.value = next
    const isRunning = next.status === 'running'
    running.value = isRunning
    if (!isRunning) {
      stopAll()
      if (shouldAnnounce) announce(next)
    }
  }

  const poll = id => {
    stopPoll()
    const tick = async () => {
      if (disposed) return
      if (job.value && job.value.id !== id) return
      try {
        const res = await maintenanceApi.fetchJob(id)
        const next = res.data?.data
        applyJob(next)
        if (next?.status === 'running') pollTimer = setTimeout(tick, 1000)
      } catch (e) {
        if (!disposed) pollTimer = setTimeout(tick, 2000)
      }
    }
    pollTimer = setTimeout(tick, 600)
  }

  const attach = async (jobId, { announce: shouldAnnounce = true } = {}) => {
    stopAll()
    running.value = true
    try {
      const res = await maintenanceApi.fetchJob(jobId)
      const initial = res.data?.data
      if (initial) {
        job.value = initial
        if (initial.status !== 'running') {
          applyJob(initial, { announce: shouldAnnounce })
          return
        }
      }
    } catch (e) { /* 流连接会继续兜底 */ }
    if (disposed) return
    const controller = new AbortController()
    streamController = controller
    let streamFailed = false
    try {
      await openFetchJobStream(jobId, next => applyJob(next, { announce: shouldAnnounce }), null, controller.signal)
    } catch (e) {
      if (e?.name !== 'AbortError') streamFailed = true
    }
    if (streamController === controller) streamController = null
    if (disposed) return
    try {
      const res = await maintenanceApi.fetchJob(jobId)
      const latest = res.data?.data
      if (latest) applyJob(latest, { announce: shouldAnnounce })
    } catch (e) { /* 忽略最终状态拉取失败 */ }
    if (!disposed && (streamFailed || job.value?.status === 'running')) poll(jobId)
  }

  const start = async payload => {
    stopAll()
    announcedId = ''
    try {
      const res = await maintenanceApi.startFetch(payload || {})
      const data = res.data?.data || {}
      if (!data.job) return { noFeeds: true, response: res }
      job.value = data.job
      running.value = true
      attach(data.job.id, { announce: true }).catch(() => {})
      return { job: data.job, response: res }
    } catch (e) {
      if (e?.response?.status === 409) {
        await resume({ announce: true })
        return { alreadyRunning: true, response: e.response }
      }
      throw e
    }
  }

  const retry = async jobId => {
    stopAll()
    announcedId = ''
    const res = await maintenanceApi.retryFetchJob(jobId)
    const data = res.data?.data || {}
    if (data.job) {
      job.value = data.job
      running.value = true
      attach(data.job.id, { announce: true }).catch(() => {})
    }
    return { job: data.job, response: res }
  }

  const resume = async ({ announce: shouldAnnounce = true } = {}) => {
    try {
      const res = await maintenanceApi.currentFetchJob()
      const data = res.data?.data || {}
      if (data.job) {
        job.value = data.job
        await attach(data.job.id, { announce: shouldAnnounce })
        return true
      }
      if (data.last) {
        job.value = data.last
        running.value = false
        announcedId = data.last.id
      }
    } catch (e) { /* 忽略恢复失败 */ }
    return false
  }

  onBeforeUnmount(() => {
    disposed = true
    stopAll()
  })

  return { job, running, start, retry, resume, attach, stop: stopAll }
}
