<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { errorText, t } from './messages'
import { resolveRoute } from './guard'
import { useSession } from './stores/session'

const session = useSession()
const router = useRouter()
const retrying = ref(false)

async function retryBoot() {
  retrying.value = true
  try {
    await session.bootstrap()
    const target = resolveRoute(
      { me: session.me, setupRequired: session.setupRequired },
      typeof router.currentRoute.value.name === 'string' ? router.currentRoute.value.name : undefined,
      Boolean(router.currentRoute.value.meta.public),
    )
    if (target !== true) await router.replace(target)
  } catch (e) {
    session.bootError = errorText(e)
  } finally {
    retrying.value = false
  }
}
</script>

<template>
  <v-app>
    <v-main v-if="session.bootError" class="pa-4">
      <v-alert type="error" variant="tonal" class="mx-auto" max-width="520">
        <div class="mb-3">{{ session.bootError }}</div>
        <v-btn color="error" variant="outlined" :loading="retrying" @click="retryBoot">{{ t.retry }}</v-btn>
      </v-alert>
    </v-main>
    <router-view v-else />
  </v-app>
</template>

<style>
/* Buttons use sentence case, not Vuetify's shouting caps. Dialogs live outside .v-application,
   and the doubled class outranks Vuetify's rule whichever stylesheet loads last. */
.v-btn.v-btn {
  text-transform: none;
  letter-spacing: 0;
  font-weight: 500;
}
/* An "off" switch keeps a visible track, so it reads as a control on light cards. */
.v-switch .v-selection-control:not(.v-selection-control--dirty) .v-switch__track {
  background-color: rgba(var(--v-theme-on-surface), 0.32);
  opacity: 1;
}
/* On touch screens small buttons stay comfortably tappable. */
@media (pointer: coarse) {
  .v-btn--size-small:not(.v-btn--icon) {
    --v-btn-height: 36px;
  }
  .v-btn--icon.v-btn--size-small {
    --v-btn-size: 1.1rem;
    width: 40px;
    height: 40px;
  }
}
</style>
