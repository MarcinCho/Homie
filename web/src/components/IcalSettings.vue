<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/client'
import { copyText } from '../clipboard'
import { useSession } from '../stores/session'
import { errorText, t } from '../messages'

// Private iCal feed for the household: an admin-only settings section (like the assistant).
// A member gets no section at all — the feed carries the whole household's schedule.
const session = useSession()
const loaded = ref(false)
const active = ref(false)
const link = ref('')
const copied = ref(false)
const confirming = ref(false)
const busy = ref(false)
const error = ref('')

async function load() {
  try {
    const res = await api<{ active: boolean }>('GET', '/household/calendar-token')
    active.value = res.active
    loaded.value = true
  } catch (e) {
    error.value = errorText(e)
  }
}

// Generating creates a fresh token: the full URL shows once, a new link revokes the old one.
async function generate() {
  error.value = ''
  copied.value = false
  busy.value = true
  try {
    const res = await api<{ token: string; feedPath: string }>('POST', '/household/calendar-token')
    link.value = location.origin + res.feedPath
    active.value = true
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

async function copy() {
  error.value = ''
  copied.value = await copyText(link.value)
  if (!copied.value) error.value = t.copyFailed
}

async function revoke() {
  error.value = ''
  busy.value = true
  try {
    await api('DELETE', '/household/calendar-token')
    active.value = false
    link.value = ''
    confirming.value = false
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

onMounted(() => {
  if (session.isAdmin) void load()
})
</script>

<template>
  <section v-if="session.isAdmin" class="mb-8" style="max-width: 560px">
    <h2 class="text-h6 mb-2">{{ t.icalTitle }}</h2>
    <p class="text-body-2 text-medium-emphasis mb-3">{{ t.icalHint }}</p>
    <v-alert v-if="error" type="error" variant="tonal" class="mb-3">{{ error }}</v-alert>
    <p v-if="loaded" data-test="ical-state">{{ active ? t.icalActive : t.icalOff }}</p>
    <div class="d-flex flex-wrap ga-2">
      <v-btn color="primary" prepend-icon="mdi-calendar-plus-outline" :loading="busy" data-test="ical-generate" @click="generate">
        {{ t.icalGenerate }}
      </v-btn>
      <v-btn v-if="active" variant="text" color="error" :loading="busy" data-test="ical-revoke" @click="confirming ? revoke() : (confirming = true)">
        {{ confirming ? t.icalRevokeConfirm : t.icalRevoke }}
      </v-btn>
    </div>
    <v-alert v-if="link" type="warning" variant="tonal" class="mt-3">
      <div class="mb-2">{{ t.icalLinkOnce }}</div>
      <code data-test="ical-link" style="word-break: break-all">{{ link }}</code>
      <div class="mt-2"><v-btn size="small" data-test="ical-copy" @click="copy">{{ copied ? t.copied : t.copy }}</v-btn></div>
    </v-alert>
  </section>
</template>
