<template>
  <router-view />
  <AppToast />
</template>

<script setup>
// 初始化主题（跟随系统 / 亮色 / 暗色）与外观（主题色 / 列表密度）
import { useTheme } from './composables/useTheme'
import { useAppearance } from './composables/useAppearance'
import AppToast from './components/AppToast.vue'

useTheme()
useAppearance()
</script>
