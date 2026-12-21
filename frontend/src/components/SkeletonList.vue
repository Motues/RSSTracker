<template>
  <div class="grid grid-cols-1 gap-3 md:gap-4 max-w-4xl mx-auto">
    <div v-for="n in count" :key="n"
         class="p-4 rounded-lg border shadow-sm bg-white dark:bg-neutral-900 border-gray-200 dark:border-neutral-800 animate-pulse">
      <template v-if="viewMode === 'title'">
        <div class="h-4 bg-gray-200 dark:bg-neutral-800 rounded w-2/3"></div>
      </template>
      <template v-else-if="viewMode === 'compact'">
        <div class="flex items-center gap-3">
          <div class="h-4 w-4 bg-gray-200 dark:bg-neutral-800 rounded-full"></div>
          <div class="h-4 bg-gray-200 dark:bg-neutral-800 rounded flex-1"></div>
          <div class="h-4 w-14 bg-gray-200 dark:bg-neutral-800 rounded"></div>
        </div>
      </template>
      <template v-else>
        <div class="flex justify-between gap-3 mb-3">
          <div class="h-5 bg-gray-200 dark:bg-neutral-800 rounded w-1/2"></div>
          <div class="h-4 w-16 bg-gray-200 dark:bg-neutral-800 rounded"></div>
        </div>
        <div class="h-3 bg-gray-200 dark:bg-neutral-800 rounded w-full mb-2"></div>
        <div class="h-3 bg-gray-200 dark:bg-neutral-800 rounded w-4/5 mb-4"></div>
        <div class="flex justify-between">
          <div class="h-3 w-24 bg-gray-200 dark:bg-neutral-800 rounded"></div>
          <div class="h-3 w-12 bg-gray-200 dark:bg-neutral-800 rounded"></div>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
defineProps({
  count: { type: Number, default: 5 },
  viewMode: { type: String, default: 'card' },
})
</script>
