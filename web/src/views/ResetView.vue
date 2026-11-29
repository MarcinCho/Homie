<script setup lang="ts">
import BrandLogo from '../components/BrandLogo.vue'
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useSession } from '../stores/session'
import { errorText, t } from '../messages'

const route = useRoute()
const router = useRouter()
const session = useSession()
const token = String(route.params.token)
const form = reactive({ newPassword: '' })
const error = ref('')
const busy = ref(false)

async function submit() {
  error.value = ''
  if (form.newPassword.length < 12) {
    error.value = t.passwordTooShort
    return
  }
  busy.value = true
  try {
    await session.reset(token, form.newPassword) // 204: the reset kills every session
    await router.push({ name: 'login', query: { notice: 'reset' } })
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
      <v-form @submit.prevent="submit">
        <v-card-title tag="h1">{{ t.resetTitle }}</v-card-title>
        <v-alert v-if="error" type="error" variant="tonal" class="mt-2 mb-4">{{ error }}</v-alert>
        <v-text-field
          v-model="form.newPassword"
          :label="t.newPassword"
          :hint="t.passwordHint"
          persistent-hint
          type="password"
          autocomplete="new-password"
          class="mb-4"
          autofocus
        />
        <v-btn type="submit" color="primary" block :loading="busy">{{ t.resetSubmit }}</v-btn>
      </v-form>
    </v-card>
  </v-main>
</template>
