<script setup lang="ts">
import BrandLogo from '../components/BrandLogo.vue'
import LanguageSwitch from '../components/LanguageSwitch.vue'
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useSession } from '../stores/session'
import { errorText, t } from '../messages'

const session = useSession()
const router = useRouter()
const route = useRoute()
const login = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

// Messages arriving from other screens (reset done, account deleted): the login page has no app
// shell, so the snackbar cannot carry them over — the redirect passes a notice in the query.
const notices: Record<string, string> = { reset: t.resetDone, deleted: t.accountDeleted }
const notice = computed(() => (typeof route.query.notice === 'string' ? notices[route.query.notice] : ''))

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await session.login(login.value, password.value)
    await router.push({ name: 'home' })
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <v-main class="d-flex flex-column align-center justify-center">
    <BrandLogo :height="50" class="mb-6" style="max-width: 70vw" />
    <v-card width="400" max-width="92vw" class="pa-4" elevation="2">
      <v-form @submit.prevent="submit">
        <h1 class="text-h6 mb-4">{{ t.loginTitle }}</h1>
        <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
        <v-alert v-if="notice" type="success" variant="tonal" class="mb-4">{{ notice }}</v-alert>
        <v-text-field v-model="login" :label="t.login" autocomplete="username" autofocus />
        <v-text-field v-model="password" :label="t.password" type="password" autocomplete="current-password" />
        <v-btn type="submit" color="primary" size="large" block :loading="busy">{{ t.signIn }}</v-btn>
      </v-form>
      <div class="d-flex flex-column align-center ga-1 mt-4">
        <router-link :to="{ name: 'forgot' }" class="text-body-2 link">{{ t.forgotPassword }}</router-link>
        <router-link v-if="session.registration === 'open'" :to="{ name: 'register' }" class="text-body-2 link">
          {{ t.registerLink }}
        </router-link>
      </div>
    </v-card>
    <LanguageSwitch class="mt-6" />
    <footer class="d-flex ga-4 mt-6">
      <router-link :to="{ name: 'terms' }" class="text-body-2 text-medium-emphasis link">{{ t.footerTerms }}</router-link>
      <router-link :to="{ name: 'privacy' }" class="text-body-2 text-medium-emphasis link">{{ t.footerPrivacy }}</router-link>
    </footer>
  </v-main>
</template>

<style scoped>
.link { color: rgb(var(--v-theme-primary)); text-decoration: none; }
.link:hover { text-decoration: underline; }
</style>
