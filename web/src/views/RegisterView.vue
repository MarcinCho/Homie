<script setup lang="ts">
import BrandLogo from '../components/BrandLogo.vue'
import LanguageSwitch from '../components/LanguageSwitch.vue'
import { reactive, ref } from 'vue'
import { useSession } from '../stores/session'
import { errorText, t } from '../messages'

const session = useSession()
const form = reactive({ householdName: '', displayName: '', login: '', password: '' })
const error = ref('')
const busy = ref(false)
// 202: the verification e-mail is queued and the form gives way to the "check your inbox" screen.
const sent = ref(false)

async function submit() {
  error.value = ''
  if (form.password.length < 12) {
    error.value = t.passwordTooShort
    return
  }
  busy.value = true
  try {
    await session.register({ ...form })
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
        <v-card-title tag="h1">{{ t.checkEmailTitle }}</v-card-title>
        <v-alert type="info" variant="tonal" class="mt-2">{{ t.checkEmailText }}</v-alert>
        <div class="d-flex justify-center mt-4">
          <v-btn variant="text" :to="{ name: 'login' }">{{ t.backToLogin }}</v-btn>
        </div>
      </template>
      <v-form v-else @submit.prevent="submit">
        <v-card-title tag="h1">{{ t.registerTitle }}</v-card-title>
        <v-card-subtitle class="mb-4">{{ t.registerIntro }}</v-card-subtitle>
        <v-alert v-if="error" type="error" variant="tonal" class="mb-4">{{ error }}</v-alert>
        <v-text-field v-model="form.householdName" :label="t.householdName" autofocus />
        <v-text-field v-model="form.displayName" :label="t.displayName" />
        <v-text-field v-model="form.login" :label="t.login" :hint="t.loginHint" persistent-hint autocomplete="username" />
        <v-text-field
          v-model="form.password"
          :label="t.password"
          :hint="t.passwordHint"
          persistent-hint
          type="password"
          autocomplete="new-password"
          class="mb-4"
        />
        <v-btn type="submit" color="primary" block :loading="busy">{{ t.createAccount }}</v-btn>
        <div class="d-flex justify-center mt-2">
          <v-btn variant="text" :to="{ name: 'login' }">{{ t.backToLogin }}</v-btn>
        </div>
      </v-form>
    </v-card>
    <LanguageSwitch class="mt-6" />
  </v-main>
</template>
