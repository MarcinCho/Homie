import { createApp } from 'vue'
import { createPinia } from 'pinia'
import 'vuetify/styles'
import '@fontsource/red-hat-text/latin-400.css'
import '@fontsource/red-hat-text/latin-500.css'
import '@fontsource/red-hat-text/latin-700.css'
import '@fontsource/red-hat-text/latin-ext-400.css'
import '@fontsource/red-hat-text/latin-ext-500.css'
import '@fontsource/red-hat-text/latin-ext-700.css'
import '@fontsource/red-hat-display/latin-600.css'
import '@fontsource/red-hat-display/latin-700.css'
import '@fontsource/red-hat-display/latin-ext-600.css'
import '@fontsource/red-hat-display/latin-ext-700.css'
import './styles/notebook.css'
import App from './App.vue'
import { router } from './router'
import { vuetify } from './plugins/vuetify'
import { locale } from './i18n'
import { setOnUnauthenticated } from './api/client'
import { useSession } from './stores/session'

document.documentElement.lang = locale

const app = createApp(App).use(createPinia()).use(router).use(vuetify)

setOnUnauthenticated(() => {
  const s = useSession()
  s.clearSession()
  if (!router.currentRoute.value.meta.public) {
    void router.replace({ name: 'login' })
  }
})

app.mount('#app')

// Push notifications (calendar reminders): registered quietly — unsupported browsers (and jsdom,
// which has no navigator.serviceWorker) just skip it, so nothing here can break the app.
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('/sw.js').catch(() => {})
}
