<script setup lang="ts">
import BrandLogo from '../components/BrandLogo.vue'
import LanguageSwitch from '../components/LanguageSwitch.vue'
import { ref } from 'vue'
import { useSession } from '../stores/session'
import { errorText, t } from '../messages'

const session = useSession()
const login = ref('')
const error = ref('')
const busy = ref(false)
// The server answers 202 regardless of account existence, so this is the only message shown.
const sent = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await session.forgot(login.value)
    sent.value = true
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
    <v-card width="440" max-width="92vw" class="pa-4" elevation="2">
      <template v-if="sent">
        <v-card-title tag="h1">{{ t.forgotTitle }}</v-card-title>
        <v-alert type="info" variant="tonal" class="mt-2">{{ t.forgotSent }}</v-alert>
        <div class="d-flex justify-center mt-4">
          <v-btn variant="text" :to="{ name: 'login' }">{{ t.backToLogin }}</v-btn>
        </div>
      </template>
      <v-form v-else @submit.prevent="submit">
        <v-card-title tag="h1">{{ t.forgotTitle }}</v-card-title>
        <v-card-subtitle class="mb-4">{{ t.forgotIntro }}</v-card-subtitle>
        <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
        <v-text-field v-model="login" :label="t.login" autocomplete="username" autofocus />
        <v-btn type="submit" color="primary" block :loading="busy">{{ t.forgotSubmit }}</v-btn>
        <div class="d-flex justify-center mt-2">
          <v-btn variant="text" :to="{ name: 'login' }">{{ t.backToLogin }}</v-btn>
        </div>
      </v-form>
    </v-card>
    <LanguageSwitch class="mt-6" />
  </v-main>
</template>
