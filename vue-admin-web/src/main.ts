import { createApp } from 'vue'
import 'nprogress/nprogress.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import '@/assets/styles/index.scss'

import App from './App.vue'
import router from './router'
import { store } from './stores'
import { permission } from './directives/permission'
import { applyTheme, readTheme } from './utils/theme'
import { applyPalette, readPalette } from './utils/palette'

applyTheme(readTheme())
applyPalette(readPalette())

const app = createApp(App)

app.use(store)
app.use(router)
app.directive('permission', permission)
app.mount('#app')
