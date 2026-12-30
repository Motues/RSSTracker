// 统一的乐观更新封装：先执行 apply 立即更新界面，commit 失败时回滚并提示。
// onPending(delta) 用于维护 pendingWrites 计数（成功/失败都会配对抵消）。
export async function runOptimistic({ apply, rollback, commit, onSuccess, onError, onPending }) {
  let snapshot
  let applied = false
  onPending?.(1)
  try {
    snapshot = apply()
    applied = true
    await commit()
  } catch (error) {
    if (applied) rollback?.(snapshot)
    onError?.(error)
    return false
  } finally {
    onPending?.(-1)
  }
  onSuccess?.(snapshot)
  return true
}
