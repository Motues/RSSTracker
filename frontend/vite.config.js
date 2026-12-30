import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// @phosphor-icons/web 的 CSS 同时声明了 woff2/woff/ttf/svg 四种字体格式，
// Vite 会把它们全部打包（约 7MB）。现代浏览器都支持 woff2，这里只保留 woff2，
// 避免离线自托管时把无用的大体积字体一起发布。
function phosphorWoff2Only() {
  return {
    name: 'phosphor-woff2-only',
    enforce: 'pre',
    transform(code, id) {
      if (!id.includes('@phosphor-icons/web') || !id.endsWith('.css')) return null
      const next = code.replace(
        /src:(\s*url\([^)]*\.woff2["']?\)\s*format\("woff2"\))[,\s\S]*?;/g,
        'src:$1;',
      )
      return next === code ? null : { code: next, map: null }
    },
  }
}

export default defineConfig({
  plugins: [phosphorWoff2Only(), vue()],
  base: '/',
  build: {
    outDir: '../backend/dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:14080',
        changeOrigin: true,
      },
    },
  },
})
