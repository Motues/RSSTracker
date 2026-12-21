<template>
  <BaseModal :open="open" title="设置" size="lg" @close="emit('close')">
    <div v-if="!data" class="flex items-center justify-center py-10 text-gray-400">
      <i class="ph ph-spinner animate-spin text-2xl mr-2"></i>正在读取设置…
    </div>

    <div v-else class="space-y-6">
      <!-- 历史文章保留 -->
      <section class="space-y-3">
        <div class="flex items-center gap-2">
          <i class="ph ph-broom text-lg text-blue-600 dark:text-blue-400"></i>
          <h4 class="text-sm font-bold text-gray-800 dark:text-neutral-100">历史文章保留</h4>
        </div>

        <div>
          <label class="block text-xs text-gray-500 dark:text-neutral-400 mb-1.5">保留天数</label>
          <div class="flex flex-wrap gap-1.5 mb-2">
            <button v-for="preset in retentionPresets" :key="preset.days"
                    :class="chipClass(form.retention_days === preset.days)"
                    @click="form.retention_days = preset.days">
              {{ preset.label }}
            </button>
          </div>
          <div class="flex items-center gap-2">
            <input v-model.number="form.retention_days" type="number" min="0" :max="limits.max_retention_days"
                   class="input-field w-28">
            <span class="text-xs text-gray-500 dark:text-neutral-400">
              天（0 = 不自动清理，最长 {{ limits.max_retention_days }} 天）
            </span>
          </div>
        </div>

        <div>
          <label class="block text-xs text-gray-500 dark:text-neutral-400 mb-1.5">清理范围</label>
          <div class="space-y-1.5">
            <label v-for="option in scopeOptions" :key="option.value"
                   class="flex items-start gap-2 p-2 rounded-md border cursor-pointer transition
                          border-gray-200 dark:border-neutral-800 hover:bg-gray-50 dark:hover:bg-neutral-800/40">
              <input v-model="form.retention_scope" type="radio" :value="option.value" class="mt-0.5 accent-blue-600">
              <span class="text-xs">
                <span class="font-medium text-gray-700 dark:text-neutral-200">{{ option.label }}</span>
                <span class="block text-gray-400">{{ option.hint }}</span>
              </span>
            </label>
          </div>
        </div>

        <div class="p-3 rounded-md bg-blue-50 dark:bg-blue-900/20 border border-blue-100 dark:border-blue-800">
          <p class="text-[11px] text-blue-700 dark:text-blue-300 leading-relaxed">
            清理会在后台定时执行；删除掉的条目会被记下来，<b>再次更新时不会重新写回</b>，
            也不会重新变成未读。收藏的文章永远不删。
          </p>
          <button class="mt-2 text-[11px] px-2 py-1 rounded border border-blue-300 text-blue-700 hover:bg-blue-100
                         dark:border-blue-600 dark:text-blue-200 dark:hover:bg-blue-900/40 flex items-center gap-1"
                  :disabled="cleaning"
                  @click="emit('cleanup', { days: form.retention_days, scope: form.retention_scope })">
            <i :class="['ph', cleaning ? 'ph-spinner animate-spin' : 'ph-broom']"></i>按当前设置立即清理
          </button>
        </div>
      </section>

      <!-- 抓取 -->
      <section class="space-y-3">
        <div class="flex items-center gap-2">
          <i class="ph ph-arrows-clockwise text-lg text-emerald-600 dark:text-emerald-400"></i>
          <h4 class="text-sm font-bold text-gray-800 dark:text-neutral-100">抓取</h4>
        </div>

        <div>
          <label class="block text-xs text-gray-500 dark:text-neutral-400 mb-1.5">并发数</label>
          <div class="flex items-center gap-2 flex-wrap">
            <input v-model.number="form.fetch_concurrency" type="number"
                   :min="limits.min_concurrency" :max="limits.max_concurrency" class="input-field w-24">
            <span class="text-xs text-gray-500 dark:text-neutral-400">
              （{{ limits.min_concurrency }} - {{ limits.max_concurrency }}）
            </span>
            <button class="text-[11px] px-2 py-1 rounded border border-emerald-300 text-emerald-700 hover:bg-emerald-50
                           dark:border-emerald-600 dark:text-emerald-300 dark:hover:bg-emerald-900/30"
                    @click="form.fetch_concurrency = data.recommended_concurrency">
              用建议值 {{ data.recommended_concurrency }}
            </button>
          </div>
          <p class="mt-1.5 text-[11px] text-gray-400">建议依据：{{ data.recommend_reason }}</p>
        </div>

        <div>
          <label class="block text-xs text-gray-500 dark:text-neutral-400 mb-1.5">抓取间隔</label>
          <div class="flex flex-wrap gap-1.5 mb-2">
            <button v-for="preset in intervalPresets" :key="preset"
                    :class="chipClass(form.fetch_interval === preset)"
                    @click="form.fetch_interval = preset">
              {{ preset }}
            </button>
          </div>
          <input v-model.trim="form.fetch_interval" class="input-field w-40" placeholder="8h 或 @every 8h">
          <p class="mt-1.5 text-[11px] text-gray-400">
            支持 30m / 8h / @every 8h / 标准 cron（如 0 */6 * * *），最小 {{ limits.min_interval_minutes }} 分钟
          </p>
        </div>
      </section>

      <!-- 服务器信息 -->
      <section class="space-y-3">
        <div class="flex items-center gap-2">
          <i class="ph ph-cpu text-lg text-gray-500 dark:text-neutral-400"></i>
          <h4 class="text-sm font-bold text-gray-800 dark:text-neutral-100">服务器检测</h4>
        </div>
        <div class="grid grid-cols-2 sm:grid-cols-3 gap-2">
          <div v-for="item in serverCards" :key="item.label"
               class="p-2.5 rounded-lg bg-gray-50 dark:bg-neutral-950 border border-gray-200 dark:border-neutral-800">
            <p class="text-[11px] text-gray-500 dark:text-neutral-400">{{ item.label }}</p>
            <p class="text-sm font-semibold text-gray-800 dark:text-neutral-100 truncate" :title="item.value">{{ item.value }}</p>
          </div>
        </div>
      </section>
    </div>

    <template #footer>
      <span v-if="error" class="mr-auto text-xs text-red-500">{{ error }}</span>
      <button class="px-3 py-2 text-sm rounded border border-gray-300 dark:border-neutral-700 text-gray-600 dark:text-neutral-300
                     hover:bg-gray-100 dark:hover:bg-neutral-800"
              :disabled="!data" @click="restoreDefaults">
        恢复默认
      </button>
      <button class="px-4 py-2 text-sm rounded border border-gray-300 dark:border-neutral-700 text-gray-600 dark:text-neutral-300
                     hover:bg-gray-100 dark:hover:bg-neutral-800" @click="emit('close')">取消</button>
      <button class="px-4 py-2 text-sm rounded bg-blue-600 text-white hover:bg-blue-700 disabled:opacity-50
                     flex items-center gap-1"
              :disabled="saving || !data" @click="save">
        <i :class="['ph', saving ? 'ph-spinner animate-spin' : 'ph-check']"></i>保存
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  cleaning: { type: Boolean, default: false },
  data: { type: Object, default: null },
})

const emit = defineEmits(['close', 'save', 'cleanup'])

const form = reactive({
  retention_days: 30,
  retention_scope: 'read',
  fetch_concurrency: 4,
  fetch_interval: '8h',
})

const error = ref('')

const limits = computed(() => props.data?.limits || {
  min_concurrency: 1, max_concurrency: 32, max_retention_days: 3650, min_interval_minutes: 1,
})

const retentionPresets = computed(() => props.data?.presets?.retention || [])
const intervalPresets = computed(() => props.data?.presets?.interval || [])
const scopeOptions = computed(() => {
  const options = props.data?.presets?.scope || []
  return options.map(option => ({
    ...option,
    hint: option.value === 'all'
      ? '超过保留期的文章都删掉，只保留收藏'
      : '只删已读的，未读和收藏一直保留',
  }))
})

const serverCards = computed(() => {
  const server = props.data?.server
  if (!server) return []
  const memory = server.memory_total_mb > 0
    ? `${server.memory_total_mb} MB`
    : '不可读取'
  const available = server.memory_available_mb > 0 ? `${server.memory_available_mb} MB` : '—'
  return [
    { label: 'CPU 核心数', value: server.cpu_cores },
    { label: '内存总量', value: memory },
    { label: '可用内存', value: available },
    { label: '订阅源', value: server.feeds },
    { label: '文章总数', value: server.articles },
    { label: '已删除记录', value: server.removed_records },
    { label: '系统', value: `${server.os}/${server.arch}` },
    { label: 'Go 版本', value: server.go_version },
  ]
})

const fill = source => {
  if (!source) return
  form.retention_days = source.retention_days
  form.retention_scope = source.retention_scope
  form.fetch_concurrency = source.fetch_concurrency
  form.fetch_interval = source.fetch_interval
}

// 每次打开只回填一次表单：正在编辑时后端返回的刷新结果不能覆盖用户输入
const filled = ref(false)
watch([() => props.open, () => props.data], ([open, data]) => {
  if (!open) {
    filled.value = false
    return
  }
  if (!filled.value && data) {
    fill(data.settings)
    filled.value = true
  }
}, { immediate: true })

const restoreDefaults = () => fill(props.data?.defaults)

const save = () => {
  const next = {
    retention_days: Number(form.retention_days) || 0,
    retention_scope: form.retention_scope,
    fetch_concurrency: Number(form.fetch_concurrency) || limits.value.min_concurrency,
    fetch_interval: String(form.fetch_interval || '').trim(),
  }
  error.value = ''
  if (next.retention_days < 0 || next.retention_days > limits.value.max_retention_days) {
    error.value = `保留天数需要在 0 到 ${limits.value.max_retention_days} 之间`
    return
  }
  if (next.fetch_concurrency < limits.value.min_concurrency || next.fetch_concurrency > limits.value.max_concurrency) {
    error.value = `并发数需要在 ${limits.value.min_concurrency} 到 ${limits.value.max_concurrency} 之间`
    return
  }
  if (!next.fetch_interval) {
    error.value = '抓取间隔不能为空，例如 8h'
    return
  }
  emit('save', next)
}

const chipClass = active =>
  `px-2 py-1 text-xs rounded-md border transition ${active
    ? 'border-blue-400 bg-blue-50 text-blue-600 dark:bg-blue-900/30 dark:text-blue-300 font-medium'
    : 'border-gray-300 dark:border-neutral-700 text-gray-600 dark:text-neutral-300 hover:bg-gray-50 dark:hover:bg-neutral-800'}`
</script>

<style scoped>
.input-field {
  padding: 0.375rem 0.5rem;
  font-size: 0.8125rem;
  border-radius: 0.375rem;
  border: 1px solid rgb(209 213 219);
  background-color: #fff;
  color: rgb(31 41 55);
}

.input-field:focus {
  outline: none;
  border-color: rgb(59 130 246);
}

/* 注意：scoped 样式里不要写 `:global(.dark) .input-field`，
   Vue 的 scoped 转换会丢掉 `.input-field`，导致深色规则只落到 <html> 上。 */
.dark .input-field {
  border-color: rgb(64 64 64);
  background-color: rgb(10 10 10);
  color: rgb(245 245 245);
}

.dark .input-field::placeholder {
  color: rgb(115 115 115);
}
</style>
