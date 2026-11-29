<script setup lang="ts">
import BrandLogo from '../components/BrandLogo.vue'
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useSession } from '../stores/session'
import { useNotice } from '../stores/notice'
import { errorText, t } from '../messages'

const route = useRoute()
const router = useRouter()
const session = useSession()
const notice = useNotice()
const token = String(route.params.token)
const working = ref(true)
const error = ref('')
// 410: the link is invalid, used or expired — offer a way back to registration.
const invalid = ref(false)

onMounted(async () => {
  try {
    await session.verify(token) // the response sets the session cookies
    notice.show(t.registerVerified)
    await router.push({ name: 'home' })
  } catch (e) {
    error.value = errorText(e)
    invalid.value = true
    working.value = false
  }
})
</script>

<template>
  <v-main class="d-flex flex-column align-center justify-center">
    <BrandLogo :height="50" class="mb-6" style="max-width: 70vw" />
    <v-card width="440" max-width="92vw" class="pa-4" elevation="2">
      <v-card-title tag="h1">{{ t.verifyTitle }}</v-card-title>
      <div v-if="working" class="d-flex align-center ga-2 mt-2 text-medium-emphasis">
        <v-progress-circular indeterminate size="18" width="2" />
        <span class="text-body-2">{{ t.verifyWorking }}</span>
      </div>
      <template v-else>
        <v-alert type="error" variant="tonal" class="mt-2">{{ error }}</v-alert>
        <div class="d-flex justify-center mt-4">
          <v-btn color="primary" :to="{ name: 'register' }">{{ t.verifyRegisterAgain }}</v-btn>
        </div>
      </template>
    </v-card>
  </v-main>
</template>
