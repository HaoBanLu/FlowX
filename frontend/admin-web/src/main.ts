import { createApp } from 'vue'
import { createPinia } from 'pinia'
import 'nprogress/nprogress.css'
import './styles/main.css'
import App from './App.vue'
import router from './router'
import { installOverlayDefaults } from './utils/overlay'

installOverlayDefaults()
createApp(App).use(createPinia()).use(router).mount('#app')
