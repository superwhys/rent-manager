import { createApp } from 'vue'
import 'element-plus/theme-chalk/dark/css-vars.css'
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/message-box/style/css'
import './style.css'
import App from './App.vue'
import router from './routers'

const theme = localStorage.getItem('rent-manager.theme')
document.documentElement.classList.toggle(
  'dark',
  theme ? theme === 'dark' : window.matchMedia('(prefers-color-scheme: dark)').matches,
)

createApp(App).use(router).mount('#app')
