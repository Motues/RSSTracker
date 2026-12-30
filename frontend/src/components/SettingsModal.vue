<template>
  <BaseModal :open="open" :title="$t('settings.title')" :subtitle="$t('settings.subtitle')" size="xl" @close="emit('close')">
    <template #icon>
      <i class="ph ph-sliders-horizontal text-lg"></i>
    </template>

    <div v-if="!data" class="flex flex-col items-center justify-center gap-3 py-12 text-gray-400">
      <i class="ph ph-spinner animate-spin text-2xl"></i>
      <span class="text-sm">{{ $t('settings.loading') }}</span>
    </div>

    <div v-else class="space-y-3 sm:space-y-4">
      <section class="flex flex-col gap-3 rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30 sm:flex-row sm:items-center sm:justify-between">
        <div class="flex items-center gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-brand-600 ring-1 ring-inset ring-brand-100 dark:bg-brand-500/10 dark:text-brand-300 dark:ring-brand-500/20">
            <i class="ph ph-globe text-lg"></i>
          </div>
          <div class="min-w-0">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('common.interfaceLanguage') }}</h4>
            <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('common.interfaceLanguageHint') }}</p>
          </div>
        </div>
        <LocaleSwitcher variant="segmented" />
      </section>

      <!-- 外观 -->
      <section class="rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
        <div class="flex items-start gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-brand-600 ring-1 ring-inset ring-brand-100 dark:bg-brand-500/10 dark:text-brand-300 dark:ring-brand-500/20">
            <i class="ph ph-palette text-lg"></i>
          </div>
          <div class="min-w-0">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.appearance.title') }}</h4>
            <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.appearance.description') }}</p>
          </div>
        </div>
        <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div>
            <span class="field-label mb-1.5">{{ $t('settings.appearance.theme') }}</span>
            <div class="flex flex-wrap gap-1.5">
              <button v-for="option in themeOptions" :key="option.value" type="button" :class="chipClass(theme === option.value)" @click="setTheme(option.value)">
                {{ option.label }}
              </button>
            </div>
          </div>
          <div>
            <span class="field-label mb-1.5">{{ $t('settings.appearance.accent') }}</span>
            <div class="flex flex-wrap items-center gap-2">
              <button v-for="option in accentOptions" :key="option.value" type="button"
                      class="flex h-7 w-7 items-center justify-center rounded-full border-2 transition-transform hover:scale-105 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/50"
                      :class="accent === option.value ? 'border-gray-900 dark:border-white' : 'border-transparent'"
                      :style="{ backgroundColor: option.color }"
                      :title="option.label" :aria-label="option.label" :aria-pressed="accent === option.value"
                      @click="setAccent(option.value)">
                <i v-if="accent === option.value" class="ph ph-check text-xs text-white"></i>
              </button>
            </div>
          </div>
          <div>
            <span class="field-label mb-1.5">{{ $t('settings.appearance.density') }}</span>
            <div class="flex flex-wrap gap-1.5">
              <button v-for="option in densityOptions" :key="option.value" type="button" :class="chipClass(density === option.value)" @click="setDensity(option.value)">
                {{ option.label }}
              </button>
            </div>
          </div>
        </div>
      </section>

      <!-- 账号与安全 -->
      <section class="rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
        <div class="flex items-start gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-brand-600 ring-1 ring-inset ring-brand-100 dark:bg-brand-500/10 dark:text-brand-300 dark:ring-brand-500/20">
            <i class="ph ph-user-circle text-lg"></i>
          </div>
          <div class="min-w-0">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.account.title') }}</h4>
            <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.account.description') }}</p>
          </div>
        </div>

        <div v-if="data.account?.using_default_credentials" class="mt-3 flex items-start gap-2 rounded-xl border border-amber-200 bg-amber-50/80 p-3 text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200">
          <i class="ph ph-warning mt-0.5 shrink-0 text-base"></i>
          <div class="min-w-0 text-xs leading-relaxed">
            <p class="font-semibold">{{ $t('settings.account.defaultWarningTitle') }}</p>
            <p class="mt-0.5">{{ $t('settings.account.defaultWarning') }}</p>
          </div>
        </div>

        <form class="mt-3" @submit.prevent="submitAccount">
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <label class="field-label mb-1.5" for="account-username">{{ $t('settings.account.username') }}</label>
              <input id="account-username" v-model.trim="accountForm.username" type="text" autocomplete="username" class="input-field w-full">
            </div>
            <div>
              <label class="field-label mb-1.5" for="account-current-password">{{ $t('settings.account.currentPassword') }}</label>
              <input id="account-current-password" v-model="accountForm.current_password" type="password" autocomplete="current-password" class="input-field w-full">
            </div>
            <div>
              <label class="field-label mb-1.5" for="account-new-password">{{ $t('settings.account.newPassword') }}</label>
              <input id="account-new-password" v-model="accountForm.new_password" type="password" autocomplete="new-password" :placeholder="$t('settings.account.newPasswordPlaceholder')" class="input-field w-full">
            </div>
            <div>
              <label class="field-label mb-1.5" for="account-confirm-password">{{ $t('settings.account.confirmPassword') }}</label>
              <input id="account-confirm-password" v-model="accountForm.confirm_password" type="password" autocomplete="new-password" class="input-field w-full">
            </div>
          </div>
          <div class="mt-3 flex flex-wrap items-center justify-between gap-2">
            <p class="text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.account.hint', { min: MIN_PASSWORD_LENGTH }) }}</p>
            <div class="flex items-center gap-3">
              <span v-if="accountError" class="text-xs text-red-500">{{ accountError }}</span>
              <button type="submit" :disabled="accountSaving"
                      class="inline-flex h-8 items-center gap-1.5 rounded-lg bg-brand-500 px-3 text-xs font-medium text-white shadow-sm shadow-brand-500/20 transition-colors hover:bg-brand-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 disabled:cursor-not-allowed disabled:opacity-50">
                <i :class="['ph', accountSaving ? 'ph-spinner animate-spin' : 'ph-check']"></i>{{ $t('settings.account.save') }}
              </button>
            </div>
          </div>
        </form>

        <div class="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-gray-200/70 pt-3 dark:border-neutral-800">
          <p class="text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.account.logoutAllHint') }}</p>
          <button type="button" :disabled="loggingOutAll" @click="emit('logout-all')"
                  class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-red-200 bg-white px-3 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-500/40 disabled:cursor-not-allowed disabled:opacity-50 dark:border-red-500/30 dark:bg-neutral-900 dark:text-red-300 dark:hover:bg-red-500/10">
            <i :class="['ph', loggingOutAll ? 'ph-spinner animate-spin' : 'ph-sign-out']"></i>{{ $t('settings.account.logoutAll') }}
          </button>
        </div>
      </section>

      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <!-- 历史文章保留 -->
        <section class="rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
          <div class="flex items-start gap-3">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-brand-600 ring-1 ring-inset ring-brand-100 dark:bg-brand-500/10 dark:text-brand-300 dark:ring-brand-500/20">
              <i class="ph ph-broom text-lg"></i>
            </div>
            <div class="min-w-0">
              <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.retention.title') }}</h4>
              <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.retention.description') }}</p>
            </div>
          </div>

          <div class="mt-3 space-y-3">
            <div>
              <label class="field-label mb-1.5" for="retention-days">{{ $t('settings.retention.days') }}</label>
              <div class="flex flex-wrap gap-1.5">
                <button v-for="preset in retentionPresets" :key="preset.days" type="button" :class="chipClass(form.retention_days === preset.days)" @click="form.retention_days = preset.days">
                  {{ preset.label }}
                </button>
              </div>
              <div class="mt-2 flex flex-wrap items-center gap-x-2.5 gap-y-1">
                <div class="relative w-28 shrink-0">
                  <input id="retention-days" v-model.number="form.retention_days" type="number" min="0" :max="limits.max_retention_days" class="input-field w-full pr-8">
                  <span class="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-gray-400 dark:text-neutral-500">{{ $t('settings.retention.daysUnit') }}</span>
                </div>
                <p class="text-[11px] text-gray-400 dark:text-neutral-500">{{ $t('settings.retention.daysHint', { max: limits.max_retention_days }) }}</p>
              </div>
            </div>

            <div>
              <span class="field-label mb-1.5">{{ $t('settings.retention.scope') }}</span>
              <div class="space-y-1.5">
                <label v-for="option in scopeOptions" :key="option.value" :class="scopeClass(option.value)">
                  <input v-model="form.retention_scope" type="radio" :value="option.value" class="sr-only">
                  <span :class="['mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border-2 transition-colors', form.retention_scope === option.value ? 'border-brand-500 dark:border-brand-400' : 'border-gray-300 dark:border-neutral-600']">
                    <span v-if="form.retention_scope === option.value" class="h-2 w-2 rounded-full bg-brand-500 dark:bg-brand-400"></span>
                  </span>
                  <span class="min-w-0 flex-1">
                    <span class="block text-xs font-medium text-gray-700 dark:text-neutral-200">{{ option.title }}</span>
                    <span class="mt-0.5 block text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ option.hint }}</span>
                  </span>
                </label>
              </div>
            </div>

            <div class="rounded-xl border border-brand-100 bg-brand-50/70 p-2.5 dark:border-brand-500/20 dark:bg-brand-500/5">
              <p class="flex gap-2 text-[11px] leading-relaxed text-brand-700 dark:text-brand-300">
                <i class="ph ph-info mt-0.5 shrink-0 text-sm"></i>
                <span>{{ $t('settings.retention.infoPrefix') }}<b>{{ $t('settings.retention.infoStrong') }}</b>{{ $t('settings.retention.infoSuffix') }}</span>
              </p>
              <button type="button" class="mt-2 inline-flex h-7 items-center gap-1.5 rounded-lg border border-brand-200 bg-white/80 px-2.5 text-[11px] font-medium text-brand-700 transition-colors hover:bg-brand-100 disabled:cursor-not-allowed disabled:opacity-50 dark:border-brand-500/30 dark:bg-brand-500/10 dark:text-brand-200 dark:hover:bg-brand-500/20"
                      :disabled="cleaning" @click="emit('cleanup', { days: form.retention_days, scope: form.retention_scope })">
                <i :class="['ph', cleaning ? 'ph-spinner animate-spin' : 'ph-broom']"></i>{{ $t('settings.retention.cleanupNow') }}
              </button>
            </div>
          </div>
        </section>

        <!-- 抓取 -->
        <section class="flex flex-col rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
          <div class="flex items-start gap-3">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600 ring-1 ring-inset ring-emerald-100 dark:bg-emerald-500/10 dark:text-emerald-300 dark:ring-emerald-500/20">
              <i class="ph ph-arrows-clockwise text-lg"></i>
            </div>
            <div class="min-w-0">
              <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.fetch.title') }}</h4>
              <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.fetch.description') }}</p>
            </div>
          </div>

          <div class="mt-3 flex flex-1 flex-col gap-3">
            <div>
              <div class="flex items-center justify-between gap-2">
                <label class="field-label" for="fetch-concurrency">{{ $t('settings.fetch.concurrency') }}</label>
                <button type="button" class="text-[11px] font-medium text-emerald-600 hover:underline dark:text-emerald-300" @click="form.fetch_concurrency = data.recommended_concurrency">
                  {{ $t('settings.fetch.useRecommended', { value: data.recommended_concurrency }) }}
                </button>
              </div>
              <div class="mt-1.5 flex items-center gap-2">
                <input id="fetch-concurrency" v-model.number="form.fetch_concurrency" type="number" :min="limits.min_concurrency" :max="limits.max_concurrency" class="input-field w-24">
                <span class="text-xs text-gray-400 dark:text-neutral-500">{{ $t('settings.fetch.range', { min: limits.min_concurrency, max: limits.max_concurrency }) }}</span>
              </div>
              <p class="mt-1.5 text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.fetch.reason', { reason: recommendationReasons }) }}</p>
            </div>

            <div>
              <label class="field-label mb-1.5" for="fetch-interval">{{ $t('settings.fetch.interval') }}</label>
              <div class="flex flex-wrap gap-1.5">
                <button v-for="preset in intervalPresets" :key="preset" type="button" :class="chipClass(form.fetch_interval === preset)" @click="form.fetch_interval = preset">{{ preset }}</button>
              </div>
              <input id="fetch-interval" v-model.trim="form.fetch_interval" class="input-field mt-2 w-full sm:w-48" :placeholder="$t('settings.fetch.intervalPlaceholder')">
              <p class="mt-1.5 text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">
                {{ $t('settings.fetch.intervalHint', { min: limits.min_interval_minutes }) }}
              </p>
            </div>

            <div class="mt-auto flex items-start gap-2 rounded-xl border border-emerald-100 bg-emerald-50/60 p-3 text-[11px] leading-relaxed text-emerald-700 dark:border-emerald-500/20 dark:bg-emerald-500/5 dark:text-emerald-300">
              <i class="ph ph-lightning mt-0.5 shrink-0"></i>
              <span>{{ $t('settings.fetch.note') }}</span>
            </div>
          </div>
        </section>
      </div>

      <!-- 服务器信息 -->
      <section class="rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
        <div class="flex items-center gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gray-100 text-gray-500 ring-1 ring-inset ring-gray-200 dark:bg-neutral-800 dark:text-neutral-400 dark:ring-neutral-700">
            <i class="ph ph-cpu text-lg"></i>
          </div>
          <div class="min-w-0">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.server.title') }}</h4>
            <p class="mt-0.5 text-xs text-gray-400 dark:text-neutral-500">{{ $t('settings.server.description') }}</p>
          </div>
        </div>
        <div class="mt-3 grid grid-cols-1 gap-1.5 sm:grid-cols-2 lg:grid-cols-4">
          <div v-for="item in serverCards" :key="item.label" class="flex min-w-0 items-center justify-between gap-2 rounded-lg border border-gray-200/70 bg-white px-2.5 py-2 dark:border-neutral-800 dark:bg-neutral-900/60">
            <span class="shrink-0 text-[11px] text-gray-400 dark:text-neutral-500">{{ item.label }}</span>
            <span class="truncate text-xs font-semibold text-gray-800 dark:text-neutral-100" :title="item.value">{{ item.value }}</span>
          </div>
        </div>
      </section>

      <!-- 数据备份 -->
      <section class="rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
        <div class="flex items-start gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gray-100 text-gray-500 ring-1 ring-inset ring-gray-200 dark:bg-neutral-800 dark:text-neutral-400 dark:ring-neutral-700">
            <i class="ph ph-database text-lg"></i>
          </div>
          <div class="min-w-0">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.backup.title') }}</h4>
            <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.backup.description') }}</p>
          </div>
        </div>
        <div class="mt-3 flex flex-wrap items-center gap-2">
          <button type="button" :class="ghostButton" :disabled="backupExporting" @click="emit('export-backup')">
            <i :class="['ph', backupExporting ? 'ph-spinner animate-spin' : 'ph-download-simple']"></i>{{ $t('settings.backup.export') }}
          </button>
          <label :class="[ghostButton, 'cursor-pointer', backupImporting ? 'pointer-events-none opacity-50' : '']">
            <i :class="['ph', backupImporting ? 'ph-spinner animate-spin' : 'ph-upload-simple']"></i>{{ $t('settings.backup.import') }}
            <input type="file" accept=".json,application/json" class="hidden" :disabled="backupImporting" @change="onBackupFileSelected">
          </label>
        </div>
        <p class="mt-2 text-[11px] leading-relaxed text-amber-600 dark:text-amber-300">{{ $t('settings.backup.importHint') }}</p>
      </section>

      <!-- API 令牌 -->
      <section class="rounded-2xl border border-gray-200/80 bg-gray-50/50 p-4 dark:border-neutral-800 dark:bg-neutral-950/30">
        <div class="flex items-start gap-3">
          <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gray-100 text-gray-500 ring-1 ring-inset ring-gray-200 dark:bg-neutral-800 dark:text-neutral-400 dark:ring-neutral-700">
            <i class="ph ph-key text-lg"></i>
          </div>
          <div class="min-w-0">
            <h4 class="text-sm font-semibold text-gray-900 dark:text-neutral-100">{{ $t('settings.tokens.title') }}</h4>
            <p class="mt-0.5 text-xs leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.tokens.description') }}</p>
          </div>
        </div>

        <form class="mt-3 flex flex-wrap items-end gap-2" @submit.prevent="submitToken">
          <div class="min-w-[160px] flex-1">
            <label class="field-label mb-1.5" for="token-name">{{ $t('settings.tokens.name') }}</label>
            <input id="token-name" v-model.trim="tokenForm.name" type="text" maxlength="60" :placeholder="$t('settings.tokens.namePlaceholder')" class="input-field w-full">
          </div>
          <div class="w-40">
            <span class="field-label mb-1.5">{{ $t('settings.tokens.scope') }}</span>
            <BaseDropdown v-model="tokenForm.scope" :options="tokenScopeOptions" size="sm" block :title="$t('settings.tokens.scope')" />
          </div>
          <button type="submit" :disabled="tokenCreating || !tokenForm.name" class="inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-500 px-3 text-xs font-medium text-white transition-colors hover:bg-brand-600 disabled:cursor-not-allowed disabled:opacity-50">
            <i :class="['ph', tokenCreating ? 'ph-spinner animate-spin' : 'ph-plus']"></i>{{ $t('settings.tokens.create') }}
          </button>
        </form>
        <p class="mt-1.5 text-[11px] leading-relaxed text-gray-400 dark:text-neutral-500">{{ $t('settings.tokens.scopeHint') }}</p>

        <div v-if="createdToken" class="mt-3 rounded-xl border border-emerald-200 bg-emerald-50/70 p-3 dark:border-emerald-500/30 dark:bg-emerald-500/5">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <p class="text-xs font-semibold text-emerald-800 dark:text-emerald-200">{{ $t('settings.tokens.createdTitle') }}</p>
              <p class="mt-0.5 text-[11px] leading-relaxed text-emerald-700 dark:text-emerald-300">{{ $t('settings.tokens.createdHint') }}</p>
            </div>
            <button type="button" class="shrink-0 text-emerald-600 hover:text-emerald-800 dark:text-emerald-300" :title="$t('settings.tokens.clearCreated')" :aria-label="$t('settings.tokens.clearCreated')" @click="emit('clear-created-token')">
              <i class="ph ph-x"></i>
            </button>
          </div>
          <div class="mt-2 flex items-center gap-2">
            <code class="min-w-0 flex-1 break-all rounded-lg bg-white px-2 py-1.5 font-mono text-[11px] text-gray-700 dark:bg-neutral-900 dark:text-neutral-200">{{ createdToken.token }}</code>
            <button type="button" :class="ghostButton" @click="copyCreatedToken">
              <i class="ph ph-copy"></i>{{ $t('settings.tokens.copy') }}
            </button>
          </div>
        </div>

        <div v-if="tokens.length === 0" class="mt-3 rounded-xl border border-dashed border-gray-200 px-3 py-4 text-center text-[11px] text-gray-400 dark:border-neutral-800 dark:text-neutral-500">
          {{ $t('settings.tokens.empty') }}
        </div>
        <div v-else class="mt-3 space-y-1.5">
          <div v-for="token in tokens" :key="token.id" class="flex flex-wrap items-center gap-2 rounded-xl border border-gray-200/70 bg-white px-3 py-2 dark:border-neutral-800 dark:bg-neutral-900/60">
            <div class="min-w-0 flex-1">
              <p class="flex items-center gap-1.5 text-xs font-medium text-gray-800 dark:text-neutral-100">
                <span class="truncate">{{ token.name }}</span>
                <span class="shrink-0 rounded-full bg-brand-50 px-1.5 py-0.5 text-[10px] font-medium text-brand-700 dark:bg-brand-500/10 dark:text-brand-300">{{ token.scope === 'refresh' ? $t('settings.tokens.scopeRefresh') : $t('settings.tokens.scopeRead') }}</span>
              </p>
              <p class="mt-0.5 truncate font-mono text-[10px] text-gray-400 dark:text-neutral-500">
                {{ token.prefix }}… · {{ $t('settings.tokens.createdAt', { time: formatDateTime(token.created_at) }) }} · {{ token.last_used_at ? $t('settings.tokens.lastUsed', { time: formatDateTime(token.last_used_at) }) : $t('settings.tokens.neverUsed') }}
              </p>
            </div>
            <button type="button" class="inline-flex h-7 items-center gap-1 rounded-lg border border-red-200 px-2 text-[11px] font-medium text-red-600 hover:bg-red-50 disabled:opacity-50 dark:border-red-500/30 dark:text-red-300 dark:hover:bg-red-500/10"
                    :disabled="tokensDeleting === token.id" @click="emit('delete-token', token)">
              <i :class="['ph', tokensDeleting === token.id ? 'ph-spinner animate-spin' : 'ph-trash']"></i>{{ $t('settings.tokens.delete') }}
            </button>
          </div>
        </div>
      </section>
    </div>

    <template #footer>
      <div class="mr-auto flex min-w-0 flex-1 items-center gap-2">
        <span v-if="error" class="flex items-center gap-1.5 text-xs text-red-500"><i class="ph ph-warning-circle"></i>{{ error }}</span>
        <span v-else class="hidden text-[11px] text-gray-400 dark:text-neutral-500 sm:inline">{{ $t('settings.footer.note') }}</span>
      </div>
      <button type="button" :class="ghostButton" :disabled="!data" @click="restoreDefaults">{{ $t('settings.footer.restore') }}</button>
      <button type="button" :class="ghostButton" @click="emit('close')">{{ $t('common.cancel') }}</button>
      <button type="button" class="inline-flex h-9 items-center gap-1.5 rounded-lg bg-brand-500 px-4 text-sm font-medium text-white shadow-sm shadow-brand-500/20 transition-colors hover:bg-brand-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 dark:focus-visible:ring-offset-neutral-900"
              :disabled="saving || !data" @click="save">
        <i :class="['ph', saving ? 'ph-spinner animate-spin' : 'ph-check']"></i>{{ $t('common.save') }}
      </button>
    </template>
  </BaseModal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import BaseModal from './BaseModal.vue'
import BaseDropdown from './BaseDropdown.vue'
import LocaleSwitcher from './LocaleSwitcher.vue'
import { t } from '../i18n'
import { validateSettingsForm } from '../utils/settingsValidation'
import { formatDateTime } from '../utils/format'
import { useAppearance } from '../composables/useAppearance'
import { useTheme } from '../composables/useTheme'
import { useToast } from '../composables/useToast'

const props = defineProps({
  open: { type: Boolean, default: false },
  saving: { type: Boolean, default: false },
  cleaning: { type: Boolean, default: false },
  accountSaving: { type: Boolean, default: false },
  accountUpdated: { type: Number, default: 0 },
  loggingOutAll: { type: Boolean, default: false },
  backupExporting: { type: Boolean, default: false },
  backupImporting: { type: Boolean, default: false },
  tokens: { type: Array, default: () => [] },
  tokenCreating: { type: Boolean, default: false },
  tokensDeleting: { type: Number, default: 0 },
  createdToken: { type: Object, default: null },
  data: { type: Object, default: null },
})

const emit = defineEmits(['close', 'save', 'cleanup', 'save-account', 'logout-all', 'export-backup', 'import-backup', 'create-token', 'delete-token', 'clear-created-token'])

const toast = useToast()
const { accent, density, setAccent, setDensity } = useAppearance()
const { theme, setTheme } = useTheme()

const themeOptions = computed(() => [
  { value: 'light', label: t('theme.light') },
  { value: 'dark', label: t('theme.dark') },
  { value: 'system', label: t('theme.system') },
])
const accentOptions = computed(() => [
  { value: 'orange', color: '#EF7A3C', label: t('settings.appearance.accentOrange') },
  { value: 'blue', color: '#3B82F6', label: t('settings.appearance.accentBlue') },
  { value: 'green', color: '#10B981', label: t('settings.appearance.accentGreen') },
  { value: 'purple', color: '#8B5CF6', label: t('settings.appearance.accentPurple') },
  { value: 'rose', color: '#F43F5E', label: t('settings.appearance.accentRose') },
  { value: 'teal', color: '#14B8A6', label: t('settings.appearance.accentTeal') },
])
const densityOptions = computed(() => [
  { value: 'comfortable', label: t('settings.appearance.densityComfortable') },
  { value: 'compact', label: t('settings.appearance.densityCompact') },
])
const tokenScopeOptions = computed(() => [
  { value: 'read', label: t('settings.tokens.scopeRead') },
  { value: 'refresh', label: t('settings.tokens.scopeRefresh') },
])
const tokenForm = reactive({ name: '', scope: 'read' })
const tokensDeleting = computed(() => props.tokensDeleting)

const onBackupFileSelected = event => {
  const file = event.target.files?.[0]
  if (file) emit('import-backup', file)
  event.target.value = ''
}

const submitToken = () => {
  const name = tokenForm.name.trim()
  if (!name || props.tokenCreating) return
  emit('create-token', { name, scope: tokenForm.scope })
  tokenForm.name = ''
}

const copyCreatedToken = async () => {
  if (!props.createdToken?.token) return
  try {
    await navigator.clipboard.writeText(props.createdToken.token)
    toast.success(t('settings.tokens.copied'))
  } catch (e) {
    toast.error(t('settings.tokens.copyFailed'))
  }
}

const MIN_PASSWORD_LENGTH = 8
const MAX_PASSWORD_LENGTH = 128

const form = reactive({
  retention_days: 30,
  retention_scope: 'read',
  fetch_concurrency: 4,
  fetch_interval: '8h',
})

const error = ref('')

const accountForm = reactive({
  username: '',
  current_password: '',
  new_password: '',
  confirm_password: '',
})
const accountError = ref('')

const limits = computed(() => props.data?.limits || {
  min_concurrency: 1, max_concurrency: 32, max_retention_days: 3650, min_interval_minutes: 1,
})

const retentionPresets = computed(() => (props.data?.presets?.retention || []).map(preset => ({
  ...preset,
  label: t(`settings.retentionPreset.${preset.days}`, { days: preset.days }, t('settings.retentionDaysValue', { days: preset.days })),
})))
const intervalPresets = computed(() => props.data?.presets?.interval || [])
const scopeMeta = {
  all: { title: 'settings.retention.scopeAllTitle', hint: 'settings.retention.scopeAllHint' },
  read: { title: 'settings.retention.scopeReadTitle', hint: 'settings.retention.scopeReadHint' },
}
const scopeOptions = computed(() => (props.data?.presets?.scope || []).map(option => {
  const meta = scopeMeta[option.value]
  if (!meta) return { ...option, title: option.label || '', hint: '' }
  return { ...option, title: t(meta.title), hint: t(meta.hint) }
}))

const recommendationReasons = computed(() => {
  const items = props.data?.recommend_reason_items || []
  if (items.length) return items.map(item => t(item.key, item.params || {})).join(t('common.listSeparator'))
  return props.data?.recommend_reason || ''
})

const serverCards = computed(() => {
  const server = props.data?.server
  if (!server) return []
  const memory = server.memory_total_mb > 0
    ? `${server.memory_total_mb} MB`
    : t('settings.server.unavailable')
  const available = server.memory_available_mb > 0 ? `${server.memory_available_mb} MB` : '—'
  return [
    { label: t('settings.server.cpu'), value: server.cpu_cores },
    { label: t('settings.server.memoryTotal'), value: memory },
    { label: t('settings.server.memoryAvailable'), value: available },
    { label: t('settings.server.feeds'), value: server.feeds },
    { label: t('settings.server.articles'), value: server.articles },
    { label: t('settings.server.removed'), value: server.removed_records },
    { label: t('settings.server.os'), value: `${server.os}/${server.arch}` },
    { label: t('settings.server.goVersion'), value: server.go_version },
  ]
})

const fill = source => {
  if (!source) return
  form.retention_days = source.retention_days
  form.retention_scope = source.retention_scope
  form.fetch_concurrency = source.fetch_concurrency
  form.fetch_interval = source.fetch_interval
}

const fillAccount = account => {
  accountForm.username = account?.username || ''
  accountForm.current_password = ''
  accountForm.new_password = ''
  accountForm.confirm_password = ''
  accountError.value = ''
}

// 每次打开只回填一次表单：正在编辑时后端返回的刷新结果不能覆盖用户输入
const filled = ref(false)
watch([() => props.open, () => props.data], ([open, data]) => {
  if (!open) {
    filled.value = false
    error.value = ''
    return
  }
  if (!filled.value && data) {
    fill(data.settings)
    filled.value = true
  }
}, { immediate: true })

// 账号表单：打开时回填用户名，关闭或保存成功后清空密码框
watch([() => props.open, () => props.data?.account?.username], ([open, username]) => {
  if (!open) {
    accountForm.current_password = ''
    accountForm.new_password = ''
    accountForm.confirm_password = ''
    accountError.value = ''
    return
  }
  if (username !== undefined) accountForm.username = username || ''
}, { immediate: true })

watch(() => props.accountUpdated, () => fillAccount(props.data?.account))

const restoreDefaults = () => fill(props.data?.defaults)

const save = () => {
  error.value = ''
  const result = validateSettingsForm(form, limits.value)
  if (!result.ok) {
    error.value = t(result.key, result.params || {})
    return
  }
  emit('save', result.value)
}

const submitAccount = () => {
  accountError.value = ''
  const username = accountForm.username.trim()
  const newPassword = accountForm.new_password

  if (!username) {
    accountError.value = t('settings.account.usernameRequired')
    return
  }
  if (!accountForm.current_password) {
    accountError.value = t('settings.account.currentPasswordRequired')
    return
  }
  if (accountForm.confirm_password && accountForm.confirm_password !== newPassword) {
    accountError.value = t('settings.account.passwordMismatch')
    return
  }
  if (newPassword && newPassword !== accountForm.confirm_password) {
    accountError.value = t('settings.account.passwordMismatch')
    return
  }
  if (newPassword) {
    const length = [...newPassword].length
    if (length < MIN_PASSWORD_LENGTH || length > MAX_PASSWORD_LENGTH) {
      accountError.value = t('settings.account.passwordLength', { min: MIN_PASSWORD_LENGTH, max: MAX_PASSWORD_LENGTH })
      return
    }
  }
  if (username === (props.data?.account?.username || '') && !newPassword) {
    accountError.value = t('settings.account.noChanges')
    return
  }

  emit('save-account', {
    current_password: accountForm.current_password,
    username,
    new_password: newPassword,
  })
}

const chipClass = active =>
  `h-8 rounded-lg border px-2.5 text-xs transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/50 ${active
    ? 'border-brand-500 bg-brand-50 font-medium text-brand-700 dark:border-brand-400/60 dark:bg-brand-500/15 dark:text-brand-200'
    : 'border-gray-200 bg-white text-gray-600 hover:border-gray-300 hover:bg-gray-100 dark:border-neutral-800 dark:bg-neutral-900/60 dark:text-neutral-400 dark:hover:bg-neutral-800'}`

const scopeClass = value => [
  'flex cursor-pointer items-start gap-2.5 rounded-xl border p-2 transition-colors focus-within:ring-2 focus-within:ring-brand-500/30',
  form.retention_scope === value
    ? 'border-brand-300 bg-brand-50/60 dark:border-brand-500/40 dark:bg-brand-500/10'
    : 'border-gray-200 bg-white hover:border-gray-300 hover:bg-gray-50 dark:border-neutral-800 dark:bg-neutral-900/60 dark:hover:border-neutral-700 dark:hover:bg-neutral-800/50',
]

const ghostButton = 'inline-flex h-9 items-center justify-center rounded-lg border border-gray-200 bg-white px-3.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100 hover:text-gray-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand-500/50 disabled:cursor-not-allowed disabled:opacity-40 dark:border-neutral-700 dark:bg-neutral-900 dark:text-neutral-300 dark:hover:bg-neutral-800 dark:hover:text-neutral-100'
</script>

<style scoped>
.field-label {
  display: block;
  font-size: 0.6875rem;
  font-weight: 500;
  color: rgb(107 114 128);
}

.dark .field-label {
  color: rgb(163 163 163);
}

.input-field {
  height: 2.25rem;
  padding: 0 0.75rem;
  font-size: 0.8125rem;
  border-radius: 0.5rem;
  border: 1px solid rgb(229 231 235);
  background-color: #fff;
  color: rgb(17 24 39);
  transition: border-color 0.15s ease, box-shadow 0.15s ease, background-color 0.15s ease;
}

.input-field:focus {
  outline: none;
  border-color: rgb(253 148 84);
  box-shadow: 0 0 0 3px rgb(239 122 60 / 0.15);
}

.dark .input-field {
  border-color: rgb(38 38 38);
  background-color: rgb(10 10 10);
  color: rgb(245 245 245);
}

.dark .input-field:focus {
  border-color: rgb(239 122 60);
  box-shadow: 0 0 0 3px rgb(239 122 60 / 0.2);
}

.input-field::placeholder {
  color: rgb(156 163 175);
}

.dark .input-field::placeholder {
  color: rgb(115 115 115);
}
</style>
