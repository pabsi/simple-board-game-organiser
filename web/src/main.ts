import '@picocss/pico/css/pico.min.css'
import './style.css'
import './theme'

import { createApp } from 'vue'
import App from './App.vue'
import { i18n } from './i18n'
import { router } from './router'

document.documentElement.lang = i18n.global.locale.value
document.title = i18n.global.t('app.title')

createApp(App).use(router).use(i18n).mount('#app')
