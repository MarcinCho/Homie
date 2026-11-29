<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { errorText, t } from '../messages'
import { deletePushSubscription, hourLabel, loadReminderSettings, postPushSubscription, saveReminderSettings, vapidKeyToBytes } from '../reminders'

// Reminders on the account page: a daily summary (switch + hour, PUT /me/reminders) and push
// notifications for this device (permission + push subscription against the server's VAPID key).
const enabled = ref(false)
const hour = ref(18)
const pushActive = ref(false)
const vapid = ref('')
const loading = ref(true)
const busy = ref(false)
const pushBusy = ref(false)
const saved = ref(false)
const pushMsg = ref('')
const error = ref('')

const hours = Array.from({ length: 24 }, (_, i) => ({ title: hourLabel(i), value: i }))

async function load() {
  try {
    const res = await loadReminderSettings()
    enabled.value = res.enabled
    hour.value = res.hour
    pushActive.value = res.pushActive
    vapid.value = res.vapidPublicKey
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loading.value = false
  }
}

async function save() {
  error.value = ''
  saved.value = false
  busy.value = true
  try {
    const res = await saveReminderSettings(enabled.value, hour.value)
    enabled.value = res.enabled
    hour.value = res.hour
    pushActive.value = res.pushActive
    saved.value = true
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

// Notifications need the Notification API, a service worker and the Push API; jsdom and old
// browsers have none of them — the section then explains it and hides the buttons.
const pushSupported =
  typeof Notification !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window

async function enablePush() {
  error.value = ''
  pushMsg.value = ''
  if (typeof Notification === 'undefined' || !('serviceWorker' in navigator) || !('PushManager' in window)) {
    pushMsg.value = t.pushUnsupported
    return
  }
  if (!vapid.value) {
    pushMsg.value = t.pushNoVapid
    return
  }
  pushBusy.value = true
  try {
    const permission = await Notification.requestPermission()
    if (permission !== 'granted') {
      pushMsg.value = t.pushDenied
      return
    }
    // The worker registers at app start; this covers a slow first run too.
    let registration = await navigator.serviceWorker.getRegistration()
    registration ??= await navigator.serviceWorker.register('/sw.js')
    const subscription = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: vapidKeyToBytes(vapid.value) as BufferSource,
    })
    // toJSON() is exactly the POST body shape; the DOM type leaves fields optional.
    const json = subscription.toJSON()
    await postPushSubscription({
      endpoint: json.endpoint ?? '',
      keys: { p256dh: json.keys?.p256dh ?? '', auth: json.keys?.auth ?? '' },
    })
    pushActive.value = true
  } catch (e) {
    error.value = errorText(e)
  } finally {
    pushBusy.value = false
  }
}

async function disablePush() {
  error.value = ''
  pushMsg.value = ''
  pushBusy.value = true
  try {
    const registration = await navigator.serviceWorker.getRegistration()
    const subscription = await registration?.pushManager.getSubscription()
    if (subscription) {
      await deletePushSubscription(subscription.endpoint)
      await subscription.unsubscribe().catch(() => {})
    }
    pushActive.value = false
  } catch (e) {
    error.value = errorText(e)
  } finally {
    pushBusy.value = false
  }
}

onMounted(() => void load())
</script>

<template>
  <section class="mb-8" style="max-width: 560px">
    <h2 class="text-h6 mb-2">{{ t.remindersTitle }}</h2>
    <p class="text-body-2 text-medium-emphasis mb-3">{{ t.remindersHint }}</p>
    <v-alert v-if="error" type="error" variant="tonal" class="mb-3">{{ error }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate class="mb-3" :aria-label="t.loading" />
    <div class="d-flex flex-wrap ga-3 align-center">
      <v-switch
        v-model="enabled"
        :label="t.remindersEnable"
        color="primary"
        hide-details
        data-test="reminders-switch"
        @update:model-value="saved = false"
      />
      <v-select
        v-model="hour"
        :items="hours"
        :label="t.remindersHour"
        hide-details
        style="max-width: 140px"
        class="reminders-hour"
        :disabled="!enabled"
        data-test="reminders-hour"
        @update:model-value="saved = false"
      />
      <v-btn color="primary" :loading="busy" :disabled="loading" @click="save">{{ saved ? t.settingSaved : t.save }}</v-btn>
    </div>

    <h3 class="text-subtitle-1 mt-6 mb-2">{{ t.remindersPushSubtitle }}</h3>
    <p v-if="pushSupported && !vapid" class="text-body-2 text-medium-emphasis mb-2" data-test="push-no-vapid">{{ t.pushNoVapid }}</p>
    <p v-if="!pushSupported" class="text-body-2 text-medium-emphasis mb-2" data-test="push-unsupported">{{ t.pushUnsupported }}</p>
    <p v-if="pushMsg" class="text-body-2 text-medium-emphasis mb-2" data-test="push-msg">{{ pushMsg }}</p>
    <p v-if="pushActive && !pushMsg" class="text-body-2 mb-2" data-test="push-state">{{ t.pushActive }}</p>
    <div class="d-flex flex-wrap ga-2">
      <v-btn
        v-if="pushSupported && vapid && !pushActive"
        color="primary"
        variant="tonal"
        prepend-icon="mdi-bell-outline"
        :loading="pushBusy"
        data-test="push-enable"
        @click="enablePush"
      >
        {{ t.pushEnable }}
      </v-btn>
      <v-btn
        v-if="pushSupported && vapid && pushActive"
        variant="outlined"
        :loading="pushBusy"
        data-test="push-disable"
        @click="disablePush"
      >
        {{ t.pushDisable }}
      </v-btn>
    </div>
    <p class="text-body-2 text-medium-emphasis mt-2">{{ t.pushIosHint }}</p>
  </section>
</template>
