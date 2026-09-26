<template>
  <router-view />
  <AppToast />
</template>

<script setup>
// 初始化主题（跟随系统 / 亮色 / 暗色）
import { useTheme } from './composables/useTheme'
import AppToast from './components/AppToast.vue'

useTheme()
</script>
