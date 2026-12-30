<template>
  <div class="mt-1 flex flex-wrap items-center gap-1 font-mono text-[10px] text-gray-500 dark:text-neutral-400">
    <template v-for="(url, index) in chain" :key="index">
      <i v-if="index > 0" class="ph ph-arrow-right text-[10px] text-gray-300 dark:text-neutral-600"></i>
      <span class="max-w-full truncate" :title="url">{{ url }}</span>
    </template>
  </div>
</template>

<script setup>
defineProps({
  chain: { type: Array, default: () => [] },
})
</script>