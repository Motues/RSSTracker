// 请求序号 + AbortController 组合，保证只接受最新一次请求的响应。
// 每次 begin() 会自动中止上一次请求；旧请求的 finally 不应再改 UI 状态。
export function createRequestGate() {
  let current = 0
  let controller = null

  const abortCurrent = () => {
    if (!controller) return
    try {
      controller.abort()
    } catch (e) { /* 忽略中止异常 */ }
    controller = null
  }

  return {
    begin() {
      abortCurrent()
      const id = ++current
      controller = typeof AbortController === 'function' ? new AbortController() : null
      return { id, signal: controller ? controller.signal : undefined }
    },
    cancel() {
      abortCurrent()
      current += 1
    },
    isLatest(id) {
      return id === current
    },
  }
}

// 判断错误是否来自主动取消（不应弹错误提示）
export const isCanceledError = error => {
  if (!error) return false
  if (error.code === 'ERR_CANCELED') return true
  if (error.name === 'CanceledError' || error.name === 'AbortError') return true
  return error.__CANCEL__ === true
}
