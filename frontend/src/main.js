import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import i18n from './i18n'
import './style.css'
// 自托管 Phosphor 图标：只打包用到的 regular 与 fill 两种字重
import '@phosphor-icons/web/regular'
import '@phosphor-icons/web/fill'

const app = createApp(App)
app.use(i18n)
app.use(router)
app.mount('#app')
